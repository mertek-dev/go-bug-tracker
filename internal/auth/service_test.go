package auth

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newService(t *testing.T) *Service {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "auth.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewService(NewRepository(db))
}

func TestSetupFlow(t *testing.T) {
	ctx := context.Background()
	s := newService(t)

	needs, err := s.NeedsSetup(ctx)
	if err != nil || !needs {
		t.Fatalf("NeedsSetup = (%v, %v), want (true, nil)", needs, err)
	}

	u, err := s.Setup(ctx, "Admin@Example.com", "supersecret", "Boss")
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if u.Role != RoleAdmin {
		t.Errorf("role = %q, want admin", u.Role)
	}
	if u.Email != "admin@example.com" {
		t.Errorf("email = %q, want lowercased", u.Email)
	}

	needs, _ = s.NeedsSetup(ctx)
	if needs {
		t.Error("NeedsSetup should be false after setup")
	}
	if _, err := s.Setup(ctx, "second@example.com", "supersecret", ""); !errors.Is(err, ErrAlreadyInitialized) {
		t.Fatalf("second Setup err = %v, want ErrAlreadyInitialized", err)
	}
}

func TestSetupValidation(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	if _, err := s.Setup(ctx, "noatsign", "supersecret", ""); !errors.Is(err, ErrInvalidEmail) {
		t.Errorf("bad email err = %v, want ErrInvalidEmail", err)
	}
	if _, err := s.Setup(ctx, "a@b.com", "short", ""); !errors.Is(err, ErrWeakPassword) {
		t.Errorf("weak password err = %v, want ErrWeakPassword", err)
	}
}

func TestLoginAndAuthenticate(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	if _, err := s.Setup(ctx, "admin@example.com", "supersecret", ""); err != nil {
		t.Fatalf("setup: %v", err)
	}

	sess, u, err := s.Login(ctx, "admin@example.com", "supersecret", "", "agent", "1.2.3.4")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if sess.ID == "" || u.Email != "admin@example.com" {
		t.Fatalf("unexpected login result: %+v / %+v", sess, u)
	}

	got, err := s.Authenticate(ctx, sess.ID)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if got.ID != u.ID {
		t.Errorf("authenticated user = %s, want %s", got.ID, u.ID)
	}

	// Wrong password and unknown email both yield ErrInvalidCredentials.
	if _, _, err := s.Login(ctx, "admin@example.com", "nope", "", "", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("bad password err = %v, want ErrInvalidCredentials", err)
	}
	if _, _, err := s.Login(ctx, "ghost@example.com", "whatever", "", "", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("unknown email err = %v, want ErrInvalidCredentials", err)
	}
}

func TestLogoutInvalidatesSession(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	_, _ = s.Setup(ctx, "admin@example.com", "supersecret", "")
	sess, _, _ := s.Login(ctx, "admin@example.com", "supersecret", "", "", "")

	if err := s.Logout(ctx, sess.ID); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := s.Authenticate(ctx, sess.ID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("Authenticate after logout err = %v, want ErrSessionNotFound", err)
	}
}
