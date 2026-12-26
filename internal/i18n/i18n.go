// Package i18n holds the translations of user-facing API messages.
//
// Error messages are written in English where the error is defined (apperror
// sentinels); this catalog only adds other languages, keyed by the error Code.
// Success messages are looked up by key in every language, English included.
//
// To add a language: add it to pkg/locale, add a map below, and add validator
// translations in pkg/validator.
package i18n

import (
	"be-ayaka/internal/core/apperror"
	"be-ayaka/pkg/locale"
)

// Success message keys used by handlers.
const (
	MsgRegistered        = "REGISTERED"
	MsgLoggedIn          = "LOGGED_IN"
	MsgTokenRefreshed    = "TOKEN_REFRESHED"
	MsgLoggedOut         = "LOGGED_OUT"
	MsgLoggedOutAll      = "LOGGED_OUT_ALL"
	MsgPasswordChanged   = "PASSWORD_CHANGED"
	MsgEmailSentIfExists = "EMAIL_SENT_IF_EXISTS"
	MsgPasswordReset     = "PASSWORD_RESET"
	MsgEmailVerified     = "EMAIL_VERIFIED"
	MsgProfileRetrieved  = "PROFILE_RETRIEVED"
	MsgUsersRetrieved    = "USERS_RETRIEVED"
	MsgUserRetrieved     = "USER_RETRIEVED"
	MsgRoleChanged       = "ROLE_CHANGED"
	MsgUserDisabled      = "USER_DISABLED"
	MsgUserEnabled       = "USER_ENABLED"
)

// kindKeys key the default message of each error Kind.
var kindKeys = map[apperror.Kind]string{
	apperror.KindInternal:        "KIND_INTERNAL",
	apperror.KindBadRequest:      "KIND_BAD_REQUEST",
	apperror.KindValidation:      "KIND_VALIDATION",
	apperror.KindUnauthorized:    "KIND_UNAUTHORIZED",
	apperror.KindForbidden:       "KIND_FORBIDDEN",
	apperror.KindNotFound:        "KIND_NOT_FOUND",
	apperror.KindConflict:        "KIND_CONFLICT",
	apperror.KindTooManyRequests: "KIND_TOO_MANY_REQUESTS",
}

// Lookup returns the translation of key in loc.
func Lookup(loc, key string) (string, bool) {
	msg, ok := catalog[loc][key]
	return msg, ok
}

// Message returns the success message key in loc, falling back to English.
func Message(loc, key string) string {
	if msg, ok := Lookup(loc, key); ok {
		return msg
	}
	if msg, ok := Lookup(locale.English, key); ok {
		return msg
	}
	return key
}

// Error returns the user-facing message and field messages of err in loc.
// Untranslated parts keep their English text.
func Error(loc string, err *apperror.Error) (string, map[string]string) {
	message := err.PublicMessage()
	switch {
	case err.Code != "":
		if msg, ok := Lookup(loc, err.Code); ok {
			message = msg
		}
	case err.Message == "":
		if msg, ok := Lookup(loc, kindKeys[err.Kind]); ok {
			message = msg
		}
	}

	if len(err.Fields) == 0 || err.Code == "" {
		return message, err.Fields
	}
	// Field messages set by the core (not the validator) are keyed CODE.field.
	fields := make(map[string]string, len(err.Fields))
	for field, msg := range err.Fields {
		if translated, ok := Lookup(loc, err.Code+"."+field); ok {
			msg = translated
		}
		fields[field] = msg
	}
	return message, fields
}

// HTTPStatus returns the code and message for errors Fiber raises itself
// (unknown route, wrong method, body too large...). ok is false for statuses
// without a dedicated message.
func HTTPStatus(loc string, status int) (code, message string, ok bool) {
	code, ok = httpCodes[status]
	if !ok {
		return "", "", false
	}
	return code, Message(loc, code), true
}

var httpCodes = map[int]string{
	404: "ROUTE_NOT_FOUND",
	405: "METHOD_NOT_ALLOWED",
	408: "REQUEST_TIMEOUT",
	413: "PAYLOAD_TOO_LARGE",
	431: "HEADERS_TOO_LARGE",
}
