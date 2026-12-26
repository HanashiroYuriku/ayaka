package service

import (
	"context"
	"log/slog"
	"time"

	"be-ayaka/internal/core/apperror"
	"be-ayaka/internal/core/entity"
	"be-ayaka/internal/core/model"
	"be-ayaka/pkg/logger"
)

var (
	ErrCannotModifySelf = apperror.Forbidden("You cannot change the role or status of your own account.").WithCode(apperror.CodeCannotModifySelf)
	ErrNotActiveAdmin   = apperror.Forbidden("You don't have permission to do this.").WithCode(apperror.CodePermissionDenied)
	errTargetNotFound   = apperror.NotFound("User not found.").WithCode(apperror.CodeUserNotFound)
)

// ChangeRole changes the role of userID. The new role applies to access tokens
// issued from the user's next login or refresh.
func (s *userService) ChangeRole(ctx context.Context, actorID, userID string, role entity.Role) (*model.UserProfile, error) {
	if err := validateRole(role); err != nil {
		return nil, err
	}
	return s.administer(ctx, actorID, userID, func(ctx context.Context, target *entity.User) error {
		if target.Role == role {
			return nil
		}
		if err := s.users.UpdateRole(ctx, target.ID, role); err != nil {
			return err
		}
		logger.FromContext(ctx).Info("user role changed", slog.String("target_user_id", target.ID),
			slog.String("from", target.Role.String()), slog.String("to", role.String()))
		target.Role = role
		return nil
	})
}

// SetDisabled disables or enables userID. Disabling signs the user out of every
// session; access tokens already issued stay valid until they expire.
func (s *userService) SetDisabled(ctx context.Context, actorID, userID string, disabled bool) (*model.UserProfile, error) {
	return s.administer(ctx, actorID, userID, func(ctx context.Context, target *entity.User) error {
		if target.IsDisabled() == disabled {
			return nil
		}
		now := time.Now()
		var at *time.Time
		if disabled {
			at = &now
		}
		if err := s.users.SetDisabled(ctx, target.ID, at); err != nil {
			return err
		}
		if disabled {
			if err := s.refreshTokens.RevokeAllForUser(ctx, target.ID, now); err != nil {
				return err
			}
		}
		logger.FromContext(ctx).Info("user status changed",
			slog.String("target_user_id", target.ID), slog.Bool("disabled", disabled))
		target.DisabledAt = at
		return nil
	})
}

// administer runs change on userID on behalf of the administrator actorID.
//
// The actor's access token may be older than their own demotion or suspension,
// so their status is read again from the database. Both accounts stay locked
// until the change commits: two admins demoting each other are serialized and
// the second one is refused. Because nobody can target themselves either, there
// is always at least one active administrator left.
func (s *userService) administer(ctx context.Context, actorID, userID string, change func(context.Context, *entity.User) error) (*model.UserProfile, error) {
	if actorID == userID {
		return nil, ErrCannotModifySelf
	}

	var profile model.UserProfile
	err := s.tx.WithTx(ctx, func(ctx context.Context) error {
		users, err := s.users.LockByIDs(ctx, actorID, userID)
		if err != nil {
			return err
		}
		var actor, target *entity.User
		for i := range users {
			switch users[i].ID {
			case actorID:
				actor = &users[i]
			case userID:
				target = &users[i]
			}
		}
		if actor == nil || !actor.IsActiveAdmin() {
			return ErrNotActiveAdmin
		}
		if target == nil {
			return errTargetNotFound
		}

		if err := change(ctx, target); err != nil {
			return err
		}
		profile = model.NewUserProfile(target)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &profile, nil
}
