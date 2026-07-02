package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"go-bug-tracker/internal/ids"
)

// Domain errors.
var (
	ErrAlreadyInitialized = errors.New("already initialized")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUserInactive       = errors.New("user is inactive")
	ErrWeakPassword       = errors.New("password must be at least 8 characters")
	ErrInvalidEmail       = errors.New("invalid email address")
	ErrEmailTaken         = errors.New("that email address is already in use")
	ErrInvitationNotFound = errors.New("invitation not found or already used")
	ErrInvitationExpired  = errors.New("invitation has expired")
	ErrInvalidRole        = errors.New("role must be admin or member")
	ErrLastAdmin          = errors.New("cannot remove or demote the last active admin")
	ErrSelfTarget         = errors.New("you cannot perform this action on your own account")
	ErrTOTPRequired       = errors.New("two-factor code required")
	ErrInvalidTOTP        = errors.New("invalid two-factor code")
	ErrTOTPNotPending     = errors.New("no pending two-factor enrollment")
	ErrResetTokenInvalid  = errors.New("reset link is invalid or has expired")
)

// TOTPIssuer labels the account in authenticator apps.
const TOTPIssuer = "Go Bug Tracker"

// DefaultSessionTTL is how long a login session lasts.
const DefaultSessionTTL = 30 * 24 * time.Hour

// InvitationTTL is how long an invite link stays valid.
const InvitationTTL = 7 * 24 * time.Hour

// PasswordResetTTL is how long a password-reset link stays valid.
const PasswordResetTTL = 1 * time.Hour

// Service implements authentication: setup, login/logout, and session validation.
type Service struct {
	repo       Repository
	sessionTTL time.Duration
	now        func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, sessionTTL: DefaultSessionTTL, now: time.Now}
}

// NeedsSetup reports whether the install has no users yet (first-run).
func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	n, err := s.repo.CountUsers(ctx)
	return n == 0, err
}

// Setup creates the first admin. It fails with ErrAlreadyInitialized if any user
// already exists.
func (s *Service) Setup(ctx context.Context, email, password, displayName string) (*User, error) {
	needs, err := s.NeedsSetup(ctx)
	if err != nil {
		return nil, err
	}
	if !needs {
		return nil, ErrAlreadyInitialized
	}
	return s.createUser(ctx, email, password, displayName, RoleAdmin)
}

// Bootstrap optionally creates the first admin from env-provided credentials.
// No-op when credentials are empty or the install is already initialized.
func (s *Service) Bootstrap(ctx context.Context, email, password string) error {
	if email == "" || password == "" {
		return nil
	}
	needs, err := s.NeedsSetup(ctx)
	if err != nil || !needs {
		return err
	}
	_, err = s.createUser(ctx, email, password, "Admin", RoleAdmin)
	return err
}

func (s *Service) createUser(ctx context.Context, email, password, displayName, role string) (*User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if !strings.Contains(email, "@") {
		return nil, ErrInvalidEmail
	}
	if len(password) < 8 {
		return nil, ErrWeakPassword
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	if displayName == "" {
		displayName = email
	}
	u := User{
		ID:           ids.New(),
		Email:        email,
		PasswordHash: hash,
		DisplayName:  displayName,
		Role:         role,
		IsActive:     true,
		CreatedAt:    s.now(),
	}
	if err := s.repo.CreateUser(ctx, u); err != nil {
		return nil, err
	}
	return &u, nil
}

// ListUsers returns all active accounts (for assignee pickers and notifications).
func (s *Service) ListUsers(ctx context.Context) ([]User, error) {
	return s.repo.ListUsers(ctx)
}

// GetUser returns one account by id, or ErrUserNotFound.
func (s *Service) GetUser(ctx context.Context, id string) (*User, error) {
	return s.repo.GetUserByID(ctx, id)
}

// SetLocale changes only the user's preferred email language.
func (s *Service) SetLocale(ctx context.Context, id, locale string) (*User, error) {
	if err := s.repo.SetLocale(ctx, id, NormalizeLocale(locale)); err != nil {
		return nil, err
	}
	return s.repo.GetUserByID(ctx, id)
}

// UpdateProfile changes a user's display name, email and preferred email language.
func (s *Service) UpdateProfile(ctx context.Context, id, displayName, email, locale string) (*User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if !strings.Contains(email, "@") {
		return nil, ErrInvalidEmail
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		displayName = email
	}
	locale = NormalizeLocale(locale)
	if err := s.repo.UpdateProfile(ctx, id, displayName, email, locale); err != nil {
		if isUniqueViolation(err) {
			return nil, ErrEmailTaken
		}
		return nil, err
	}
	return s.repo.GetUserByID(ctx, id)
}

// ChangePassword verifies the current password before setting a new one.
func (s *Service) ChangePassword(ctx context.Context, id, current, next string) error {
	u, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return err
	}
	if err := VerifyPassword(current, u.PasswordHash); err != nil {
		return ErrInvalidCredentials
	}
	if len(next) < 8 {
		return ErrWeakPassword
	}
	hash, err := HashPassword(next)
	if err != nil {
		return err
	}
	return s.repo.UpdatePassword(ctx, id, hash)
}

