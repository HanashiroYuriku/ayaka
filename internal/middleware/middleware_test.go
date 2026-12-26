package middleware_test

import (
	"errors"
	"testing"
	"time"

	"be-ayaka/internal/core/apperror"
	"be-ayaka/internal/core/entity"
	"be-ayaka/internal/core/model"
	"be-ayaka/internal/middleware"
	"be-ayaka/internal/testingutils"
	"be-ayaka/internal/testingutils/mocks"
	"be-ayaka/pkg/response"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ok(c *fiber.Ctx) error { return c.SendString("ok") }

// ============================================================ RequireAuth / RequireRole

func newAuthApp(tokens *mocks.AccessTokenProvider, roles ...entity.Role) *fiber.App {
	app := testingutils.NewTestApp()
	chain := []fiber.Handler{middleware.RequireAuth(tokens)}
	if len(roles) > 0 {
		chain = append(chain, middleware.RequireRole(roles...))
	}
	chain = append(chain, func(c *fiber.Ctx) error {
		id, _ := middleware.UserID(c)
		return c.SendString(id)
	})
	app.Get("/protected", chain...)
	return app
}

func TestRequireAuth(t *testing.T) {
	tokens := new(mocks.AccessTokenProvider)
	tokens.On("Parse", "good").
		Return(&model.TokenClaims{UserID: "USR-1", Role: entity.RoleUser}, nil)
	tokens.On("Parse", "expired").
		Return(nil, apperror.Unauthorized("token expired"))

	app := newAuthApp(tokens)

	tests := []struct {
		name   string
		header string
		status int
	}{
		{"missing header", "", fiber.StatusUnauthorized},
		{"wrong scheme", "Basic abc", fiber.StatusUnauthorized},
		{"empty token", "Bearer ", fiber.StatusUnauthorized},
		{"expired token", "Bearer expired", fiber.StatusUnauthorized},
		{"valid token", "Bearer good", fiber.StatusOK},
		{"scheme is case-insensitive", "bearer good", fiber.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := testingutils.MakeJSONRequest(fiber.MethodGet, "/protected", nil)
			if tt.header != "" {
				req.Header.Set(fiber.HeaderAuthorization, tt.header)
			}
			resp, err := app.Test(req)
			require.NoError(t, err)
			assert.Equal(t, tt.status, resp.StatusCode)
		})
	}
}

func TestRequireRole(t *testing.T) {
	tokens := new(mocks.AccessTokenProvider)
	tokens.On("Parse", "user").Return(&model.TokenClaims{UserID: "U", Role: entity.RoleUser}, nil)
	tokens.On("Parse", "admin").Return(&model.TokenClaims{UserID: "A", Role: entity.RoleAdmin}, nil)

	app := newAuthApp(tokens, entity.RoleAdmin)

	req := testingutils.MakeJSONRequest(fiber.MethodGet, "/protected", nil, testingutils.WithAuth("user"))
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusForbidden, resp.StatusCode)

	req = testingutils.MakeJSONRequest(fiber.MethodGet, "/protected", nil, testingutils.WithAuth("admin"))
	resp, err = app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

// ============================================================ ErrorHandler / Recover

func TestErrorHandler_Mapping(t *testing.T) {
	tests := []struct {
		err    error
		status int
		code   response.Status
	}{
		{apperror.BadRequest("x"), fiber.StatusBadRequest, response.BadRequest},
		{apperror.Validation(map[string]string{"f": "bad"}), fiber.StatusUnprocessableEntity, response.UnprocessableEntity},
		{apperror.Unauthorized("x"), fiber.StatusUnauthorized, response.Unauthorized},
		{apperror.Forbidden("x"), fiber.StatusForbidden, response.Forbidden},
		{apperror.NotFound("x"), fiber.StatusNotFound, response.DataNotFound},
		{apperror.Conflict("x"), fiber.StatusConflict, response.DataConflict},
		{apperror.TooManyRequests("x"), fiber.StatusTooManyRequests, response.TooManyRequests},
		{errors.New("raw error"), fiber.StatusInternalServerError, response.InternalServerError},
		{fiber.ErrMethodNotAllowed, fiber.StatusMethodNotAllowed, response.MethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.err.Error(), func(t *testing.T) {
			app := testingutils.NewTestApp()
			app.Get("/", func(*fiber.Ctx) error { return tt.err })

			resp, err := app.Test(testingutils.MakeJSONRequest(fiber.MethodGet, "/", nil))
			require.NoError(t, err)

			assert.Equal(t, tt.status, resp.StatusCode)
			assert.Equal(t, tt.code.String(), testingutils.DecodeResponse(t, resp).Status)
		})
	}
}

func TestUnknownRoute_Returns404Envelope(t *testing.T) {
	app := testingutils.NewTestApp()

	resp, err := app.Test(testingutils.MakeJSONRequest(fiber.MethodGet, "/does-not-exist", nil))
	require.NoError(t, err)

	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
	assert.Equal(t, response.DataNotFound.String(), testingutils.DecodeResponse(t, resp).Status)
}

func TestRecover_PanicBecomes500(t *testing.T) {
	app := testingutils.NewTestApp()
	app.Get("/panic", func(*fiber.Ctx) error { panic("kaboom") })

	resp, err := app.Test(testingutils.MakeJSONRequest(fiber.MethodGet, "/panic", nil))
	require.NoError(t, err)

	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
	body := testingutils.DecodeResponse(t, resp)
	assert.Equal(t, "Something went wrong. Please try again later.", body.Message)
	assert.Equal(t, "TEST-REQUEST-ID", body.RequestID)
}

