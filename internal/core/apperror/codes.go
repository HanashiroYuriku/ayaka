package apperror

// Error codes sent to clients in the `code` field. They are part of the API
// contract: clients may branch on them, and internal/i18n translates messages
// by code. Never rename one; add a new code instead.
const (
	// Authentication and sessions
	CodeAuthRequired             = "AUTH_REQUIRED"              // 401 no or malformed bearer token
	CodeInvalidToken             = "INVALID_TOKEN"              // 401 invalid access or refresh token
	CodeTokenExpired             = "TOKEN_EXPIRED"              // 401 expired access token
	CodeInvalidCredentials       = "INVALID_CREDENTIALS"        // 401 wrong email or password
	CodeEmailNotVerified         = "EMAIL_NOT_VERIFIED"         // 403 login before verifying the email
	CodeAccountLocked            = "ACCOUNT_LOCKED"             // 429 too many failed logins
	CodeAccountDisabled          = "ACCOUNT_DISABLED"           // 403 login to an account disabled by an administrator
	CodePermissionDenied         = "PERMISSION_DENIED"          // 403 missing role
	CodeCannotModifySelf         = "CANNOT_MODIFY_SELF"         // 403 admin changing their own role or status
	CodeInvalidCurrentPassword   = "INVALID_CURRENT_PASSWORD"   // 422 change password
	CodeSamePassword             = "SAME_PASSWORD"              // 422 change password
	CodeInvalidResetToken        = "INVALID_RESET_TOKEN"        // 400 password reset link
	CodeInvalidVerificationToken = "INVALID_VERIFICATION_TOKEN" // 400 email verification link

	CodeValidationFailed = "VALIDATION_FAILED" // 422 field validation (see `errorField`)

	// Data
	CodeUserNotFound        = "USER_NOT_FOUND"       // 404
	CodeUserAlreadyExists   = "USER_ALREADY_EXISTS"  // 409 duplicate username or email
	CodeAlreadyExists       = "ALREADY_EXISTS"       // 409 `unique` validation rule
	CodeReferenceNotFound   = "REFERENCE_NOT_FOUND"  // 404 `incolumn` validation rule
	CodeConstraintViolation = "CONSTRAINT_VIOLATION" // 409 foreign key violation

	// Requests
	CodeInvalidBody  = "INVALID_BODY"  // 400 malformed JSON body
	CodeInvalidQuery = "INVALID_QUERY" // 400 malformed query string
	CodeRateLimited  = "RATE_LIMITED"  // 429 rate limiter
)
