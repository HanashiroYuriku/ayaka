package dto_test

import (
	"context"
	"testing"

	"be-ayaka/internal/core/apperror"
	"be-ayaka/internal/core/entity"
	"be-ayaka/internal/delivery/http/dto"
	"be-ayaka/pkg/validator"

	"github.com/stretchr/testify/assert"
)

// The oneof rule repeats entity.Roles(): this fails when a role is added to one only.
func TestChangeRoleRequest_AcceptsExactlyTheKnownRoles(t *testing.T) {
	v := validator.New(nil)
	for _, role := range entity.Roles() {
		assert.NoError(t, v.Validate(context.Background(), &dto.ChangeRoleRequest{Role: role.String()}), role)
	}
	for _, bad := range []string{"", "superuser", "Admin"} {
		err := v.Validate(context.Background(), &dto.ChangeRoleRequest{Role: bad})
		assert.ErrorIs(t, err, apperror.ErrValidation, bad)
		assert.Contains(t, apperror.As(err).Fields, "role")
	}
}
