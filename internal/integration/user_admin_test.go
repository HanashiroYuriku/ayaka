//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"be-ayaka/internal/adapter/repository"
	"be-ayaka/internal/core/entity"
	"be-ayaka/internal/core/model"
	"be-ayaka/internal/core/service"
	"be-ayaka/pkg/generateid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newUserService() service.UserService {
	return service.NewUserService(repository.NewUserRepo(db), repository.NewRefreshTokenRepo(db), repository.NewTxManager(db))
}

func createAdmin(t *testing.T, name string) *entity.User {
	t.Helper()
	u := newUser(name)
	u.Role = entity.RoleAdmin
	require.NoError(t, repository.NewUserRepo(db).Create(context.Background(), u))
	return u
}

// While A demotes B, B tries to demote A. B must wait for A's change and then be
// refused, otherwise no administrator would be left. Fails if the lock is removed.
func TestUserAdmin_AdminsCannotDemoteEachOther(t *testing.T) {
	truncate(t, "users")
	ctx := context.Background()
	repo := repository.NewUserRepo(db)
	a, b := createAdmin(t, "alice"), createAdmin(t, "bob")

	tx := db.Begin()
	defer tx.Rollback()
	ctxA := repository.ContextWithTx(ctx, tx)
	users, err := repo.LockByIDs(ctxA, a.ID, b.ID)
	require.NoError(t, err)
	require.Len(t, users, 2)
	require.NoError(t, repo.UpdateRole(ctxA, b.ID, entity.RoleUser))

	second := make(chan error, 1)
	go func() {
		_, err := newUserService().ChangeRole(ctx, b.ID, a.ID, entity.RoleUser)
		second <- err
	}()
	select {
	case err := <-second:
		t.Fatalf("the second change did not wait for the first (err: %v)", err)
	case <-time.After(300 * time.Millisecond):
	}

	require.NoError(t, tx.Commit().Error)
	select {
	case err := <-second:
		assert.ErrorIs(t, err, service.ErrNotActiveAdmin)
	case <-time.After(5 * time.Second):
		t.Fatal("the second change never resumed")
	}
	got, err := repo.FindByID(ctx, a.ID)
	require.NoError(t, err)
	assert.True(t, got.IsActiveAdmin(), "one administrator is left")
}

// Refreshing inserts a token that references the user. With a plain FOR UPDATE
// lock that insert would block, and could deadlock with the revocation.
func TestUserAdmin_LockDoesNotBlockTokenInserts(t *testing.T) {
	truncate(t, "users", "refresh_tokens")
	ctx := context.Background()
	u := createAdmin(t, "alice")

	tx := db.Begin()
	defer tx.Rollback()
	_, err := repository.NewUserRepo(db).LockByIDs(repository.ContextWithTx(ctx, tx), u.ID)
	require.NoError(t, err)

	insertCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	assert.NoError(t, repository.NewRefreshTokenRepo(db).Create(insertCtx, &entity.RefreshToken{
		ID: generateid.New("RT"), UserID: u.ID, FamilyID: "SES-1", TokenHash: "h",
		ExpiresAt: time.Now().Add(time.Hour), CreatedAt: time.Now(),
	}))
}

func TestUserAdmin_DisableSignsOutAndEnableRestoresLogin(t *testing.T) {
	truncate(t, "users", "refresh_tokens")
	ctx := context.Background()
	auth, users := newAuthService(), newUserService()
	admin := createAdmin(t, "root")
	target, err := auth.CreateAdmin(ctx, model.RegisterInput{Username: "riku", Email: "riku@mail.com", Password: "P4$$word"})
	require.NoError(t, err)
	login := model.LoginInput{Email: "riku@mail.com", Password: "P4$$word"}
	tokens, err := auth.Login(ctx, login)
	require.NoError(t, err)

	profile, err := users.SetDisabled(ctx, admin.ID, target.ID, true)
	require.NoError(t, err)
	assert.True(t, profile.Disabled)

	_, err = auth.Refresh(ctx, tokens.RefreshToken, model.ClientInfo{})
	assert.ErrorIs(t, err, service.ErrInvalidToken)
	_, err = auth.Login(ctx, login)
	assert.ErrorIs(t, err, service.ErrAccountDisabled)
	_, err = users.ChangeRole(ctx, target.ID, admin.ID, entity.RoleUser)
	assert.ErrorIs(t, err, service.ErrNotActiveAdmin, "an access token issued before the suspension has no power")

	_, err = users.SetDisabled(ctx, admin.ID, target.ID, false)
	require.NoError(t, err)
	_, err = auth.Login(ctx, login)
	assert.NoError(t, err)
}
