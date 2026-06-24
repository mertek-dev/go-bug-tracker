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