// RequestPasswordReset issues a single-use reset token for the account with the
// given email. To avoid account enumeration it never reveals whether the email
// exists: an unknown or inactive account yields ("", nil, nil) and the caller
// still responds success. When a token is returned, the caller emails the link.
func (s *Service) RequestPasswordReset(ctx context.Context, email string) (string, *User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	u, err := s.repo.GetUserByEmail(ctx, email)
	if errors.Is(err, ErrUserNotFound) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	if !u.IsActive {
		return "", nil, nil
	}
	// Only one live token per user: supersede any previous request.
	if err := s.repo.DeletePasswordResetTokensForUser(ctx, u.ID); err != nil {
		return "", nil, err
	}
	token := newToken()
	now := s.now()
	if err := s.repo.CreatePasswordResetToken(ctx, hashToken(token), u.ID, now, now.Add(PasswordResetTTL)); err != nil {
		return "", nil, err
	}
	return token, u, nil
}

// CheckResetToken reports whether a reset token exists and has not expired,
// without consuming it (for the reset page to validate the link on load).
func (s *Service) CheckResetToken(ctx context.Context, token string) error {
	_, err := s.resolveResetToken(ctx, token)
	return err
}

// ResetPassword consumes a valid reset token, sets the new password, deletes any
// remaining reset tokens for the user, and invalidates all of the user's
// sessions (so a leaked/old session can't survive a reset). Returns the user.
func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) (*User, error) {
	userID, err := s.resolveResetToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if len(newPassword) < 8 {
		return nil, ErrWeakPassword
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdatePassword(ctx, userID, hash); err != nil {
		return nil, err
	}
	_ = s.repo.DeletePasswordResetTokensForUser(ctx, userID)
	_ = s.repo.DeleteUserSessions(ctx, userID)
	return s.repo.GetUserByID(ctx, userID)
}

// resolveResetToken returns the user id for a valid, unexpired token, mapping
// missing/expired tokens to a single ErrResetTokenInvalid (no enumeration).
func (s *Service) resolveResetToken(ctx context.Context, token string) (string, error) {
	if strings.TrimSpace(token) == "" {
		return "", ErrResetTokenInvalid
	}
	h := hashToken(token)
	rt, err := s.repo.GetPasswordResetToken(ctx, h)
	if errors.Is(err, ErrResetTokenNotFound) {
		return "", ErrResetTokenInvalid
	}
	if err != nil {
		return "", err
	}
	if s.now().After(rt.ExpiresAt) {
		_ = s.repo.DeletePasswordResetToken(ctx, h)
		return "", ErrResetTokenInvalid
	}
	return rt.UserID, nil
}

// ListSessions returns a user's active sessions, newest first.
func (s *Service) ListSessions(ctx context.Context, userID string) ([]Session, error) {
	return s.repo.ListSessions(ctx, userID)
}

// RevokeSession deletes one of the user's own sessions (ownership enforced).
func (s *Service) RevokeSession(ctx context.Context, userID, sessionID string) error {
	sess, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if sess.UserID != userID {
		return ErrSessionNotFound
	}
	return s.repo.DeleteSession(ctx, sessionID)
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "unique")
}

func validRole(role string) bool { return role == RoleAdmin || role == RoleMember }