func TestRequestID_GeneratedWhenMissing(t *testing.T) {
	app := testingutils.NewTestApp()
	app.Get("/", ok)

	req := testingutils.MakeJSONRequest(fiber.MethodGet, "/", nil)
	req.Header.Del(fiber.HeaderXRequestID)
	resp, err := app.Test(req)
	require.NoError(t, err)

	assert.Regexp(t, `^REQ-[0-9a-f]{32}$`, resp.Header.Get(fiber.HeaderXRequestID))
}

func TestRateLimit(t *testing.T) {
	app := testingutils.NewTestApp()
	app.Get("/", middleware.RateLimit(2, time.Minute), ok)

	for i := 0; i < 2; i++ {
		resp, err := app.Test(testingutils.MakeJSONRequest(fiber.MethodGet, "/", nil))
		require.NoError(t, err)
		require.Equal(t, fiber.StatusOK, resp.StatusCode)
	}

	resp, err := app.Test(testingutils.MakeJSONRequest(fiber.MethodGet, "/", nil))
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusTooManyRequests, resp.StatusCode)
}

// ============================================================ CORS / request id (API contract)

func TestCORS_PreflightAllowsContractHeaders(t *testing.T) {
	app := fiber.New()
	app.Use(middleware.CORS([]string{"http://localhost:3000"}))
	app.Get("/", ok)

	req := testingutils.MakeJSONRequest(fiber.MethodOptions, "/", nil)
	req.Header.Set(fiber.HeaderOrigin, "http://localhost:3000")
	req.Header.Set(fiber.HeaderAccessControlRequestMethod, fiber.MethodPost)
	req.Header.Set(fiber.HeaderAccessControlRequestHeaders, "authorization,content-type,accept-language,x-tenant-id,idempotency-key")
	resp, err := app.Test(req)
	require.NoError(t, err)

	assert.Equal(t, fiber.StatusNoContent, resp.StatusCode)
	assert.Equal(t, "http://localhost:3000", resp.Header.Get(fiber.HeaderAccessControlAllowOrigin))
	allowed := resp.Header.Get(fiber.HeaderAccessControlAllowHeaders)
	for _, h := range []string{"Authorization", "Content-Type", "Accept-Language", "X-Request-ID", "X-Tenant-ID", "Idempotency-Key"} {
		assert.Contains(t, allowed, h)
	}
	assert.Contains(t, resp.Header.Get(fiber.HeaderAccessControlAllowMethods), "PATCH")
}

func TestErrorHandler_AddsRequestIDWhenMiddlewareDidNotRun(t *testing.T) {
	// Simulates errors Fiber raises before routing (e.g. 413): no request-ID middleware.
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/", func(*fiber.Ctx) error { return fiber.ErrRequestEntityTooLarge })

	req := testingutils.MakeJSONRequest(fiber.MethodGet, "/", nil)
	req.Header.Del(fiber.HeaderXRequestID)
	resp, err := app.Test(req)
	require.NoError(t, err)

	body := testingutils.DecodeResponse(t, resp)
	assert.Equal(t, response.PayloadTooLarge.String(), body.Status)
	assert.Regexp(t, `^REQ-`, body.RequestID)
	assert.Equal(t, body.RequestID, resp.Header.Get(fiber.HeaderXRequestID))

	// An incoming ID is reused so it can be traced across services.
	resp, err = app.Test(testingutils.MakeJSONRequest(fiber.MethodGet, "/", nil, testingutils.WithRequestID("CLIENT-ID")))
	require.NoError(t, err)
	assert.Equal(t, "CLIENT-ID", testingutils.DecodeResponse(t, resp).RequestID)
}

// ============================================================ Localized errors

func TestErrorHandler_LocalizesByAcceptLanguage(t *testing.T) {
	app := testingutils.NewTestApp()
	invalid := apperror.Unauthorized("Incorrect email or password.").WithCode(apperror.CodeInvalidCredentials)
	app.Get("/login", func(*fiber.Ctx) error { return invalid })

	tests := []struct{ acceptLanguage, lang, message string }{
		{"", "en", "Incorrect email or password."},
		{"id-ID,id;q=0.9,en;q=0.8", "id", "Email atau password salah."},
		{"fr-FR", "en", "Incorrect email or password."},
	}
	for _, tt := range tests {
		req := testingutils.MakeJSONRequest(fiber.MethodGet, "/login", nil)
		if tt.acceptLanguage != "" {
			req.Header.Set(fiber.HeaderAcceptLanguage, tt.acceptLanguage)
		}
		resp, err := app.Test(req)
		require.NoError(t, err)

		assert.Equal(t, tt.lang, resp.Header.Get(fiber.HeaderContentLanguage))
		assert.Contains(t, resp.Header.Get(fiber.HeaderVary), "Accept-Language")
		body := testingutils.DecodeResponse(t, resp)
		assert.Equal(t, apperror.CodeInvalidCredentials, body.Code, "code never changes with language")
		assert.Equal(t, tt.message, body.Message, tt.acceptLanguage)
	}
}

func TestUnknownRoute_LocalizedWithCode(t *testing.T) {
	app := testingutils.NewTestApp()
	req := testingutils.MakeJSONRequest(fiber.MethodGet, "/nope", nil)
	req.Header.Set(fiber.HeaderAcceptLanguage, "id")

	resp, err := app.Test(req)
	require.NoError(t, err)

	body := testingutils.DecodeResponse(t, resp)
	assert.Equal(t, "ROUTE_NOT_FOUND", body.Code)
	assert.Equal(t, "Endpoint yang diminta tidak ada.", body.Message)
}
