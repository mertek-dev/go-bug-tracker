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
)

// Repository persists users and sessions.
type Repository interface {
	CountUsers(ctx context.Context) (int, error)
	ListUsers(ctx context.Context) ([]User, error)
	CreateUser(ctx context.Context, u User) error
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	GetUserByID(ctx context.Context, id string) (*User, error)

	CreateSession(ctx context.Context, s Session) error
	GetSession(ctx context.Context, id string) (*Session, error)
	DeleteSession(ctx context.Context, id string) error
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
		`SELECT id, email, password_hash, display_name, role, is_active, created_at
		 FROM users WHERE is_active = 1 ORDER BY display_name, email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		var active int
		var createdMS int64
		if err := rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &u.Role, &active, &createdMS); err != nil {
			return nil, err
		}
		u.IsActive = active != 0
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
		`SELECT id, email, password_hash, display_name, role, is_active, created_at
		 FROM users WHERE email = ?`, email))
}

func (r *repo) GetUserByID(ctx context.Context, id string) (*User, error) {
	return r.scanUser(r.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash, display_name, role, is_active, created_at
		 FROM users WHERE id = ?`, id))
}

func (r *repo) scanUser(row *sql.Row) (*User, error) {
	var u User
	var active int
	var createdMS int64
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &u.Role, &active, &createdMS)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	u.IsActive = active != 0
	u.CreatedAt = time.UnixMilli(createdMS)
	return &u, nil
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

func (r *repo) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE expires_at < ?`, now.UnixMilli())
	return err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