// Invite creates a pending invitation for an email + role. Re-inviting an email
// replaces any prior pending invite. Fails if an account already uses the email.
func (s *Service) Invite(ctx context.Context, email, role, invitedBy string) (*Invitation, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if !strings.Contains(email, "@") {
		return nil, ErrInvalidEmail
	}
	if role == "" {
		role = RoleMember
	}
	if !validRole(role) {
		return nil, ErrInvalidRole
	}
	if _, err := s.repo.GetUserByEmail(ctx, email); err == nil {
		return nil, ErrEmailTaken
	} else if !errors.Is(err, ErrUserNotFound) {
		return nil, err
	}
	if err := s.repo.DeletePendingInvitationsForEmail(ctx, email); err != nil {
		return nil, err
	}
	now := s.now()
	inv := Invitation{
		ID:        ids.New(),
		Email:     email,
		Role:      role,
		Token:     newToken(),
		InvitedBy: invitedBy,
		CreatedAt: now,
		ExpiresAt: now.Add(InvitationTTL),
	}
	if err := s.repo.CreateInvitation(ctx, inv); err != nil {
		return nil, err
	}
	return &inv, nil
}

// ListInvitations returns pending invitations.
func (s *Service) ListInvitations(ctx context.Context) ([]Invitation, error) {
	return s.repo.ListPendingInvitations(ctx)
}

// RevokeInvitation deletes a pending invitation.
func (s *Service) RevokeInvitation(ctx context.Context, id string) error {
	return s.repo.DeleteInvitation(ctx, id)
}

// GetInvitation validates an invite token (exists + not expired) for the accept page.
func (s *Service) GetInvitation(ctx context.Context, token string) (*Invitation, error) {
	inv, err := s.repo.GetInvitationByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if s.now().After(inv.ExpiresAt) {
		return nil, ErrInvitationExpired
	}
	return inv, nil
}

// AcceptInvitation consumes an invite: it creates the user (active, with the
// invited role), marks the invite accepted, and starts a session so the invitee
// is signed in.
func (s *Service) AcceptInvitation(ctx context.Context, token, displayName, password, userAgent, ip string) (*Session, *User, error) {
	inv, err := s.GetInvitation(ctx, token)
	if err != nil {
		return nil, nil, err
	}
	u, err := s.createUser(ctx, inv.Email, password, displayName, inv.Role)
	if err != nil {
		return nil, nil, err
	}
	_ = s.repo.MarkInvitationAccepted(ctx, inv.ID, s.now())
	sess, err := s.startSession(ctx, u, userAgent, ip)
	if err != nil {
		return nil, nil, err
	}
	return sess, u, nil
}

// ListMembers returns all accounts (active + inactive) for the admin member list.
func (s *Service) ListMembers(ctx context.Context) ([]User, error) {
	return s.repo.ListUsers(ctx)
}

// SetRole changes a user's global role, guarding against demoting the last admin.
func (s *Service) SetRole(ctx context.Context, actorID, id, role string) error {
	if !validRole(role) {
		return ErrInvalidRole
	}
	u, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return err
	}
	if u.Role == RoleAdmin && role != RoleAdmin {
		if err := s.guardLastAdmin(ctx); err != nil {
			return err
		}
	}
	return s.repo.UpdateRole(ctx, id, role)
}

// SetActive activates/deactivates a user. Cannot deactivate yourself or the last admin.
func (s *Service) SetActive(ctx context.Context, actorID, id string, active bool) error {
	if !active && id == actorID {
		return ErrSelfTarget
	}
	u, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return err
	}
	if !active && u.Role == RoleAdmin {
		if err := s.guardLastAdmin(ctx); err != nil {
			return err
		}
	}
	return s.repo.SetActive(ctx, id, active)
}

// RemoveMember deletes a user. Cannot remove yourself or the last active admin.
func (s *Service) RemoveMember(ctx context.Context, actorID, id string) error {
	if id == actorID {
		return ErrSelfTarget
	}
	u, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return err
	}
	if u.Role == RoleAdmin && u.IsActive {
		if err := s.guardLastAdmin(ctx); err != nil {
			return err
		}
	}
	return s.repo.DeleteUser(ctx, id)
}

// BeginTOTP starts 2FA enrollment: it generates and stores a secret (not yet
// enabled) and returns the secret + otpauth URL for a QR code.
func (s *Service) BeginTOTP(ctx context.Context, userID string) (secret, otpauthURL string, err error) {
	u, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return "", "", err
	}
	secret, err = newTOTPSecret()
	if err != nil {
		return "", "", err
	}
	if err := s.repo.SetTOTP(ctx, userID, secret, false); err != nil {
		return "", "", err
	}
	return secret, totpURL(TOTPIssuer, u.Email, secret), nil
}

