package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

// seedUser creates an admin via Setup and returns their email/password.
func seedUser(t *testing.T, s *Service) (email, password string) {
	t.Helper()
	email, password = "user@example.com", "supersecret"
	if _, err := s.Setup(context.Background(), email, password, "User"); err != nil {
		t.Fatalf("setup: %v", err)
	}
	return email, password
}

func TestPasswordResetFlow(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	email, oldPass := seedUser(t, s)

	// An existing session should not survive the reset.
	sess, _, err := s.Login(ctx, email, oldPass, "", "ua", "ip")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	token, u, err := s.RequestPasswordReset(ctx, "USER@example.com") // case-insensitive
	if err != nil || u == nil || token == "" {
		t.Fatalf("RequestPasswordReset = (%q, %v, %v), want a token", token, u, err)
	}

	if err := s.CheckResetToken(ctx, token); err != nil {
		t.Fatalf("CheckResetToken on fresh token: %v", err)
	}

	if _, err := s.ResetPassword(ctx, token, "brandnewpass"); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}

	// Old password no longer works; new one does.
	if _, _, err := s.Login(ctx, email, oldPass, "", "", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("login with old password err = %v, want ErrInvalidCredentials", err)
	}
	if _, _, err := s.Login(ctx, email, "brandnewpass", "", "", ""); err != nil {
		t.Errorf("login with new password: %v", err)
	}

	// The pre-reset session is invalidated.
	if _, err := s.Authenticate(ctx, sess.ID); !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("Authenticate(old session) err = %v, want ErrSessionNotFound", err)
	}

	// The token is single-use.
	if err := s.CheckResetToken(ctx, token); !errors.Is(err, ErrResetTokenInvalid) {
		t.Errorf("CheckResetToken after use err = %v, want ErrResetTokenInvalid", err)
	}
}

func TestPasswordResetUnknownEmailIsSilent(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	seedUser(t, s)

	token, u, err := s.RequestPasswordReset(ctx, "nobody@example.com")
	if err != nil {
		t.Fatalf("err = %v, want nil (no enumeration)", err)
	}
	if token != "" || u != nil {
		t.Errorf("got (%q, %v), want empty token + nil user", token, u)
	}
}

func TestPasswordResetExpired(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	email, _ := seedUser(t, s)

	token, _, err := s.RequestPasswordReset(ctx, email)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	// Jump past the TTL.
	s.now = func() time.Time { return time.Now().Add(PasswordResetTTL + time.Minute) }

	if err := s.CheckResetToken(ctx, token); !errors.Is(err, ErrResetTokenInvalid) {
		t.Errorf("CheckResetToken(expired) = %v, want ErrResetTokenInvalid", err)
	}
	if _, err := s.ResetPassword(ctx, token, "brandnewpass"); !errors.Is(err, ErrResetTokenInvalid) {
		t.Errorf("ResetPassword(expired) = %v, want ErrResetTokenInvalid", err)
	}
}

func TestPasswordResetWeakPassword(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	email, _ := seedUser(t, s)

	token, _, _ := s.RequestPasswordReset(ctx, email)
	if _, err := s.ResetPassword(ctx, token, "short"); !errors.Is(err, ErrWeakPassword) {
		t.Errorf("ResetPassword(weak) = %v, want ErrWeakPassword", err)
	}
	// A rejected weak attempt must not consume the token.
	if _, err := s.ResetPassword(ctx, token, "longenough"); err != nil {
		t.Errorf("ResetPassword(valid, after weak) = %v, want nil", err)
	}
}

func TestPasswordResetSupersedesPriorToken(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	email, _ := seedUser(t, s)

	first, _, _ := s.RequestPasswordReset(ctx, email)
	second, _, _ := s.RequestPasswordReset(ctx, email)
	if first == second {
		t.Fatal("expected a fresh token on re-request")
	}
	if err := s.CheckResetToken(ctx, first); !errors.Is(err, ErrResetTokenInvalid) {
		t.Errorf("first token after re-request = %v, want ErrResetTokenInvalid", err)
	}
	if err := s.CheckResetToken(ctx, second); err != nil {
		t.Errorf("second token = %v, want valid", err)
	}
}

func TestResetTokenInvalidForGarbage(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	seedUser(t, s)
	for _, tok := range []string{"", "not-a-real-token"} {
		if err := s.CheckResetToken(ctx, tok); !errors.Is(err, ErrResetTokenInvalid) {
			t.Errorf("CheckResetToken(%q) = %v, want ErrResetTokenInvalid", tok, err)
		}
	}
}
