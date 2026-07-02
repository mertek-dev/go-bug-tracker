package auth

import (
	"context"
	"errors"
	"testing"
)

func TestUpdateProfile(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	u, _ := s.Setup(ctx, "admin@example.com", "supersecret", "Boss")

	updated, err := s.UpdateProfile(ctx, u.ID, "New Name", "New@Example.com", "vi")
	if err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	if updated.DisplayName != "New Name" || updated.Email != "new@example.com" {
		t.Fatalf("profile = %+v, want New Name / lowercased email", updated)
	}
	if updated.Locale != "vi" {
		t.Fatalf("locale = %q, want vi", updated.Locale)
	}
	// An unsupported locale falls back to the default.
	if again, err := s.UpdateProfile(ctx, u.ID, "New Name", "new@example.com", "xx"); err != nil || again.Locale != "en" {
		t.Fatalf("locale fallback = %q (err %v), want en", again.Locale, err)
	}

	if _, err := s.UpdateProfile(ctx, u.ID, "x", "bademail", "en"); !errors.Is(err, ErrInvalidEmail) {
		t.Errorf("bad email err = %v, want ErrInvalidEmail", err)
	}
}

func TestUpdateProfileEmailTaken(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	admin, _ := s.Setup(ctx, "admin@example.com", "supersecret", "Admin")
	// Create a second user to collide with.
	second, err := s.createUser(ctx, "dev@example.com", "supersecret", "Dev", RoleMember)
	if err != nil {
		t.Fatalf("create second: %v", err)
	}
	if _, err := s.UpdateProfile(ctx, second.ID, "Dev", "admin@example.com", "en"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("err = %v, want ErrEmailTaken", err)
	}
	_ = admin
}

func TestChangePassword(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	u, _ := s.Setup(ctx, "admin@example.com", "supersecret", "")

	// Wrong current password.
	if err := s.ChangePassword(ctx, u.ID, "wrong", "newsecret1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong current err = %v, want ErrInvalidCredentials", err)
	}
	// Weak new password.
	if err := s.ChangePassword(ctx, u.ID, "supersecret", "short"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("weak new err = %v, want ErrWeakPassword", err)
	}
	// Success → can log in with the new password, not the old.
	if err := s.ChangePassword(ctx, u.ID, "supersecret", "newsecret1"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if _, _, err := s.Login(ctx, "admin@example.com", "newsecret1", "", "", ""); err != nil {
		t.Fatalf("login with new password: %v", err)
	}
	if _, _, err := s.Login(ctx, "admin@example.com", "supersecret", "", "", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password should fail, got %v", err)
	}
}

func TestListAndRevokeSessions(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	u, _ := s.Setup(ctx, "admin@example.com", "supersecret", "")
	s1, _, _ := s.Login(ctx, "admin@example.com", "supersecret", "", "browser-a", "1.1.1.1")
	s2, _, _ := s.Login(ctx, "admin@example.com", "supersecret", "", "browser-b", "2.2.2.2")

	sessions, err := s.ListSessions(ctx, u.ID)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("len = %d, want 2", len(sessions))
	}

	// Revoking another user's session id is rejected (ownership).
	other, _ := s.createUser(ctx, "dev@example.com", "supersecret", "Dev", RoleMember)
	if err := s.RevokeSession(ctx, other.ID, s1.ID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("cross-user revoke err = %v, want ErrSessionNotFound", err)
	}

	if err := s.RevokeSession(ctx, u.ID, s1.ID); err != nil {
		t.Fatalf("RevokeSession: %v", err)
	}
	if _, err := s.Authenticate(ctx, s1.ID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("revoked session still valid: %v", err)
	}
	// The other session still works.
	if _, err := s.Authenticate(ctx, s2.ID); err != nil {
		t.Fatalf("s2 should still be valid: %v", err)
	}
}
