package monitors

import (
	"context"
	"net"
	"testing"
)

func TestBlockedIP(t *testing.T) {
	blocked := []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "172.16.5.5", "169.254.1.1", "0.0.0.0", "::1", "fe80::1"}
	for _, s := range blocked {
		if !blockedIP(net.ParseIP(s)) {
			t.Errorf("blockedIP(%s) = false, want true", s)
		}
	}
	allowed := []string{"8.8.8.8", "1.1.1.1", "203.0.113.10"}
	for _, s := range allowed {
		if blockedIP(net.ParseIP(s)) {
			t.Errorf("blockedIP(%s) = true, want false", s)
		}
	}
}

func TestValidateURL(t *testing.T) {
	ctx := context.Background()
	guard := NewSSRFGuard(false)

	// Scheme + host checks (use allowPrivate guard to skip DNS for these).
	open := NewSSRFGuard(true)
	for _, bad := range []string{"ftp://example.com", "file:///etc/passwd", "://nohost", "http://"} {
		if err := open.ValidateURL(ctx, bad); err == nil {
			t.Errorf("ValidateURL(%q) = nil, want error", bad)
		}
	}
	if err := open.ValidateURL(ctx, "https://example.com/health"); err != nil {
		t.Errorf("ValidateURL(public, allowPrivate) = %v, want nil", err)
	}

	// Private IP literals are blocked when allowPrivate=false (no network needed).
	for _, blocked := range []string{"http://127.0.0.1/", "http://10.0.0.5:8080/health", "http://[::1]/"} {
		if err := guard.ValidateURL(ctx, blocked); err == nil {
			t.Errorf("ValidateURL(%q) = nil, want blocked", blocked)
		}
	}
	// allowPrivate lets them through.
	if err := open.ValidateURL(ctx, "http://127.0.0.1/"); err != nil {
		t.Errorf("ValidateURL(127.0.0.1, allowPrivate) = %v, want nil", err)
	}
}

func TestDialControl(t *testing.T) {
	guard := NewSSRFGuard(false)
	if err := guard.control("tcp", "127.0.0.1:80", nil); err == nil {
		t.Error("control(127.0.0.1) = nil, want blocked")
	}
	if err := guard.control("tcp", "8.8.8.8:443", nil); err != nil {
		t.Errorf("control(8.8.8.8) = %v, want nil", err)
	}
	if err := NewSSRFGuard(true).control("tcp", "127.0.0.1:80", nil); err != nil {
		t.Errorf("control(127.0.0.1, allowPrivate) = %v, want nil", err)
	}
}
