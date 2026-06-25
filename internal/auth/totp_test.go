package auth

import (
	"testing"
	"time"
)

// RFC 6238 test vector (SHA-1, secret = ASCII "12345678901234567890"):
// at T=59s the 8-digit code is 94287082, so the 6-digit code is 287082.
const rfcSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

func TestTOTPRFCVector(t *testing.T) {
	got, err := totpCode(rfcSecret, time.Unix(59, 0))
	if err != nil {
		t.Fatalf("totpCode: %v", err)
	}
	if got != "287082" {
		t.Fatalf("code = %q, want 287082", got)
	}
}

func TestValidateTOTPSkew(t *testing.T) {
	secret, err := newTOTPSecret()
	if err != nil {
		t.Fatalf("secret: %v", err)
	}
	now := time.Unix(1_700_000_000, 0)
	code, _ := totpCode(secret, now)

	if !validateTOTP(secret, code, now) {
		t.Fatal("current code should validate")
	}
	// Code from the previous step still accepted (±1 skew).
	if !validateTOTP(secret, code, now.Add(30*time.Second)) {
		t.Fatal("previous-step code should validate within skew")
	}
	// Too far in the future → rejected.
	if validateTOTP(secret, code, now.Add(5*time.Minute)) {
		t.Fatal("stale code should be rejected")
	}
	if validateTOTP(secret, "000000", now) && code != "000000" {
		t.Fatal("wrong code should be rejected")
	}
}
