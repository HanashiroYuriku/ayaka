package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"

	"be-ayaka/internal/core/apperror"
	"be-ayaka/pkg/locale"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errorCodes reads every string constant declared in apperror/codes.go, so a
// new code cannot be added without a translation.
func errorCodes(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "../core/apperror/codes.go", nil, 0)
	require.NoError(t, err)

	var codes []string
	ast.Inspect(file, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			v, _ := strconv.Unquote(lit.Value)
			codes = append(codes, v)
		}
		return true
	})
	require.NotEmpty(t, codes)
	return codes
}

func TestCatalog_EveryErrorCodeIsTranslated(t *testing.T) {
	for _, code := range errorCodes(t) {
		_, ok := Lookup(locale.Indonesian, code)
		assert.True(t, ok, "missing Indonesian translation for error code %s", code)
	}
	for kind, key := range kindKeys {
		_, ok := Lookup(locale.Indonesian, key)
		assert.True(t, ok, "missing Indonesian translation for kind %d (%s)", kind, key)
	}
}

func TestCatalog_EverySuccessAndHTTPKeyExistsInEveryLocale(t *testing.T) {
	keys := []string{
		MsgRegistered, MsgLoggedIn, MsgTokenRefreshed, MsgLoggedOut, MsgLoggedOutAll, MsgPasswordChanged,
		MsgEmailSentIfExists, MsgPasswordReset, MsgEmailVerified, MsgProfileRetrieved, MsgUsersRetrieved,
		MsgUserRetrieved, MsgRoleChanged, MsgUserDisabled, MsgUserEnabled,
	}
	for _, code := range httpCodes {
		keys = append(keys, code)
	}
	for loc := range catalog {
		for _, key := range keys {
			_, ok := Lookup(loc, key)
			assert.True(t, ok, "missing %s message %s", loc, key)
		}
	}
}

func TestError_TranslatesByCodeKindAndField(t *testing.T) {
	wrongPassword := apperror.New(apperror.KindValidation, "Current password is incorrect.").
		WithCode(apperror.CodeInvalidCurrentPassword).
		WithFields(map[string]string{"currentPassword": "Current password is incorrect.", "other": "untouched"})

	msg, fields := Error(locale.Indonesian, wrongPassword)
	assert.Equal(t, "Password saat ini salah.", msg)
	assert.Equal(t, "Password saat ini salah.", fields["currentPassword"])
	assert.Equal(t, "untouched", fields["other"], "fields without a translation keep their text")

	msg, _ = Error(locale.English, wrongPassword)
	assert.Equal(t, "Current password is incorrect.", msg, "English comes from the error itself")

	msg, _ = Error(locale.Indonesian, apperror.Internal(nil))
	assert.Equal(t, "Terjadi kesalahan. Silakan coba lagi nanti.", msg, "kind default")

	msg, _ = Error(locale.Indonesian, apperror.NotFound("Order not found."))
	assert.Equal(t, "Order not found.", msg, "no code and a custom message: keep English")
}

func TestMessageAndHTTPStatus(t *testing.T) {
	assert.Equal(t, "Berhasil masuk", Message(locale.Indonesian, MsgLoggedIn))
	assert.Equal(t, "Login successful", Message("fr", MsgLoggedIn), "unknown locale falls back to English")

	code, msg, ok := HTTPStatus(locale.Indonesian, 404)
	assert.True(t, ok)
	assert.Equal(t, "ROUTE_NOT_FOUND", code)
	assert.Equal(t, "Endpoint yang diminta tidak ada.", msg)

	_, _, ok = HTTPStatus(locale.English, 418)
	assert.False(t, ok)
}
