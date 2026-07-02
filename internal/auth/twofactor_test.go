package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestTOTPEnrollEnableLogin(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	u, _ := s.Setup(ctx, "admin@example.com", "supersecret", "")

	secret, url, err := s.BeginTOTP(ctx, u.ID)
	if err != nil || secret == "" || url == "" {
		t.Fatalf("BeginTOTP = (%q, %q, %v)", secret, url, err)
	}
	// Not enabled until confirmed: login works without a code.
	if _, _, err := s.Login(ctx, "admin@example.com", "supersecret", "", "", ""); err != nil {
		t.Fatalf("login pre-enable: %v", err)
	}

	// Wrong code can't enable.
	if _, err := s.EnableTOTP(ctx, u.ID, "000000"); !errors.Is(err, ErrInvalidTOTP) {
		t.Fatalf("enable w/ bad code = %v, want ErrInvalidTOTP", err)
	}
	// Correct code enables + returns recovery codes.
	code, _ := totpCode(secret, time.Now())
	recovery, err := s.EnableTOTP(ctx, u.ID, code)
	if err != nil {
		t.Fatalf("EnableTOTP: %v", err)
	}
	if len(recovery) != recoveryCodeCount {
		t.Fatalf("recovery codes = %d, want %d", len(recovery), recoveryCodeCount)
	}

	// Now login requires a code.
	if _, _, err := s.Login(ctx, "admin@example.com", "supersecret", "", "", ""); !errors.Is(err, ErrTOTPRequired) {
		t.Fatalf("login w/o code = %v, want ErrTOTPRequired", err)
	}
	if _, _, err := s.Login(ctx, "admin@example.com", "supersecret", "000000", "", ""); !errors.Is(err, ErrInvalidTOTP) {
		t.Fatalf("login w/ bad code = %v, want ErrInvalidTOTP", err)
	}
	code, _ = totpCode(secret, time.Now())
	if _, _, err := s.Login(ctx, "admin@example.com", "supersecret", code, "", ""); err != nil {
		t.Fatalf("login w/ good code: %v", err)
	}

	// Disable with a valid code → login no longer needs one.
	code, _ = totpCode(secret, time.Now())
	if err := s.DisableTOTP(ctx, u.ID, code); err != nil {
		t.Fatalf("DisableTOTP: %v", err)
	}
	if _, _, err := s.Login(ctx, "admin@example.com", "supersecret", "", "", ""); err != nil {
		t.Fatalf("login after disable: %v", err)
	}
}

func TestRecoveryCodeLogin(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	u, _ := s.Setup(ctx, "admin@example.com", "supersecret", "")
	secret, _, _ := s.BeginTOTP(ctx, u.ID)
	code, _ := totpCode(secret, time.Now())
	recovery, err := s.EnableTOTP(ctx, u.ID, code)
	if err != nil {
		t.Fatalf("EnableTOTP: %v", err)
	}

	if n, _ := s.RecoveryCodesRemaining(ctx, u.ID); n != recoveryCodeCount {
		t.Fatalf("remaining = %d, want %d", n, recoveryCodeCount)
	}

	// Logging in with a recovery code (dashes/casing tolerated) works...
	rc := recovery[0]
	if _, _, err := s.Login(ctx, "admin@example.com", "supersecret", rc, "", ""); err != nil {
		t.Fatalf("login w/ recovery code: %v", err)
	}
	// ...and that code is now single-use.
	if _, _, err := s.Login(ctx, "admin@example.com", "supersecret", rc, "", ""); !errors.Is(err, ErrInvalidTOTP) {
		t.Fatalf("reused recovery code err = %v, want ErrInvalidTOTP", err)
	}
	if n, _ := s.RecoveryCodesRemaining(ctx, u.ID); n != recoveryCodeCount-1 {
		t.Fatalf("remaining after use = %d, want %d", n, recoveryCodeCount-1)
	}

	// Regenerate replaces the set; old codes stop working.
	fresh, err := s.RegenerateRecoveryCodes(ctx, u.ID)
	if err != nil || len(fresh) != recoveryCodeCount {
		t.Fatalf("regenerate = (%d, %v)", len(fresh), err)
	}
	if _, _, err := s.Login(ctx, "admin@example.com", "supersecret", recovery[1], "", ""); !errors.Is(err, ErrInvalidTOTP) {
		t.Fatalf("old code after regen err = %v, want ErrInvalidTOTP", err)
	}
	if _, _, err := s.Login(ctx, "admin@example.com", "supersecret", fresh[0], "", ""); err != nil {
		t.Fatalf("new recovery code: %v", err)
	}

	// Disabling 2FA clears recovery codes.
	c2, _ := totpCode(secret, time.Now())
	if err := s.DisableTOTP(ctx, u.ID, c2); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if n, _ := s.RecoveryCodesRemaining(ctx, u.ID); n != 0 {
		t.Fatalf("remaining after disable = %d, want 0", n)
	}
}

func TestAPITokens(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	u, _ := s.Setup(ctx, "admin@example.com", "supersecret", "")

	raw, tok, err := s.CreateAPIToken(ctx, u.ID, "CI deploy", nil)
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}
	if raw == "" || tok.Name != "CI deploy" {
		t.Fatalf("token = %q / %+v", raw, tok)
	}

	// The raw token authenticates to its user.
	got, err := s.AuthenticateToken(ctx, raw)
	if err != nil || got.ID != u.ID {
		t.Fatalf("AuthenticateToken = (%v, %v)", got, err)
	}
	// A bogus token fails.
	if _, err := s.AuthenticateToken(ctx, "gbt_nope"); !errors.Is(err, ErrTokenNotFound) {
		t.Fatalf("bogus token err = %v, want ErrTokenNotFound", err)
	}

	list, _ := s.ListAPITokens(ctx, u.ID)
	if len(list) != 1 {
		t.Fatalf("tokens = %d, want 1", len(list))
	}

	// Revoke → no longer authenticates.
	if err := s.RevokeAPIToken(ctx, u.ID, tok.ID); err != nil {
		t.Fatalf("RevokeAPIToken: %v", err)
	}
	if _, err := s.AuthenticateToken(ctx, raw); !errors.Is(err, ErrTokenNotFound) {
		t.Fatalf("revoked token still works: %v", err)
	}
}
