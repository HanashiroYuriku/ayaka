package http

import (
	"be-ayaka/internal/core/entity"
	"be-ayaka/internal/core/service"
	"be-ayaka/internal/delivery/http/dto"
	"be-ayaka/internal/i18n"
	"be-ayaka/internal/middleware"
	"be-ayaka/pkg/response"
	"be-ayaka/pkg/validator"

	"github.com/gofiber/fiber/v2"
)

type UserHandler struct {
	users     service.UserService
	validator validator.Validator
}

func NewUserHandler(users service.UserService, v validator.Validator) *UserHandler {
	return &UserHandler{users: users, validator: v}
}

// GetMe returns the profile of the authenticated user.
//
//	@Summary		Current user
//	@Description	Get the profile of the authenticated user.
//	@Tags			Users
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.Response{data=dto.UserResponse}
//	@Failure		401	{object}	response.Response	"Missing or invalid token"
//	@Failure		404	{object}	response.Response	"User not found"
//	@Router			/api/v1/users/me [get]
func (h *UserHandler) GetMe(c *fiber.Ctx) error {
	userID, ok := middleware.UserID(c)
	if !ok {
		return middleware.ErrAuthRequired
	}

	profile, err := h.users.GetProfile(c.UserContext(), userID)
	if err != nil {
		return err
	}

	return c.JSON(response.Success(msg(c, i18n.MsgProfileRetrieved), dto.NewUserResponse(*profile), middleware.RequestID(c)))
}

// List returns a paginated list of users (admin only).
//
//	@Summary		List users
//	@Description	Paginated list of users, newest first. Requires the admin role.
//	@Tags			Users
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page		query		int	false	"Page number"	minimum(1)	default(1)
//	@Param			pageSize	query		int	false	"Page size"		minimum(1)	maximum(100)	default(10)
//	@Success		200			{object}	response.Response{data=[]dto.UserResponse,meta=dto.PaginationMeta}
//	@Failure		401			{object}	response.Response	"Missing or invalid token"
//	@Failure		403			{object}	response.Response	"Not an admin"
//	@Failure		422			{object}	response.Response	"Invalid pagination parameters"
//	@Router			/api/v1/users [get]
func (h *UserHandler) List(c *fiber.Ctx) error {
	var q dto.PaginationQuery
	if err := bindQuery(c, h.validator, &q); err != nil {
		return err
	}

	page, err := h.users.List(c.UserContext(), q.ToPageRequest())
	if err != nil {
		return err
	}

	items, meta := dto.NewPaginated(page, dto.NewUserResponse)
	return c.JSON(response.SuccessWithMeta(msg(c, i18n.MsgUsersRetrieved), items, meta, middleware.RequestID(c)))
}

// Get returns one user (admin only).
//
//	@Summary		Get a user
//	@Description	Get a user by ID. Requires the admin role.
//	@Tags			Users
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"User ID"
//	@Success		200	{object}	response.Response{data=dto.UserResponse}
//	@Failure		401	{object}	response.Response	"Missing or invalid token"
//	@Failure		403	{object}	response.Response	"Not an admin"
//	@Failure		404	{object}	response.Response	"User not found"
//	@Router			/api/v1/users/{id} [get]
func (h *UserHandler) Get(c *fiber.Ctx) error {
	profile, err := h.users.GetProfile(c.UserContext(), c.Params("id"))
	if err != nil {
		return err
	}
	return c.JSON(response.Success(msg(c, i18n.MsgUserRetrieved), dto.NewUserResponse(*profile), middleware.RequestID(c)))
}

// ChangeRole changes the role of a user (admin only).
//
//	@Summary		Change a user's role
//	@Description	Requires the admin role. Admins cannot change their own role. The new role applies from the user's next login or token refresh.
//	@Tags			Users
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"User ID"
//	@Param			request	body		dto.ChangeRoleRequest	true	"New role"
//	@Success		200		{object}	response.Response{data=dto.UserResponse}
//	@Failure		401		{object}	response.Response	"Missing or invalid token"
//	@Failure		403		{object}	response.Response	"Not an active admin, or own account"
//	@Failure		404		{object}	response.Response	"User not found"
//	@Failure		422		{object}	response.Response	"Unknown role"
//	@Router			/api/v1/users/{id}/role [put]
func (h *UserHandler) ChangeRole(c *fiber.Ctx) error {
	actorID, ok := middleware.UserID(c)
	if !ok {
		return middleware.ErrAuthRequired
	}
	var req dto.ChangeRoleRequest
	if err := bindBody(c, h.validator, &req); err != nil {
		return err
	}

	profile, err := h.users.ChangeRole(c.UserContext(), actorID, c.Params("id"), entity.Role(req.Role))
	if err != nil {
		return err
	}
	return c.JSON(response.Success(msg(c, i18n.MsgRoleChanged), dto.NewUserResponse(*profile), middleware.RequestID(c)))
}

// Disable blocks a user from signing in (admin only).
//
//	@Summary		Disable a user
//	@Description	Requires the admin role. Revokes every session of the user and blocks login. Access tokens already issued stay valid until they expire. Admins cannot disable themselves. Idempotent.
//	@Tags			Users
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"User ID"
//	@Success		200	{object}	response.Response{data=dto.UserResponse}
//	@Failure		401	{object}	response.Response	"Missing or invalid token"
//	@Failure		403	{object}	response.Response	"Not an active admin, or own account"
//	@Failure		404	{object}	response.Response	"User not found"
//	@Router			/api/v1/users/{id}/disable [post]
func (h *UserHandler) Disable(c *fiber.Ctx) error {
	return h.setDisabled(c, true, i18n.MsgUserDisabled)
}

// Enable lets a disabled user sign in again (admin only).
//
//	@Summary		Enable a user
//	@Description	Requires the admin role. The user has to sign in again. Idempotent.
//	@Tags			Users
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"User ID"
//	@Success		200	{object}	response.Response{data=dto.UserResponse}
//	@Failure		401	{object}	response.Response	"Missing or invalid token"
//	@Failure		403	{object}	response.Response	"Not an active admin, or own account"
//	@Failure		404	{object}	response.Response	"User not found"
//	@Router			/api/v1/users/{id}/enable [post]
func (h *UserHandler) Enable(c *fiber.Ctx) error {
	return h.setDisabled(c, false, i18n.MsgUserEnabled)
}

func (h *UserHandler) setDisabled(c *fiber.Ctx, disabled bool, message string) error {
	actorID, ok := middleware.UserID(c)
	if !ok {
		return middleware.ErrAuthRequired
	}
	profile, err := h.users.SetDisabled(c.UserContext(), actorID, c.Params("id"), disabled)
	if err != nil {
		return err
	}
	return c.JSON(response.Success(msg(c, message), dto.NewUserResponse(*profile), middleware.RequestID(c)))
}
