package config

import "testing"

func TestLoadDefaultsAndValidation(t *testing.T) {
	t.Setenv("SESSION_SECRET", "0123456789012345678901234567890123") // >= 32 bytes
	t.Setenv("PORT", "9000")

	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Port != "9000" {
		t.Errorf("Port = %q, want 9000", c.Port)
	}
	if c.BaseURL != "http://localhost:9000" {
		t.Errorf("BaseURL = %q, want http://localhost:9000", c.BaseURL)
	}
	if c.DigestWorkers != 4 {
		t.Errorf("DigestWorkers default = %d, want 4", c.DigestWorkers)
	}
	if c.DatabaseURL == "" {
		t.Errorf("DatabaseURL should default to a file: DSN")
	}
}

func TestLoadRejectsShortSecret(t *testing.T) {
	t.Setenv("SESSION_SECRET", "too-short")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for short SESSION_SECRET, got nil")
	}
}

func TestLoadProxyAndAgeSettings(t *testing.T) {
	t.Setenv("SESSION_SECRET", "0123456789012345678901234567890123")
	t.Setenv("TRUST_PROXY_HEADERS", "true")
	t.Setenv("PROXY_HEADER", "x-real-ip") // case-insensitive → normalized
	t.Setenv("TRUSTED_PROXIES", "10.0.0.0/8, , 172.16.0.1")
	t.Setenv("MAX_EVENT_AGE_DAYS", "90")

	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !c.TrustProxyHeaders {
		t.Error("TrustProxyHeaders = false, want true")
	}
	if c.ProxyHeader != "X-Real-IP" {
		t.Errorf("ProxyHeader = %q, want X-Real-IP", c.ProxyHeader)
	}
	if len(c.TrustedProxies) != 2 ||
		c.TrustedProxies[0] != "10.0.0.0/8" || c.TrustedProxies[1] != "172.16.0.1" {
		t.Errorf("TrustedProxies = %v, want [10.0.0.0/8 172.16.0.1] (trimmed, no blanks)", c.TrustedProxies)
	}
	if c.MaxEventAgeDays != 90 {
		t.Errorf("MaxEventAgeDays = %d, want 90", c.MaxEventAgeDays)
	}
}

func TestProxyDefaults(t *testing.T) {
	t.Setenv("SESSION_SECRET", "0123456789012345678901234567890123")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.TrustProxyHeaders {
		t.Error("TrustProxyHeaders should default to false")
	}
	if c.ProxyHeader != "X-Forwarded-For" {
		t.Errorf("ProxyHeader default = %q, want X-Forwarded-For", c.ProxyHeader)
	}
	if c.MaxEventAgeDays != 0 {
		t.Errorf("MaxEventAgeDays default = %d, want 0 (disabled)", c.MaxEventAgeDays)
	}
}

func TestBaseURLTrimsTrailingSlash(t *testing.T) {
	t.Setenv("SESSION_SECRET", "0123456789012345678901234567890123")
	t.Setenv("BASE_URL", "https://bugs.example.com/")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.BaseURL != "https://bugs.example.com" {
		t.Errorf("BaseURL = %q, want trailing slash trimmed", c.BaseURL)
	}
}
