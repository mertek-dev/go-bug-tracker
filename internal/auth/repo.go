package auth

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var (
	// ErrUserNotFound is returned when no user matches the lookup.
	ErrUserNotFound = errors.New("user not found")
	// ErrSessionNotFound is returned when a session is missing or expired.
	ErrSessionNotFound = errors.New("session not found")
	// ErrTokenNotFound is returned when no API token matches.
	ErrTokenNotFound = errors.New("token not found")
	// ErrResetTokenNotFound is returned when no password-reset token matches.
	ErrResetTokenNotFound = errors.New("password reset token not found")
)

// Repository persists users and sessions.
type Repository interface {
	CountUsers(ctx context.Context) (int, error)
	ListUsers(ctx context.Context) ([]User, error)
	CreateUser(ctx context.Context, u User) error
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	GetUserByID(ctx context.Context, id string) (*User, error)

	UpdateProfile(ctx context.Context, id, displayName, email, locale string) error
	SetLocale(ctx context.Context, id, locale string) error
	UpdatePassword(ctx context.Context, id, passwordHash string) error
	SetTOTP(ctx context.Context, id, secret string, enabled bool) error
	ReplaceRecoveryCodes(ctx context.Context, userID string, hashes []string) error
	ConsumeRecoveryCode(ctx context.Context, userID, hash string) (bool, error)
	CountRecoveryCodes(ctx context.Context, userID string) (int, error)
	DeleteRecoveryCodes(ctx context.Context, userID string) error
	UpdateRole(ctx context.Context, id, role string) error
	SetActive(ctx context.Context, id string, active bool) error
	DeleteUser(ctx context.Context, id string) error
	CountActiveAdmins(ctx context.Context) (int, error)

	CreateInvitation(ctx context.Context, inv Invitation) error
	GetInvitationByToken(ctx context.Context, token string) (*Invitation, error)
	ListPendingInvitations(ctx context.Context) ([]Invitation, error)
	DeleteInvitation(ctx context.Context, id string) error
	DeletePendingInvitationsForEmail(ctx context.Context, email string) error
	MarkInvitationAccepted(ctx context.Context, id string, at time.Time) error

	CreateToken(ctx context.Context, t APIToken, hash string) error
	ListTokens(ctx context.Context, userID string) ([]APIToken, error)
	DeleteToken(ctx context.Context, id, userID string) error
	UserByTokenHash(ctx context.Context, hash string) (*User, error)

	CreateOrgToken(ctx context.Context, t OrgToken, hash string) error
	ListOrgTokens(ctx context.Context) ([]OrgToken, error)
	DeleteOrgToken(ctx context.Context, id string) error
	OrgTokenByHash(ctx context.Context, hash string) (*OrgToken, error)

	CreatePasswordResetToken(ctx context.Context, tokenHash, userID string, createdAt, expiresAt time.Time) error
	GetPasswordResetToken(ctx context.Context, tokenHash string) (*PasswordResetToken, error)
	DeletePasswordResetToken(ctx context.Context, tokenHash string) error
	DeletePasswordResetTokensForUser(ctx context.Context, userID string) error

	CreateSession(ctx context.Context, s Session) error
	GetSession(ctx context.Context, id string) (*Session, error)
	ListSessions(ctx context.Context, userID string) ([]Session, error)
	DeleteSession(ctx context.Context, id string) error
	DeleteUserSessions(ctx context.Context, userID string) error
	DeleteExpiredSessions(ctx context.Context, now time.Time) error
}

type repo struct{ db *sql.DB }

// NewRepository returns a SQLite-backed auth repository.
func NewRepository(db *sql.DB) Repository { return &repo{db: db} }

func (r *repo) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (r *repo) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, email, password_hash, display_name, role, is_active, COALESCE(totp_secret, ''), totp_enabled, created_at, COALESCE(locale, 'en')
		 FROM users WHERE is_active = 1 ORDER BY display_name, email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		var active, totpEnabled int
		var createdMS int64
		if err := rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &u.Role, &active, &u.TOTPSecret, &totpEnabled, &createdMS, &u.Locale); err != nil {
			return nil, err
		}
		u.IsActive = active != 0
		u.TOTPEnabled = totpEnabled != 0
		u.CreatedAt = time.UnixMilli(createdMS)
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *repo) CreateUser(ctx context.Context, u User) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO users (id, email, password_hash, display_name, role, is_active, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.Email, u.PasswordHash, u.DisplayName, u.Role, boolToInt(u.IsActive), u.CreatedAt.UnixMilli())
	return err
}

