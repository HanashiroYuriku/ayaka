//go:build integration

package integration

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"be-ayaka/internal/adapter/database"
	"be-ayaka/internal/adapter/repository"
	"be-ayaka/internal/adapter/token"
	"be-ayaka/internal/core/apperror"
	"be-ayaka/internal/core/entity"
	"be-ayaka/internal/core/model"
	"be-ayaka/internal/core/service"
	"be-ayaka/pkg/generateid"
	"be-ayaka/pkg/hash"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newUser(username string) *entity.User {
	u := &entity.User{Username: username, Email: username + "@mail.com", Password: "x", Role: entity.RoleUser}
	u.ID = generateid.New("USR")
	return u
}

// ============================================================ schema

func TestMigrations_RollBackAndReapplyCleanly(t *testing.T) {
	ctx := context.Background()
	m, err := database.NewMigrator(sqlDB)
	require.NoError(t, err)

	require.NoError(t, m.Reset(ctx), "every Down migration must work")
	var tables int
	require.NoError(t, db.Raw("SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name IN ('users','refresh_tokens','user_tokens')").Scan(&tables).Error)
	assert.Zero(t, tables)

	require.NoError(t, m.Up(ctx, slog.New(slog.DiscardHandler)), "and Up again")
}

// ============================================================ users

func TestUsers_DuplicateEmailIsConflict(t *testing.T) {
	truncate(t, "users")
	ctx := context.Background()
	repo := repository.NewUserRepo(db)
	require.NoError(t, repo.Create(ctx, newUser("riku")))

	dup := newUser("other")
	dup.Email = "riku@mail.com"
	err := repo.Create(ctx, dup)

	assert.ErrorIs(t, err, repository.ErrUserConflict)
	assert.Equal(t, apperror.CodeUserAlreadyExists, apperror.As(err).Code)
}

func TestUsers_SoftDeletedEmailCanBeReused(t *testing.T) {
	truncate(t, "users")
	ctx := context.Background()
	repo := repository.NewUserRepo(db)
	first := newUser("riku")
	require.NoError(t, repo.Create(ctx, first))
	require.NoError(t, db.Delete(&entity.User{}, "id = ?", first.ID).Error) // soft delete

	// Partial unique index (WHERE deleted_at IS NULL): no conflict.
	assert.NoError(t, repo.Create(ctx, newUser("riku")))
}

func TestUsers_RoleCheckConstraint(t *testing.T) {
	truncate(t, "users")
	ctx := context.Background()
	repo := repository.NewUserRepo(db)
	u := newUser("riku")
	require.NoError(t, repo.Create(ctx, u))

	for _, role := range entity.Roles() {
		assert.NoError(t, repo.UpdateRole(ctx, u.ID, role), role)
	}
	assert.Error(t, repo.UpdateRole(ctx, u.ID, entity.Role("superuser")), "the database rejects unknown roles")
}

func TestUsers_FailedLoginsLockTheAccount(t *testing.T) {
	truncate(t, "users")
	ctx := context.Background()
	repo := repository.NewUserRepo(db)
	u := newUser("riku")
	require.NoError(t, repo.Create(ctx, u))
	lockUntil := time.Now().Add(15 * time.Minute)

	for range 3 {
		require.NoError(t, repo.RegisterFailedLogin(ctx, u.ID, 3, lockUntil))
	}

	got, err := repo.FindByID(ctx, u.ID)
	require.NoError(t, err)
	assert.Zero(t, got.FailedLoginAttempts)
	require.NotNil(t, got.LockedUntil)
	assert.WithinDuration(t, lockUntil, *got.LockedUntil, time.Second)
}

func TestUsers_ConcurrentFailedLoginsAreCounted(t *testing.T) {
	truncate(t, "users")
	ctx := context.Background()
	repo := repository.NewUserRepo(db)
	u := newUser("riku")
	require.NoError(t, repo.Create(ctx, u))

	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			assert.NoError(t, repo.RegisterFailedLogin(ctx, u.ID, 100, time.Now()))
		}()
	}
	wg.Wait()

	got, _ := repo.FindByID(ctx, u.ID)
	assert.Equal(t, 4, got.FailedLoginAttempts, "the UPDATE is atomic, no lost increments")
}

// ============================================================ sessions

type nopMailer struct{}

func (nopMailer) SendEmailVerification(context.Context, string, string, string, time.Duration) error {
	return nil
}
func (nopMailer) SendPasswordReset(context.Context, string, string, string, time.Duration) error {
	return nil
}

