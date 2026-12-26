package validator_test

import (
	"context"
	"strings"
	"testing"

	"be-ayaka/internal/core/apperror"
	"be-ayaka/pkg/locale"
	"be-ayaka/pkg/validator"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type registerPayload struct {
	Username string `json:"username" validate:"required,min=3,max=20,username"`
	Email    string `json:"email" validate:"required,email,unique=accounts->email"`
	Password string `json:"password" validate:"required,complexpassword"`
}

type account struct {
	ID        uint
	Email     string
	DeletedAt gorm.DeletedAt
}

func newDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&account{}))
	return db
}

func TestValidate_Success(t *testing.T) {
	v := validator.New(newDB(t))

	err := v.Validate(context.Background(), &registerPayload{
		Username: "riku", Email: "riku@mail.com", Password: "P4$$word",
	})

	assert.NoError(t, err)
}

func TestValidate_FormatErrorsReturn422WithFields(t *testing.T) {
	v := validator.New(newDB(t))

	err := v.Validate(context.Background(), &registerPayload{
		Username: "a b", Email: "not-an-email", Password: "weak",
	})

	require.ErrorIs(t, err, apperror.ErrValidation)
	fields := apperror.As(err).Fields
	assert.Contains(t, fields, "username")
	assert.Contains(t, fields, "email")
	assert.Equal(t, "Password must be 8-64 characters (max 72 bytes) and contain uppercase, lowercase, number and special character", fields["password"])
}

func TestValidate_UniqueReturnsConflict_IgnoringSoftDeleted(t *testing.T) {
	db := newDB(t)
	v := validator.New(db)
	require.NoError(t, db.Create(&account{Email: "taken@mail.com"}).Error)
	deleted := &account{Email: "deleted@mail.com"}
	require.NoError(t, db.Create(deleted).Error)
	require.NoError(t, db.Delete(deleted).Error)

	err := v.Validate(context.Background(), &registerPayload{
		Username: "riku", Email: "taken@mail.com", Password: "P4$$word",
	})
	require.ErrorIs(t, err, apperror.ErrConflict)
	assert.Equal(t, "Email already exists", apperror.As(err).Fields["email"])

	err = v.Validate(context.Background(), &registerPayload{
		Username: "riku", Email: "deleted@mail.com", Password: "P4$$word",
	})
	assert.NoError(t, err)
}

// Regression: 64 characters can exceed bcrypt's 72-byte limit with multi-byte
// characters, which used to fail at hashing time with a 500.
func TestValidate_PasswordByteLimit(t *testing.T) {
	v := validator.New(newDB(t))
	multiByte := "Aa1!" + strings.Repeat("é", 60) // 64 characters, 124 bytes

	err := v.Validate(context.Background(), &registerPayload{
		Username: "riku", Email: "riku@mail.com", Password: multiByte,
	})
	require.ErrorIs(t, err, apperror.ErrValidation)
	assert.Contains(t, apperror.As(err).Fields, "password")

	type login struct {
		Password string `json:"password" validate:"required,maxbytes=72"`
	}
	err = v.Validate(context.Background(), &login{Password: multiByte})
	require.ErrorIs(t, err, apperror.ErrValidation)
	assert.Equal(t, "Password must be at most 72 bytes long", apperror.As(err).Fields["password"])

	assert.NoError(t, v.Validate(context.Background(), &login{Password: strings.Repeat("a", 72)}))
}

// The contract keys nested errors by their dotted JSON path: lines.0.quantity.
func TestValidate_NestedFieldPaths(t *testing.T) {
	type line struct {
		SKU      string `json:"sku" validate:"required"`
		Quantity int    `json:"quantity" validate:"min=1"`
	}
	type address struct {
		City string `json:"city" validate:"required"`
	}
	type order struct {
		Note    string            `json:"note" validate:"max=5"`
		Address address           `json:"shippingAddress"`
		Lines   []line            `json:"lines" validate:"required,dive"`
		Tags    map[string]string `json:"tags" validate:"dive,max=3"`
	}

	err := validator.New(nil).Validate(context.Background(), &order{
		Note:  "too long",
		Lines: []line{{SKU: "A", Quantity: 1}, {Quantity: 0}},
		Tags:  map[string]string{"color": "purple"},
	})

	require.ErrorIs(t, err, apperror.ErrValidation)
	fields := apperror.As(err).Fields
	for _, key := range []string{"note", "shippingAddress.city", "lines.1.sku", "lines.1.quantity", "tags.color"} {
		assert.Contains(t, fields, key)
	}
	assert.NotContains(t, fields, "lines.0.sku", "valid items produce no error")
	assert.Len(t, fields, 5)
}

func TestValidate_FieldMessagesFollowLocale(t *testing.T) {
	v := validator.New(newDB(t))
	payload := &registerPayload{Username: "a b", Email: "", Password: "weak"}

	err := v.Validate(locale.WithContext(context.Background(), locale.Indonesian), payload)
	require.ErrorIs(t, err, apperror.ErrValidation)
	fields := apperror.As(err).Fields
	assert.Equal(t, "Email wajib diisi", fields["email"])
	assert.Equal(t, "Username hanya boleh berisi huruf, angka, garis bawah, tanda hubung, dan titik", fields["username"])
	assert.Contains(t, fields["password"], "harus 8-64 karakter")

	err = v.Validate(context.Background(), payload)
	assert.Equal(t, "Email is a required field", apperror.As(err).Fields["email"], "default locale is English")
}

func TestValidate_UniqueHasCode(t *testing.T) {
	db := newDB(t)
	require.NoError(t, db.Create(&account{Email: "taken@mail.com"}).Error)

	err := validator.New(db).Validate(context.Background(), &registerPayload{
		Username: "riku", Email: "taken@mail.com", Password: "P4$$word",
	})

	require.ErrorIs(t, err, apperror.ErrConflict)
	assert.Equal(t, apperror.CodeAlreadyExists, apperror.As(err).Code)
}