func (r *repo) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	return r.scanUser(r.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash, display_name, role, is_active, COALESCE(totp_secret, ''), totp_enabled, created_at, COALESCE(locale, 'en')
		 FROM users WHERE email = ?`, email))
}

func (r *repo) GetUserByID(ctx context.Context, id string) (*User, error) {
	return r.scanUser(r.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash, display_name, role, is_active, COALESCE(totp_secret, ''), totp_enabled, created_at, COALESCE(locale, 'en')
		 FROM users WHERE id = ?`, id))
}

func (r *repo) scanUser(row *sql.Row) (*User, error) {
	var u User
	var active, totpEnabled int
	var createdMS int64
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &u.Role, &active, &u.TOTPSecret, &totpEnabled, &createdMS, &u.Locale)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	u.IsActive = active != 0
	u.TOTPEnabled = totpEnabled != 0
	u.CreatedAt = time.UnixMilli(createdMS)
	return &u, nil
}

func (r *repo) SetTOTP(ctx context.Context, id, secret string, enabled bool) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET totp_secret = ?, totp_enabled = ? WHERE id = ?`,
		nullIfEmpty(secret), boolToInt(enabled), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r *repo) ReplaceRecoveryCodes(ctx context.Context, userID string, hashes []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, userID); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	for _, h := range hashes {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO recovery_codes (user_id, code_hash, created_at) VALUES (?, ?, ?)`,
			userID, h, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ConsumeRecoveryCode deletes a matching unused code, reporting whether one was found.
func (r *repo) ConsumeRecoveryCode(ctx context.Context, userID, hash string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?`, userID, hash)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (r *repo) CountRecoveryCodes(ctx context.Context, userID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM recovery_codes WHERE user_id = ?`, userID).Scan(&n)
	return n, err
}

func (r *repo) DeleteRecoveryCodes(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, userID)
	return err
}

func (r *repo) SetLocale(ctx context.Context, id, locale string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE users SET locale = ? WHERE id = ?`, locale, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r *repo) UpdateProfile(ctx context.Context, id, displayName, email, locale string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET display_name = ?, email = ?, locale = ? WHERE id = ?`, displayName, email, locale, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r *repo) UpdatePassword(ctx context.Context, id, passwordHash string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r *repo) UpdateRole(ctx context.Context, id, role string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE users SET role = ? WHERE id = ?`, role, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r *repo) SetActive(ctx context.Context, id string, active bool) error {
	res, err := r.db.ExecContext(ctx, `UPDATE users SET is_active = ? WHERE id = ?`, boolToInt(active), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r *repo) DeleteUser(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r *repo) CountActiveAdmins(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM users WHERE role = ? AND is_active = 1`, RoleAdmin).Scan(&n)
	return n, err
}

func (r *repo) CreateInvitation(ctx context.Context, inv Invitation) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO invitations (id, email, role, token, invited_by, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		inv.ID, inv.Email, inv.Role, inv.Token, nullIfEmpty(inv.InvitedBy),
		inv.CreatedAt.UnixMilli(), inv.ExpiresAt.UnixMilli())
	return err
}

func (r *repo) GetInvitationByToken(ctx context.Context, token string) (*Invitation, error) {
	var inv Invitation
	var invitedBy sql.NullString
	var createdMS, expiresMS int64
	err := r.db.QueryRowContext(ctx,
		`SELECT id, email, role, token, COALESCE(invited_by, ''), created_at, expires_at
		 FROM invitations WHERE token = ? AND accepted_at IS NULL`, token).
		Scan(&inv.ID, &inv.Email, &inv.Role, &inv.Token, &invitedBy, &createdMS, &expiresMS)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvitationNotFound
	}
	if err != nil {
		return nil, err
	}
	inv.InvitedBy = invitedBy.String
	inv.CreatedAt = time.UnixMilli(createdMS)
	inv.ExpiresAt = time.UnixMilli(expiresMS)
	return &inv, nil
}