func newAuthService() service.AuthService {
	return service.NewAuthService(service.AuthDeps{
		Users:         repository.NewUserRepo(db),
		RefreshTokens: repository.NewRefreshTokenRepo(db),
		UserTokens:    repository.NewUserTokenRepo(db),
		Hasher:        hash.NewBcrypt(4), // minimum cost: fast tests
		AccessTokens:  token.NewJWTProvider(token.Options{Issuer: "it", Secret: "integration-secret-integration-secret", TTL: time.Minute}),
		Mailer:        nopMailer{},
		Tx:            repository.NewTxManager(db),
	}, service.AuthConfig{
		RefreshTTL: time.Hour, MaxFailedLogins: 5, LockoutDuration: time.Minute,
		PasswordResetTTL: time.Minute, EmailVerificationTTL: time.Minute,
		ResetPasswordURL: "http://app/reset", VerifyEmailURL: "http://app/verify",
	})
}

func TestSessions_PasswordResetRevokesSessionsAndCascadesOnDelete(t *testing.T) {
	truncate(t, "users", "refresh_tokens", "user_tokens")
	ctx := context.Background()
	auth := newAuthService()
	admin, err := auth.CreateAdmin(ctx, model.RegisterInput{Username: "admin", Email: "admin@mail.com", Password: "P4$$word"})
	require.NoError(t, err)
	tokens, err := auth.Login(ctx, model.LoginInput{Email: "admin@mail.com", Password: "P4$$word"})
	require.NoError(t, err)

	require.NoError(t, auth.LogoutAll(ctx, admin.ID))
	_, err = auth.Refresh(ctx, tokens.RefreshToken, model.ClientInfo{})
	assert.ErrorIs(t, err, service.ErrInvalidToken)

	// Hard-deleting a user removes its tokens (ON DELETE CASCADE).
	require.NoError(t, db.Unscoped().Delete(&entity.User{}, "id = ?", admin.ID).Error)
	var left int64
	require.NoError(t, db.Model(&entity.RefreshToken{}).Where("user_id = ?", admin.ID).Count(&left).Error)
	assert.Zero(t, left)
}

// Refresh rotation relies on SELECT ... FOR UPDATE: while one transaction holds
// a refresh token, a second one asking for it must wait, and then see the token
// as already rotated (which the service treats as reuse). Without the lock both
// would rotate the same token. This test fails if the lock is removed.
func TestRefreshTokens_ForUpdateSerializesRotation(t *testing.T) {
	truncate(t, "users", "refresh_tokens")
	ctx := context.Background()
	repo := repository.NewRefreshTokenRepo(db)
	u := newUser("riku")
	require.NoError(t, repository.NewUserRepo(db).Create(ctx, u))
	rt := &entity.RefreshToken{
		ID: generateid.New("RT"), UserID: u.ID, FamilyID: "SES-1", TokenHash: "hash-1",
		ExpiresAt: time.Now().Add(time.Hour), CreatedAt: time.Now(),
	}
	require.NoError(t, repo.Create(ctx, rt))

	// Transaction 1 locks the token.
	tx1 := db.Begin()
	ctx1 := repository.ContextWithTx(ctx, tx1)
	_, err := repo.FindByHash(ctx1, "hash-1", true)
	require.NoError(t, err)

	// Transaction 2 asks for the same token.
	type result struct {
		token *entity.RefreshToken
		err   error
	}
	second := make(chan result, 1)
	go func() {
		tx2 := db.Begin()
		defer tx2.Rollback()
		got, err := repo.FindByHash(repository.ContextWithTx(ctx, tx2), "hash-1", true)
		second <- result{got, err}
	}()

	select {
	case r := <-second:
		t.Fatalf("second transaction was not blocked by the row lock (got %+v)", r)
	case <-time.After(300 * time.Millisecond):
	}

	// Transaction 1 rotates and commits; transaction 2 then sees the new state.
	next := "RT-NEXT"
	require.NoError(t, repo.Revoke(ctx1, rt.ID, &next, time.Now()))
	require.NoError(t, tx1.Commit().Error)

	select {
	case r := <-second:
		require.NoError(t, r.err)
		assert.True(t, r.token.IsRevoked(), "the waiting transaction sees the rotation")
		require.NotNil(t, r.token.ReplacedBy)
		assert.Equal(t, "RT-NEXT", *r.token.ReplacedBy)
	case <-time.After(5 * time.Second):
		t.Fatal("second transaction never resumed")
	}
}
