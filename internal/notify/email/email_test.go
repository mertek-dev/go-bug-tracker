package email

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderNotification(t *testing.T) {
	html, text, err := Render(Notification{
		Preheader:   "preview text",
		Heading:     "New issue in Checkout",
		Body:        "TypeError: x is undefined",
		Meta:        []MetaRow{{Label: "Level", Value: "error"}},
		ButtonLabel: "View issue",
		ButtonURL:   "https://bt.example.com/projects/p1/issues/i1",
		Footnote:    "expires soon",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	// HTML is a full, self-contained document with the shared chrome.
	for _, want := range []string{
		"<!DOCTYPE html>",
		AppName, // header + footer branding
		"New issue in Checkout",
		"TypeError: x is undefined",
		"View issue",
		"https://bt.example.com/projects/p1/issues/i1",
		"error",
		"preview text",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("html missing %q", want)
		}
	}

	// Text alternative carries the same essentials, no markup.
	for _, want := range []string{"New issue in Checkout", "TypeError: x is undefined", "https://bt.example.com/projects/p1/issues/i1"} {
		if !strings.Contains(text, want) {
			t.Errorf("text missing %q", want)
		}
	}
	if strings.Contains(text, "<") {
		t.Errorf("text body should not contain markup:\n%s", text)
	}
}

func TestRenderEscapesUserContent(t *testing.T) {
	html, _, err := Render(Notification{
		Heading: "Alert",
		Body:    `<script>alert('xss')</script>`,
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(html, "<script>") {
		t.Fatalf("user content not escaped in HTML:\n%s", html)
	}
	if !strings.Contains(html, "&lt;script&gt;") {
		t.Fatalf("expected escaped script tag:\n%s", html)
	}
}

func TestRenderOmitsButtonWithoutURL(t *testing.T) {
	html, _, err := Render(Notification{Heading: "H", Body: "B", ButtonLabel: "Ignored"})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(html, "Ignored") {
		t.Fatalf("button rendered despite empty URL:\n%s", html)
	}
}

// TestRenderPreview dumps sample HTML to EMAIL_PREVIEW_DIR (when set) for manual
// / headless visual review. It is a no-op in normal test runs.
func TestRenderPreview(t *testing.T) {
	dir := os.Getenv("EMAIL_PREVIEW_DIR")
	if dir == "" {
		t.Skip("set EMAIL_PREVIEW_DIR to dump sample emails")
	}
	samples := map[string]Notification{
		"password_reset": {
			Preheader:   "Reset your password — the link expires in 1 hour.",
			Heading:     "Reset your password",
			Body:        "We received a request to reset the password for your account. Choose a new password using the button below.",
			ButtonLabel: "Reset password",
			ButtonURL:   "https://bt.example.com/reset-password?token=abc123",
			Footnote:    "This link expires in 1 hour and can be used once. If you didn't request a password reset, you can safely ignore this email.",
		},
		"issue_alert": {
			Preheader:   "New issue in Checkout Service",
			Heading:     "New issue in Checkout Service",
			Body:        "TypeError: Cannot read properties of undefined (reading 'id')",
			Meta:        []MetaRow{{Label: "Culprit", Value: "src/checkout.ts in renderCart"}, {Label: "Level", Value: "error"}},
			ButtonLabel: "View issue",
			ButtonURL:   "https://bt.example.com/projects/p1/issues/i1",
		},
	}
	for name, n := range samples {
		html, _, err := Render(n)
		if err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".html"), []byte(html), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}