func (r *repo) ListPendingInvitations(ctx context.Context) ([]Invitation, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, email, role, token, COALESCE(invited_by, ''), created_at, expires_at
		 FROM invitations WHERE accepted_at IS NULL ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Invitation
	for rows.Next() {
		var inv Invitation
		var createdMS, expiresMS int64
		if err := rows.Scan(&inv.ID, &inv.Email, &inv.Role, &inv.Token, &inv.InvitedBy, &createdMS, &expiresMS); err != nil {
			return nil, err
		}
		inv.CreatedAt = time.UnixMilli(createdMS)
		inv.ExpiresAt = time.UnixMilli(expiresMS)
		out = append(out, inv)
	}
	return out, rows.Err()
}

func (r *repo) DeleteInvitation(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM invitations WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrInvitationNotFound
	}
	return nil
}

func (r *repo) DeletePendingInvitationsForEmail(ctx context.Context, email string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM invitations WHERE email = ? AND accepted_at IS NULL`, email)
	return err
}

func (r *repo) MarkInvitationAccepted(ctx context.Context, id string, at time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE invitations SET accepted_at = ? WHERE id = ?`, at.UnixMilli(), id)
	return err
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (r *repo) ListSessions(ctx context.Context, userID string) ([]Session, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, user_id, created_at, expires_at, COALESCE(user_agent,''), COALESCE(ip,'')
		 FROM auth_sessions WHERE user_id = ? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var s Session
		var createdMS, expiresMS int64
		if err := rows.Scan(&s.ID, &s.UserID, &createdMS, &expiresMS, &s.UserAgent, &s.IP); err != nil {
			return nil, err
		}
		s.CreatedAt = time.UnixMilli(createdMS)
		s.ExpiresAt = time.UnixMilli(expiresMS)
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *repo) CreateToken(ctx context.Context, t APIToken, hash string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO api_tokens (id, user_id, name, token_hash, scopes, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		t.ID, t.UserID, t.Name, hash, joinScopes(t.Scopes), t.CreatedAt.UnixMilli())
	return err
}

func (r *repo) ListTokens(ctx context.Context, userID string) ([]APIToken, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, user_id, name, scopes, created_at, last_used_at FROM api_tokens
		 WHERE user_id = ? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIToken
	for rows.Next() {
		var t APIToken
		var scopes string
		var createdMS int64
		var lastMS sql.NullInt64
		if err := rows.Scan(&t.ID, &t.UserID, &t.Name, &scopes, &createdMS, &lastMS); err != nil {
			return nil, err
		}
		t.Scopes = splitScopes(scopes)
		t.CreatedAt = time.UnixMilli(createdMS)
		if lastMS.Valid {
			ts := time.UnixMilli(lastMS.Int64)
			t.LastUsedAt = &ts
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *repo) DeleteToken(ctx context.Context, id, userID string) error {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM api_tokens WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrTokenNotFound
	}
	return nil
}

// UserByTokenHash resolves an active user from a token hash, attaches the
// token's scopes to the returned principal, and stamps last_used_at.
func (r *repo) UserByTokenHash(ctx context.Context, hash string) (*User, error) {
	var tokenID, userID, scopes string
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, scopes FROM api_tokens WHERE token_hash = ?`, hash).Scan(&tokenID, &userID, &scopes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTokenNotFound
	}
	if err != nil {
		return nil, err
	}
	u, err := r.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !u.IsActive {
		return nil, ErrUserInactive
	}
	u.Scopes = splitScopes(scopes)
	_, _ = r.db.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = ? WHERE id = ?`, time.Now().UnixMilli(), tokenID)
	return u, nil
}

func (r *repo) CreateOrgToken(ctx context.Context, t OrgToken, hash string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO org_tokens (id, name, token_hash, scopes, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		t.ID, t.Name, hash, joinScopes(t.Scopes), nullIfEmpty(t.CreatedBy), t.CreatedAt.UnixMilli())
	return err
}

