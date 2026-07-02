package auth

import "time"

// Roles. Single-tenant: a user's role is global.
const (
	RoleAdmin  = "admin"
	RoleMember = "member"
)

// User is an account that can sign in to the dashboard.
//
// Scopes is populated ONLY for bearer-token principals (personal/org API
// tokens); it carries the token's permission scopes so the transport layer can
// enforce them. It is nil for session logins (unrestricted — role governs).
type User struct {
	ID           string
	Email        string
	PasswordHash string
	DisplayName  string
	Role         string
	IsActive     bool
	TOTPSecret   string
	TOTPEnabled  bool
	CreatedAt    time.Time
	Scopes       []string
}

// APIToken is a personal access token. Only its SHA-256 hash is stored; the raw
// value is shown to the user once at creation. Scopes restrict what the token
// may do (empty = unrestricted, i.e. equivalent to the owning user).
type APIToken struct {
	ID         string
	UserID     string
	Name       string
	Scopes     []string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// OrgToken is an organization auth token: org-scoped, not tied to a user, for
// CI/automation. Admin-equivalent when presented as a bearer token. Only its
// hash is stored; the raw value is shown once. CreatedBy is the minting admin
// (nullable so it survives that user's deletion).
type OrgToken struct {
	ID         string
	Name       string
	Scopes     []string
	CreatedBy  string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// Invitation is a pending request for someone to join (single org). It is
// consumed when the invitee accepts and a user is created.
type Invitation struct {
	ID        string
	Email     string
	Role      string
	Token     string
	InvitedBy string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// PasswordResetToken is a short-lived, single-use token that lets a user set a
// new password without being signed in. Only the token's hash is persisted.
type PasswordResetToken struct {
	UserID    string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Session is a server-side login session referenced by an opaque cookie value.
type Session struct {
	ID        string
	UserID    string
	CreatedAt time.Time
	ExpiresAt time.Time
	UserAgent string
	IP        string
}