// EnableTOTP confirms enrollment: it validates a code against the pending secret,
// marks 2FA enabled, and issues a fresh set of one-time recovery codes (returned
// in plaintext exactly once).
func (s *Service) EnableTOTP(ctx context.Context, userID, code string) ([]string, error) {
	u, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.TOTPSecret == "" {
		return nil, ErrTOTPNotPending
	}
	if !validateTOTP(u.TOTPSecret, code, s.now()) {
		return nil, ErrInvalidTOTP
	}
	if err := s.repo.SetTOTP(ctx, userID, u.TOTPSecret, true); err != nil {
		return nil, err
	}
	return s.issueRecoveryCodes(ctx, userID)
}

// RegenerateRecoveryCodes replaces a user's recovery codes (2FA must be on).
func (s *Service) RegenerateRecoveryCodes(ctx context.Context, userID string) ([]string, error) {
	u, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !u.TOTPEnabled {
		return nil, ErrTOTPNotPending
	}
	return s.issueRecoveryCodes(ctx, userID)
}

// RecoveryCodesRemaining reports how many unused backup codes a user has.
func (s *Service) RecoveryCodesRemaining(ctx context.Context, userID string) (int, error) {
	return s.repo.CountRecoveryCodes(ctx, userID)
}

func (s *Service) issueRecoveryCodes(ctx context.Context, userID string) ([]string, error) {
	codes, err := newRecoveryCodes()
	if err != nil {
		return nil, err
	}
	hashes := make([]string, len(codes))
	for i, c := range codes {
		hashes[i] = hashToken(normalizeRecoveryCode(c))
	}
	if err := s.repo.ReplaceRecoveryCodes(ctx, userID, hashes); err != nil {
		return nil, err
	}
	return codes, nil
}

// DisableTOTP turns 2FA off after validating a current code, and clears recovery codes.
func (s *Service) DisableTOTP(ctx context.Context, userID, code string) error {
	u, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if !u.TOTPEnabled {
		return nil
	}
	if !validateTOTP(u.TOTPSecret, code, s.now()) {
		return ErrInvalidTOTP
	}
	if err := s.repo.SetTOTP(ctx, userID, "", false); err != nil {
		return err
	}
	return s.repo.DeleteRecoveryCodes(ctx, userID)
}

// CreateAPIToken mints a personal access token, returning the raw value (shown
// once). scopes restrict the token (empty = unrestricted / equivalent to the
// owning user); unrecognized scopes are dropped.
func (s *Service) CreateAPIToken(ctx context.Context, userID, name string, scopes []string) (string, *APIToken, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "token"
	}
	raw := "gbt_" + newAlphanumToken()
	t := APIToken{ID: ids.New(), UserID: userID, Name: name, Scopes: SanitizeScopes(scopes), CreatedAt: s.now()}
	if err := s.repo.CreateToken(ctx, t, hashToken(raw)); err != nil {
		return "", nil, err
	}
	return raw, &t, nil
}

// ListAPITokens returns a user's tokens (no secrets).
func (s *Service) ListAPITokens(ctx context.Context, userID string) ([]APIToken, error) {
	return s.repo.ListTokens(ctx, userID)
}

// RevokeAPIToken deletes one of the user's tokens.
func (s *Service) RevokeAPIToken(ctx context.Context, userID, id string) error {
	return s.repo.DeleteToken(ctx, id, userID)
}

// OrgTokenActorPrefix marks the synthetic principal an org token authenticates
// as: its User.ID is this prefix + the org-token id (so audit rows are traceable
// to the token, and it never collides with a real user id).
const OrgTokenActorPrefix = "orgtok:"

// CreateOrgToken mints an organization token, returning the raw value (shown
// once). scopes restrict the token (empty = unrestricted / admin-equivalent);
// unrecognized scopes are dropped.
func (s *Service) CreateOrgToken(ctx context.Context, name, createdBy string, scopes []string) (string, *OrgToken, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "token"
	}
	// An org token minting another token isn't a real user — don't store a
	// dangling created_by.
	if strings.HasPrefix(createdBy, OrgTokenActorPrefix) {
		createdBy = ""
	}
	raw := "gbto_" + newAlphanumToken()
	t := OrgToken{ID: ids.New(), Name: name, Scopes: SanitizeScopes(scopes), CreatedBy: createdBy, CreatedAt: s.now()}
	if err := s.repo.CreateOrgToken(ctx, t, hashToken(raw)); err != nil {
		return "", nil, err
	}
	return raw, &t, nil
}

