// Package validator wraps go-playground/validator with custom, database-aware
// rules and converts failures into apperror values. Field messages are
// translated into the request's locale (pkg/locale).
package validator

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"be-ayaka/internal/core/apperror"
	"be-ayaka/pkg/locale"

	"github.com/go-playground/locales/en"
	"github.com/go-playground/locales/id"
	ut "github.com/go-playground/universal-translator"
	"github.com/go-playground/validator/v10"
	entranslations "github.com/go-playground/validator/v10/translations/en"
	idtranslations "github.com/go-playground/validator/v10/translations/id"
	"gorm.io/gorm"
)

// Validator validates request payloads.
type Validator interface {
	Validate(ctx context.Context, data any) error
}

var (
	usernameRegex   = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)
	identifierRegex = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
)

const specialChars = `!@#$%^&*()_-+={[}]|\:;"'<,>.?/~` + "`"

// Errors returned when only database-aware rules failed.
var (
	errAlreadyExists = apperror.Conflict("Some values are already in use.").
				WithCode(apperror.CodeAlreadyExists)
	errReferenceNotFound = apperror.NotFound("Some referenced data does not exist.").
				WithCode(apperror.CodeReferenceNotFound)
)

// messages are the custom field messages per locale. {0} is the field label,
// {1} the rule parameter.
var messages = map[string]map[string]string{
	locale.English: {
		"required":        "{0} is a required field",
		"email":           "{0} must be a valid email address",
		"unique":          "{0} already exists",
		"incolumn":        "{0} does not exist",
		"complexpassword": "{0} must be 8-64 characters (max 72 bytes) and contain uppercase, lowercase, number and special character",
		"whitespace":      "{0} cannot contain spaces",
		"username":        "{0} can only contain letters, numbers, underscores, hyphens and dots",
		"maxbytes":        "{0} must be at most {1} bytes long",
	},
	locale.Indonesian: {
		"required":        "{0} wajib diisi",
		"email":           "{0} harus berupa alamat email yang valid",
		"unique":          "{0} sudah digunakan",
		"incolumn":        "{0} tidak ditemukan",
		"complexpassword": "{0} harus 8-64 karakter (maks. 72 byte) dan mengandung huruf besar, huruf kecil, angka, dan karakter khusus",
		"whitespace":      "{0} tidak boleh mengandung spasi",
		"username":        "{0} hanya boleh berisi huruf, angka, garis bawah, tanda hubung, dan titik",
		"maxbytes":        "{0} maksimal {1} byte",
	},
}

// GoValidator implements Validator using go-playground/validator.
type GoValidator struct {
	validate *validator.Validate
	// trans holds one translator per supported locale.
	trans map[string]ut.Translator
	db    *gorm.DB
	// softDelete caches whether a table has a deleted_at column.
	softDelete sync.Map
}

// New creates a validator. db may be nil when the DB-aware tags
// (unique, incolumn) are not used, e.g. in unit tests.
func New(db *gorm.DB) *GoValidator {
	v := validator.New(validator.WithRequiredStructEnabled())

	uni := ut.New(en.New(), en.New(), id.New())
	enTrans, _ := uni.GetTranslator(locale.English)
	idTrans, _ := uni.GetTranslator(locale.Indonesian)
	_ = entranslations.RegisterDefaultTranslations(v, enTrans)
	_ = idtranslations.RegisterDefaultTranslations(v, idTrans)

	// Report JSON/query field names instead of Go struct field names.
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		for _, tag := range []string{"json", "query", "params", "form"} {
			name := strings.SplitN(f.Tag.Get(tag), ",", 2)[0]
			if name == "-" {
				return ""
			}
			if name != "" {
				return name
			}
		}
		return f.Name
	})

	gv := &GoValidator{
		validate: v,
		trans:    map[string]ut.Translator{locale.English: enTrans, locale.Indonesian: idTrans},
		db:       db,
	}
	gv.registerRules()
	return gv
}

// Validate validates data and returns, with field messages in the locale of ctx:
//   - apperror KindValidation (422) for format errors,
//   - apperror KindConflict (409) when only `unique` rules failed,
//   - apperror KindNotFound (404) when only `incolumn` rules failed.
func (v *GoValidator) Validate(ctx context.Context, data any) error {
	err := v.validate.StructCtx(ctx, data)
	if err == nil {
		return nil
	}

	var vErrs validator.ValidationErrors
	if !errors.As(err, &vErrs) {
		return apperror.Internal(fmt.Errorf("validate: %w", err))
	}

	trans, ok := v.trans[locale.FromContext(ctx)]
	if !ok {
		trans = v.trans[locale.Default]
	}

	fields := make(map[string]string, len(vErrs))
	var conflict, notFound, format bool
	for _, fe := range vErrs {
		switch fe.Tag() {
		case "unique":
			conflict = true
		case "incolumn":
			notFound = true
		default:
			format = true
		}
		key := fieldPath(fe)
		if _, exists := fields[key]; !exists {
			fields[key] = fe.Translate(trans)
		}
	}

	switch {
	case format:
		return apperror.Validation(fields)
	case notFound:
		return errReferenceNotFound.WithFields(fields)
	case conflict:
		return errAlreadyExists.WithFields(fields)
	}
	return apperror.Validation(fields)
}

