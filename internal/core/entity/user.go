package entity

import "time"

// Role is the authorization role of a user.
type Role string

// Roles shared with the frontend (Sandrone src/config/roles.ts). Keep the
// database CHECK constraint (migrations) in sync when adding one.
const (
	RoleAdmin   Role = "admin"
	RoleManager Role = "manager"
	RoleCashier Role = "cashier"
	RoleUser    Role = "user"
)

// Roles lists every valid role.
func Roles() []Role { return []Role{RoleAdmin, RoleManager, RoleCashier, RoleUser} }

func (r Role) String() string { return string(r) }

// IsValid reports whether r is a known role.
func (r Role) IsValid() bool {
	for _, known := range Roles() {
		if r == known {
			return true
		}
	}
	return false
}

// User is the persistent user aggregate.
//
// NOTE: the database schema is owned by the SQL migrations in /migrations.
// The gorm tags below only describe the mapping (and are used by the
// in-memory SQLite test database); keep both in sync.
type User struct {
	BaseEntity
	Username        string     `gorm:"type:varchar(20);not null;uniqueIndex"`
	Email           string     `gorm:"type:varchar(100);not null;uniqueIndex"`
	DisplayName     string     `gorm:"type:varchar(100)"`
	Password        string     `gorm:"type:text;not null"`
	Role            Role       `gorm:"type:varchar(20);not null;default:user"`
	EmailVerifiedAt *time.Time `gorm:""`

	// Brute-force protection: reset on successful login / password reset.
	FailedLoginAttempts int        `gorm:"not null;default:0"`
	LockedUntil         *time.Time `gorm:""`

	// DisabledAt is set while an administrator has disabled the account.
	DisabledAt *time.Time `gorm:""`
}

func (User) TableName() string { return "users" }

// IsEmailVerified reports whether the user confirmed their email address.
func (u *User) IsEmailVerified() bool { return u.EmailVerifiedAt != nil }

// IsDisabled reports whether an administrator disabled the account.
func (u *User) IsDisabled() bool { return u.DisabledAt != nil }

// IsActiveAdmin reports whether the user may currently administer other users.
func (u *User) IsActiveAdmin() bool { return u.Role == RoleAdmin && !u.IsDisabled() }

// IsLocked reports whether login is temporarily blocked at time now.
func (u *User) IsLocked(now time.Time) bool {
	return u.LockedUntil != nil && now.Before(*u.LockedUntil)
}

// DisplayNameOrUsername is the friendliest name to address the user with.
func (u *User) DisplayNameOrUsername() string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.Username
}
