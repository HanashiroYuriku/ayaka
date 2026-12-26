package i18n

import (
	"be-ayaka/internal/core/apperror"
	"be-ayaka/pkg/locale"
)

// catalog maps locale -> key -> message. Keys are error codes (apperror.Code*),
// error codes with a field suffix (CODE.field), kind keys (KIND_*), HTTP codes
// raised by Fiber, and success message keys (Msg*).
var catalog = map[string]map[string]string{
	locale.English: {
		// success
		MsgRegistered:        "Registration successful. Please check your email to verify your account.",
		MsgLoggedIn:          "Login successful",
		MsgTokenRefreshed:    "Session refreshed",
		MsgLoggedOut:         "Logged out",
		MsgLoggedOutAll:      "Logged out from all devices",
		MsgPasswordChanged:   "Password changed. Please sign in again.",
		MsgEmailSentIfExists: "If the email is registered, we've sent a message to it.",
		MsgPasswordReset:     "Your password has been reset. Please sign in.",
		MsgEmailVerified:     "Email verified",
		MsgProfileRetrieved:  "Profile retrieved",
		MsgUsersRetrieved:    "Users retrieved",
		MsgUserRetrieved:     "User retrieved",
		MsgRoleChanged:       "Role updated",
		MsgUserDisabled:      "Account disabled",
		MsgUserEnabled:       "Account enabled",

		// errors raised by Fiber itself
		"ROUTE_NOT_FOUND":    "The requested endpoint does not exist.",
		"METHOD_NOT_ALLOWED": "This method is not allowed for this endpoint.",
		"REQUEST_TIMEOUT":    "The request took too long.",
		"PAYLOAD_TOO_LARGE":  "The request is too large.",
		"HEADERS_TOO_LARGE":  "The request headers are too large.",
	},

	locale.Indonesian: {
		// success
		MsgRegistered:        "Pendaftaran berhasil. Silakan cek email Anda untuk memverifikasi akun.",
		MsgLoggedIn:          "Berhasil masuk",
		MsgTokenRefreshed:    "Sesi diperbarui",
		MsgLoggedOut:         "Berhasil keluar",
		MsgLoggedOutAll:      "Berhasil keluar dari semua perangkat",
		MsgPasswordChanged:   "Password berhasil diubah. Silakan masuk kembali.",
		MsgEmailSentIfExists: "Jika email terdaftar, kami telah mengirimkan pesan ke email tersebut.",
		MsgPasswordReset:     "Password Anda telah direset. Silakan masuk.",
		MsgEmailVerified:     "Email berhasil diverifikasi",
		MsgProfileRetrieved:  "Profil berhasil diambil",
		MsgUsersRetrieved:    "Daftar pengguna berhasil diambil",
		MsgUserRetrieved:     "Data pengguna berhasil diambil",
		MsgRoleChanged:       "Role berhasil diubah",
		MsgUserDisabled:      "Akun berhasil dinonaktifkan",
		MsgUserEnabled:       "Akun berhasil diaktifkan",

		// errors raised by Fiber itself
		"ROUTE_NOT_FOUND":    "Endpoint yang diminta tidak ada.",
		"METHOD_NOT_ALLOWED": "Metode ini tidak diizinkan untuk endpoint ini.",
		"REQUEST_TIMEOUT":    "Permintaan memakan waktu terlalu lama.",
		"PAYLOAD_TOO_LARGE":  "Permintaan terlalu besar.",
		"HEADERS_TOO_LARGE":  "Header permintaan terlalu besar.",

		// default message per error kind
		"KIND_INTERNAL":          "Terjadi kesalahan. Silakan coba lagi nanti.",
		"KIND_BAD_REQUEST":       "Permintaan tidak valid.",
		"KIND_VALIDATION":        "Validasi gagal",
		"KIND_UNAUTHORIZED":      "Silakan masuk untuk melanjutkan.",
		"KIND_FORBIDDEN":         "Anda tidak memiliki izin untuk melakukan ini.",
		"KIND_NOT_FOUND":         "Data yang diminta tidak ditemukan.",
		"KIND_CONFLICT":          "Data ini bertentangan dengan data yang sudah ada.",
		"KIND_TOO_MANY_REQUESTS": "Terlalu banyak permintaan. Silakan coba lagi nanti.",

		// error codes
		apperror.CodeAuthRequired:             "Silakan masuk untuk melanjutkan.",
		apperror.CodeInvalidToken:             "Sesi Anda tidak valid atau telah berakhir. Silakan masuk kembali.",
		apperror.CodeTokenExpired:             "Sesi Anda telah berakhir. Silakan masuk kembali.",
		apperror.CodeInvalidCredentials:       "Email atau password salah.",
		apperror.CodeEmailNotVerified:         "Silakan verifikasi alamat email Anda sebelum masuk.",
		apperror.CodeAccountLocked:            "Terlalu banyak percobaan masuk yang gagal. Silakan coba lagi nanti.",
		apperror.CodePermissionDenied:         "Anda tidak memiliki izin untuk melakukan ini.",
		apperror.CodeAccountDisabled:          "Akun Anda telah dinonaktifkan. Silakan hubungi administrator.",
		apperror.CodeCannotModifySelf:         "Anda tidak dapat mengubah role atau status akun Anda sendiri.",
		apperror.CodeInvalidCurrentPassword:   "Password saat ini salah.",
		apperror.CodeSamePassword:             "Password baru harus berbeda dari password saat ini.",
		apperror.CodeInvalidResetToken:        "Tautan reset password tidak valid atau sudah kedaluwarsa. Silakan minta tautan baru.",
		apperror.CodeInvalidVerificationToken: "Tautan verifikasi tidak valid atau sudah kedaluwarsa. Silakan minta tautan baru.",
		apperror.CodeValidationFailed:         "Validasi gagal",
		apperror.CodeUserNotFound:             "Pengguna tidak ditemukan.",
		apperror.CodeUserAlreadyExists:        "Pengguna dengan username atau email ini sudah ada.",
		apperror.CodeAlreadyExists:            "Beberapa data sudah digunakan.",
		apperror.CodeReferenceNotFound:        "Beberapa data yang dirujuk tidak ditemukan.",
		apperror.CodeConstraintViolation:      "Data ini masih digunakan atau merujuk ke data yang tidak ada.",
		apperror.CodeInvalidBody:              "Isi permintaan bukan JSON yang valid.",
		apperror.CodeInvalidQuery:             "Parameter query tidak valid.",
		apperror.CodeRateLimited:              "Terlalu banyak permintaan. Silakan coba lagi nanti.",

		// field messages set by the core, keyed CODE.field
		apperror.CodeInvalidCurrentPassword + ".currentPassword": "Password saat ini salah.",
		apperror.CodeSamePassword + ".newPassword":               "Password baru harus berbeda dari password saat ini.",
	},
}