func (r *repo) ListOrgTokens(ctx context.Context) ([]OrgToken, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, scopes, COALESCE(created_by, ''), created_at, last_used_at FROM org_tokens
		 ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OrgToken
	for rows.Next() {
		var t OrgToken
		var scopes string
		var createdMS int64
		var lastMS sql.NullInt64
		if err := rows.Scan(&t.ID, &t.Name, &scopes, &t.CreatedBy, &createdMS, &lastMS); err != nil {
			return nil, err
		}
		t.Scopes = splitScopes(scopes)
		t.CreatedAt = time.UnixMilli(createdMS)
		if lastMS.Valid {
			ts := time.UnixMilli(lastMS.Int64)
			t.LastUsedAt = &ts
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *repo) DeleteOrgToken(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM org_tokens WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrTokenNotFound
	}
	return nil
}

// OrgTokenByHash resolves an org token from its hash and stamps last_used_at.
func (r *repo) OrgTokenByHash(ctx context.Context, hash string) (*OrgToken, error) {
	var t OrgToken
	var scopes string
	var createdMS int64
	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, scopes, COALESCE(created_by, ''), created_at FROM org_tokens WHERE token_hash = ?`, hash).
		Scan(&t.ID, &t.Name, &scopes, &t.CreatedBy, &createdMS)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTokenNotFound
	}
	if err != nil {
		return nil, err
	}
	t.Scopes = splitScopes(scopes)
	t.CreatedAt = time.UnixMilli(createdMS)
	_, _ = r.db.ExecContext(ctx, `UPDATE org_tokens SET last_used_at = ? WHERE id = ?`, time.Now().UnixMilli(), t.ID)
	return &t, nil
}

func (r *repo) CreateSession(ctx context.Context, s Session) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO auth_sessions (id, user_id, created_at, expires_at, user_agent, ip)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		s.ID, s.UserID, s.CreatedAt.UnixMilli(), s.ExpiresAt.UnixMilli(), s.UserAgent, s.IP)
	return err
}

func (r *repo) GetSession(ctx context.Context, id string) (*Session, error) {
	var s Session
	var createdMS, expiresMS int64
	err := r.db.QueryRowContext(ctx,
		`SELECT id, user_id, created_at, expires_at, COALESCE(user_agent,''), COALESCE(ip,'')
		 FROM auth_sessions WHERE id = ?`, id).
		Scan(&s.ID, &s.UserID, &createdMS, &expiresMS, &s.UserAgent, &s.IP)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}
	s.CreatedAt = time.UnixMilli(createdMS)
	s.ExpiresAt = time.UnixMilli(expiresMS)
	return &s, nil
}

func (r *repo) DeleteSession(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE id = ?`, id)
	return err
}

func (r *repo) DeleteUserSessions(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE user_id = ?`, userID)
	return err
}

func (r *repo) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE expires_at < ?`, now.UnixMilli())
	return err
}

func (r *repo) CreatePasswordResetToken(ctx context.Context, tokenHash, userID string, createdAt, expiresAt time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO password_reset_tokens (token_hash, user_id, created_at, expires_at)
		 VALUES (?, ?, ?, ?)`,
		tokenHash, userID, createdAt.UnixMilli(), expiresAt.UnixMilli())
	return err
}

func (r *repo) GetPasswordResetToken(ctx context.Context, tokenHash string) (*PasswordResetToken, error) {
	var t PasswordResetToken
	var createdMS, expiresMS int64
	err := r.db.QueryRowContext(ctx,
		`SELECT user_id, created_at, expires_at FROM password_reset_tokens WHERE token_hash = ?`, tokenHash).
		Scan(&t.UserID, &createdMS, &expiresMS)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrResetTokenNotFound
	}
	if err != nil {
		return nil, err
	}
	t.CreatedAt = time.UnixMilli(createdMS)
	t.ExpiresAt = time.UnixMilli(expiresMS)
	return &t, nil
}

func (r *repo) DeletePasswordResetToken(ctx context.Context, tokenHash string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM password_reset_tokens WHERE token_hash = ?`, tokenHash)
	return err
}

func (r *repo) DeletePasswordResetTokensForUser(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM password_reset_tokens WHERE user_id = ?`, userID)
	return err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
