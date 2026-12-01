package service

import (
	"context"
	"fmt"
	"strings"

	"be-ayaka/internal/core/apperror"
	"be-ayaka/internal/core/entity"
	"be-ayaka/internal/core/model"
	"be-ayaka/internal/core/port"
)

// UserService handles user related use cases.
type UserService interface {
	GetProfile(ctx context.Context, userID string) (*model.UserProfile, error)
	List(ctx context.Context, page model.PageRequest) (*model.Page[model.UserProfile], error)
	// SetRole changes the role of the user with the given email. The new role
	// applies to access tokens issued from the next login or refresh.
	SetRole(ctx context.Context, email string, role entity.Role) (*model.UserProfile, error)
}

type userService struct {
	users port.UserRepository
}

func NewUserService(users port.UserRepository) UserService {
	return &userService{users: users}
}

func (s *userService) GetProfile(ctx context.Context, userID string) (*model.UserProfile, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	profile := model.NewUserProfile(user)
	return &profile, nil
}

func (s *userService) List(ctx context.Context, req model.PageRequest) (*model.Page[model.UserProfile], error) {
	req = req.Normalize()

	users, total, err := s.users.List(ctx, req)
	if err != nil {
		return nil, err
	}

	page := model.MapPage(model.NewPage(users, total, req), func(u entity.User) model.UserProfile {
		return model.NewUserProfile(&u)
	})
	return &page, nil
}

func (s *userService) SetRole(ctx context.Context, email string, role entity.Role) (*model.UserProfile, error) {
	if !role.IsValid() {
		names := make([]string, 0, len(entity.Roles()))
		for _, r := range entity.Roles() {
			names = append(names, r.String())
		}
		return nil, apperror.Validation(map[string]string{
			"role": fmt.Sprintf("Role must be one of: %s", strings.Join(names, ", ")),
		})
	}

	user, err := s.users.FindByEmail(ctx, normalizeEmail(email))
	if err != nil {
		return nil, err
	}
	if err := s.users.UpdateRole(ctx, user.ID, role); err != nil {
		return nil, err
	}

	user.Role = role
	profile := model.NewUserProfile(user)
	return &profile, nil
}