func (v *GoValidator) registerRules() {
	rules := map[string]validator.FuncCtx{
		"unique":          v.unique,
		"incolumn":        v.inColumn,
		"complexpassword": complexPassword,
		"whitespace":      noWhitespace,
		"username":        username,
		"maxbytes":        maxBytes,
	}
	for tag, fn := range rules {
		_ = v.validate.RegisterValidationCtx(tag, fn)
	}

	// Custom messages, also overriding some defaults (required, email).
	for loc, msgs := range messages {
		for tag, msg := range msgs {
			v.registerMessage(v.trans[loc], tag, msg)
		}
	}
}

func (v *GoValidator) registerMessage(trans ut.Translator, tag, msg string) {
	_ = v.validate.RegisterTranslation(tag, trans,
		func(t ut.Translator) error { return t.Add(tag, msg, true) },
		func(t ut.Translator, fe validator.FieldError) string {
			s, _ := t.T(tag, toProperCase(fe.Field()), fe.Param())
			return s
		},
	)
}

// unique=table->column: the value must not exist yet (soft-deleted rows ignored).
func (v *GoValidator) unique(ctx context.Context, fl validator.FieldLevel) bool {
	count, ok := v.count(ctx, fl)
	return ok && count == 0
}

// incolumn=table->column: the value must exist (empty values are skipped; combine with required).
func (v *GoValidator) inColumn(ctx context.Context, fl validator.FieldLevel) bool {
	if fl.Field().String() == "" {
		return true
	}
	count, ok := v.count(ctx, fl)
	return ok && count > 0
}

func (v *GoValidator) count(ctx context.Context, fl validator.FieldLevel) (int64, bool) {
	if v.db == nil {
		panic("validator: unique/incolumn tags require a database connection")
	}
	table, column, found := strings.Cut(fl.Param(), "->")
	// Table/column come from struct tags, but validate them anyway to make SQL
	// injection impossible even if a tag is built dynamically.
	if !found || !identifierRegex.MatchString(table) || !identifierRegex.MatchString(column) {
		panic(fmt.Sprintf("validator: invalid table->column param %q", fl.Param()))
	}

	q := v.db.WithContext(ctx).Table(table).Where(column+" = ?", fl.Field().Interface())
	if v.hasSoftDelete(table) {
		q = q.Where("deleted_at IS NULL")
	}

	var count int64
	if err := q.Count(&count).Error; err != nil {
		return 0, false
	}
	return count, true
}

func (v *GoValidator) hasSoftDelete(table string) bool {
	if cached, ok := v.softDelete.Load(table); ok {
		return cached.(bool)
	}
	has := v.db.Migrator().HasColumn(table, "deleted_at")
	v.softDelete.Store(table, has)
	return has
}

// MaxPasswordBytes is the bcrypt input limit; longer passwords cannot be hashed.
const MaxPasswordBytes = 72

func complexPassword(_ context.Context, fl validator.FieldLevel) bool {
	password := fl.Field().String()
	// Count characters for the policy, but also bytes: multi-byte characters
	// could otherwise exceed the bcrypt limit and fail at hashing time.
	if n := len([]rune(password)); n < 8 || n > 64 || len(password) > MaxPasswordBytes {
		return false
	}
	var lower, upper, digit, special bool
	for _, r := range password {
		switch {
		case unicode.IsLower(r):
			lower = true
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsDigit(r):
			digit = true
		case strings.ContainsRune(specialChars, r):
			special = true
		}
	}
	return lower && upper && digit && special
}

// maxbytes=N: the UTF-8 byte length must be <= N (validator's max counts characters).
func maxBytes(_ context.Context, fl validator.FieldLevel) bool {
	limit, err := strconv.Atoi(fl.Param())
	if err != nil {
		panic(fmt.Sprintf("validator: invalid maxbytes param %q", fl.Param()))
	}
	return len(fl.Field().String()) <= limit
}

func noWhitespace(_ context.Context, fl validator.FieldLevel) bool {
	return strings.IndexFunc(fl.Field().String(), unicode.IsSpace) == -1
}

func username(_ context.Context, fl validator.FieldLevel) bool {
	return usernameRegex.MatchString(fl.Field().String())
}

// toProperCase converts "displayName" / "display_name" into "Display Name".
func toProperCase(input string) string {
	input = strings.ReplaceAll(input, "_", " ")

	var b strings.Builder
	runes := []rune(input)
	for i, r := range runes {
		if i > 0 && unicode.IsUpper(r) && runes[i-1] != ' ' {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
	}

	words := strings.Fields(b.String())
	for i, w := range words {
		rs := []rune(strings.ToLower(w))
		rs[0] = unicode.ToUpper(rs[0])
		words[i] = string(rs)
	}
	return strings.Join(words, " ")
}

// fieldPath returns the request path of the failed field, using JSON names and
// dots for nesting, as the API contract requires:
//
//	createOrderRequest.lines[0].quantity -> lines.0.quantity
//	request.address.city                 -> address.city
//	request.email                        -> email
func fieldPath(fe validator.FieldError) string {
	ns := fe.Namespace()
	// Drop the top-level struct name (it is not part of the request body).
	if _, rest, found := strings.Cut(ns, "."); found {
		ns = rest
	}
	ns = strings.ReplaceAll(ns, "[", ".")
	return strings.ReplaceAll(ns, "]", "")
}
