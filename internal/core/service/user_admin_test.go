package service_test

import (
	"time"

	"be-ayaka/internal/core/apperror"
	"be-ayaka/internal/core/entity"
	"be-ayaka/internal/core/service"

	"github.com/stretchr/testify/mock"
)

func userWith(id string, role entity.Role, disabled bool) entity.User {
	u := entity.User{Username: id, Role: role}
	u.ID = id
	if disabled {
		at := time.Now().Add(-time.Hour)
		u.DisabledAt = &at
	}
	return u
}

func (s *UserServiceSuite) locked(users ...entity.User) {
	s.users.On("LockByIDs", s.ctx, []string{"ADMIN", "USR-1"}).Return(users, nil).Once()
}

func (s *UserServiceSuite) TestChangeRole_Success() {
	s.locked(userWith("ADMIN", entity.RoleAdmin, false), userWith("USR-1", entity.RoleUser, false))
	s.users.On("UpdateRole", s.ctx, "USR-1", entity.RoleManager).Return(nil).Once()

	profile, err := s.svc.ChangeRole(s.ctx, "ADMIN", "USR-1", entity.RoleManager)

	s.Require().NoError(err)
	s.Equal(entity.RoleManager, profile.Role)
	s.Equal(1, s.tx.Count, "check and change happen in one transaction")
}

func (s *UserServiceSuite) TestChangeRole_SameOrUnknownRole() {
	s.locked(userWith("ADMIN", entity.RoleAdmin, false), userWith("USR-1", entity.RoleCashier, false))
	_, err := s.svc.ChangeRole(s.ctx, "ADMIN", "USR-1", entity.RoleCashier)
	s.NoError(err, "nothing to update")

	_, err = s.svc.ChangeRole(s.ctx, "ADMIN", "USR-1", entity.Role("superuser"))
	s.ErrorIs(err, apperror.ErrValidation)
}

func (s *UserServiceSuite) TestAdministration_OwnAccountIsRefused() {
	_, err := s.svc.ChangeRole(s.ctx, "ADMIN", "ADMIN", entity.RoleUser)
	s.ErrorIs(err, service.ErrCannotModifySelf)

	_, err = s.svc.SetDisabled(s.ctx, "ADMIN", "ADMIN", true)
	s.ErrorIs(err, service.ErrCannotModifySelf)
}

// The access token still says "admin", the database does not.
func (s *UserServiceSuite) TestAdministration_FormerAdminIsRefused() {
	target := userWith("USR-1", entity.RoleUser, false)
	for name, actors := range map[string][]entity.User{
		"demoted":  {userWith("ADMIN", entity.RoleUser, false), target},
		"disabled": {userWith("ADMIN", entity.RoleAdmin, true), target},
		"deleted":  {target},
	} {
		s.locked(actors...)
		_, err := s.svc.SetDisabled(s.ctx, "ADMIN", "USR-1", true)
		s.ErrorIs(err, service.ErrNotActiveAdmin, name)
	}
}

func (s *UserServiceSuite) TestAdministration_UnknownTarget() {
	s.locked(userWith("ADMIN", entity.RoleAdmin, false))

	_, err := s.svc.SetDisabled(s.ctx, "ADMIN", "USR-1", true)

	s.Equal(apperror.CodeUserNotFound, apperror.As(err).Code)
}

func (s *UserServiceSuite) TestSetDisabled_DisableRevokesSessions() {
	s.locked(userWith("ADMIN", entity.RoleAdmin, false), userWith("USR-1", entity.RoleUser, false))
	s.users.On("SetDisabled", s.ctx, "USR-1", mock.MatchedBy(func(at *time.Time) bool { return at != nil })).Return(nil).Once()
	s.refresh.On("RevokeAllForUser", s.ctx, "USR-1", mock.Anything).Return(nil).Once()

	profile, err := s.svc.SetDisabled(s.ctx, "ADMIN", "USR-1", true)

	s.Require().NoError(err)
	s.True(profile.Disabled)
}

func (s *UserServiceSuite) TestSetDisabled_EnableAndIdempotent() {
	s.locked(userWith("ADMIN", entity.RoleAdmin, false), userWith("USR-1", entity.RoleUser, true))
	s.users.On("SetDisabled", s.ctx, "USR-1", (*time.Time)(nil)).Return(nil).Once()
	profile, err := s.svc.SetDisabled(s.ctx, "ADMIN", "USR-1", false)
	s.Require().NoError(err)
	s.False(profile.Disabled)

	s.locked(userWith("ADMIN", entity.RoleAdmin, false), userWith("USR-1", entity.RoleUser, true))
	profile, err = s.svc.SetDisabled(s.ctx, "ADMIN", "USR-1", true)
	s.Require().NoError(err)
	s.True(profile.Disabled, "already disabled: nothing is written")
}