// ListOrgTokens returns all org tokens (no secrets).
func (s *Service) ListOrgTokens(ctx context.Context) ([]OrgToken, error) {
	return s.repo.ListOrgTokens(ctx)
}

// RevokeOrgToken deletes an org token.
func (s *Service) RevokeOrgToken(ctx context.Context, id string) error {
	return s.repo.DeleteOrgToken(ctx, id)
}

// AuthenticateToken resolves a raw bearer token to a principal. It first tries a
// personal access token (→ its active user), then an organization token (→ a
// synthetic admin principal). A valid personal token for an inactive user is
// rejected rather than falling through.
func (s *Service) AuthenticateToken(ctx context.Context, raw string) (*User, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrTokenNotFound
	}
	hash := hashToken(raw)
	u, err := s.repo.UserByTokenHash(ctx, hash)
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, ErrTokenNotFound) {
		return nil, err
	}
	t, err := s.repo.OrgTokenByHash(ctx, hash)
	if err != nil {
		return nil, err
	}
	return &User{
		ID:          OrgTokenActorPrefix + t.ID,
		Email:       "org-token:" + t.Name,
		DisplayName: t.Name,
		Role:        RoleAdmin,
		IsActive:    true,
		Scopes:      t.Scopes,
	}, nil
}

// guardLastAdmin returns ErrLastAdmin when only one active admin remains.
func (s *Service) guardLastAdmin(ctx context.Context) error {
	n, err := s.repo.CountActiveAdmins(ctx)
	if err != nil {
		return err
	}
	if n <= 1 {
		return ErrLastAdmin
	}
	return nil
}

// Login verifies credentials and starts a session. It returns ErrInvalidCredentials
// for both unknown emails and bad passwords (no account enumeration). When the
// account has 2FA enabled, a valid totpCode is required: an empty code yields
// ErrTOTPRequired (so the client can prompt) and a wrong code ErrInvalidTOTP.
func (s *Service) Login(ctx context.Context, email, password, totpCode, userAgent, ip string) (*Session, *User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	u, err := s.repo.GetUserByEmail(ctx, email)
	if errors.Is(err, ErrUserNotFound) {
		return nil, nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, nil, err
	}
	if err := VerifyPassword(password, u.PasswordHash); err != nil {
		return nil, nil, ErrInvalidCredentials
	}
	if !u.IsActive {
		return nil, nil, ErrUserInactive
	}
	if u.TOTPEnabled {
		if strings.TrimSpace(totpCode) == "" {
			return nil, nil, ErrTOTPRequired
		}
		// Accept either a live TOTP code or a one-time recovery code.
		if !validateTOTP(u.TOTPSecret, totpCode, s.now()) {
			used, err := s.repo.ConsumeRecoveryCode(ctx, u.ID, hashToken(normalizeRecoveryCode(totpCode)))
			if err != nil {
				return nil, nil, err
			}
			if !used {
				return nil, nil, ErrInvalidTOTP
			}
		}
	}
	sess, err := s.startSession(ctx, u, userAgent, ip)
	if err != nil {
		return nil, nil, err
	}
	return sess, u, nil
}

func (s *Service) startSession(ctx context.Context, u *User, userAgent, ip string) (*Session, error) {
	now := s.now()
	sess := Session{
		ID:        newToken(),
		UserID:    u.ID,
		CreatedAt: now,
		ExpiresAt: now.Add(s.sessionTTL),
		UserAgent: userAgent,
		IP:        ip,
	}
	if err := s.repo.CreateSession(ctx, sess); err != nil {
		return nil, err
	}
	return &sess, nil
}

// Logout deletes the session.
func (s *Service) Logout(ctx context.Context, sessionID string) error {
	return s.repo.DeleteSession(ctx, sessionID)
}

// Authenticate resolves a session id to its user, rejecting expired sessions and
// inactive users.
func (s *Service) Authenticate(ctx context.Context, sessionID string) (*User, error) {
	sess, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if s.now().After(sess.ExpiresAt) {
		_ = s.repo.DeleteSession(ctx, sessionID)
		return nil, ErrSessionNotFound
	}
	u, err := s.repo.GetUserByID(ctx, sess.UserID)
	if err != nil {
		return nil, err
	}
	if !u.IsActive {
		return nil, ErrUserInactive
	}
	return u, nil
}

// SessionTTL exposes the configured session lifetime (for cookie max-age).
func (s *Service) SessionTTL() time.Duration { return s.sessionTTL }
