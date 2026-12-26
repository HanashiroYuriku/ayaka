package middleware

import (
	"errors"
	"log/slog"

	"be-ayaka/internal/core/apperror"
	"be-ayaka/internal/i18n"
	"be-ayaka/pkg/generateid"
	"be-ayaka/pkg/locale"
	"be-ayaka/pkg/logger"
	"be-ayaka/pkg/response"

	"github.com/gofiber/fiber/v2"
)

// kindToHTTP is the single place where application errors are mapped to HTTP.
var kindToHTTP = map[apperror.Kind]int{
	apperror.KindInternal:        fiber.StatusInternalServerError,
	apperror.KindBadRequest:      fiber.StatusBadRequest,
	apperror.KindValidation:      fiber.StatusUnprocessableEntity,
	apperror.KindUnauthorized:    fiber.StatusUnauthorized,
	apperror.KindForbidden:       fiber.StatusForbidden,
	apperror.KindNotFound:        fiber.StatusNotFound,
	apperror.KindConflict:        fiber.StatusConflict,
	apperror.KindTooManyRequests: fiber.StatusTooManyRequests,
}

// ErrorHandler is the Fiber ErrorHandler. Handlers simply `return err`.
func ErrorHandler(c *fiber.Ctx, err error) error {
	var (
		status  int
		code    string
		message string
		fields  map[string]string
		loc     = locale.FromContext(c.UserContext())
	)

	var fe *fiber.Error
	if errors.As(err, &fe) {
		// Errors raised by Fiber itself: 404 route, 405, 413 body too large, ...
		status, message = fe.Code, fe.Message
		if httpCode, m, ok := i18n.HTTPStatus(loc, status); ok {
			code, message = httpCode, m
		}
	} else {
		ae := apperror.As(err)
		status = kindToHTTP[ae.Kind]
		if status == 0 {
			status = fiber.StatusInternalServerError
		}
		code = ae.Code
		message, fields = i18n.Error(loc, ae)
	}

	log := logger.FromContext(c.UserContext())
	if status >= fiber.StatusInternalServerError {
		// The cause is logged but never returned to the client.
		log.Error("request failed", slog.Any("error", err))
	} else {
		log.Debug("request rejected", slog.Int("status", status), slog.String("code", code), slog.Any("error", err))
	}

	return c.Status(status).JSON(response.Error(response.StatusFromHTTP(status), code, message, fields, ensureRequestID(c)))
}

// ensureRequestID returns the request ID, assigning one when the request-ID
// middleware never ran: Fiber rejects some requests (e.g. 413 body too large)
// before routing, and those responses must carry a requestId too.
func ensureRequestID(c *fiber.Ctx) string {
	if id := RequestID(c); id != "" {
		return id
	}
	id := c.Get(fiber.HeaderXRequestID)
	if id == "" {
		id = generateid.New("REQ")
	}
	c.Locals(localsRequestID, id)
	c.Set(fiber.HeaderXRequestID, id)
	return id
}
