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
)

// DefaultSessionTTL is how long a login session lasts.
const DefaultSessionTTL = 30 * 24 * time.Hour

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

// Login verifies credentials and starts a session. It returns ErrInvalidCredentials
// for both unknown emails and bad passwords (no account enumeration).
func (s *Service) Login(ctx context.Context, email, password, userAgent, ip string) (*Session, *User, error) {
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
