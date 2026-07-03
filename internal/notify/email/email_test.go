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

func TestRenderExceptionAndTags(t *testing.T) {
	html, text, err := Render(Notification{
		Heading:        "New issue in Checkout",
		Body:           "KeyError: 'shipping_address'",
		ExceptionType:  "KeyError",
		ExceptionValue: "'shipping_address'",
		Frames: []Frame{
			{Function: "submit_order", Location: "checkout/service.py:88", InApp: true},
			{Function: "main", Location: "app.py:10", InApp: false},
		},
		FramesNote: "4 more frames not shown",
		Tags:       []MetaRow{{Label: "region", Value: "eu-west"}, {Label: "payment_provider", Value: "stripe"}},
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	for _, want := range []string{
		"Exception", "KeyError", "shipping_address", // value present (quotes are HTML-escaped)
		"submit_order", "checkout/service.py:88", "in-app",
		"main", "app.py:10", "4 more frames not shown",
		"Tags", "region", "eu-west", "payment_provider", "stripe",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("html missing %q", want)
		}
	}
	for _, want := range []string{"KeyError", "submit_order", "checkout/service.py:88", "region = eu-west"} {
		if !strings.Contains(text, want) {
			t.Errorf("text missing %q", want)
		}
	}
}

func TestRenderLocalizedVietnamese(t *testing.T) {
	// Alert notification in Vietnamese: static template labels come from the catalog.
	html, _, err := Render(Notification{
		Locale:         "vi",
		Heading:        "Sự cố mới trong Checkout",
		Body:           "boom",
		ExceptionType:  "KeyError",
		Frames:         []Frame{{Function: "f", Location: "a.py:1", InApp: true}},
		Tags:           []MetaRow{{Label: "region", Value: "eu"}},
		ExceptionValue: "x",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	for _, want := range []string{"Ngoại lệ", "Thẻ", "hệ thống tự lưu trữ"} { // exception, tags, footer
		if !strings.Contains(html, want) {
			t.Errorf("vi alert html missing %q", want)
		}
	}
	if strings.Contains(html, "self-hosted error") { // English footer must not leak
		t.Error("vi alert html still has English footer")
	}

	// Weekly report in Vietnamese.
	rhtml, _, err := RenderReport(Report{
		Locale: "vi", Heading: "Báo cáo hàng tuần", Events: 5, Transactions: 9,
		Breakdown: []ReportSegment{{Label: "Mới", Count: 5, Pct: 100, Color: "#6366f1"}},
		Volume:    []ReportBar{{Label: "Mon", Count: 5, HeightPx: 90, Color: "#6366f1"}},
		Projects:  []ReportProject{{Name: "P", Events: 5, Unresolved: 1, CrashFree: 99, BarPct: 100, Color: "#6366f1"}},
	})
	if err != nil {
		t.Fatalf("RenderReport: %v", err)
	}
	for _, want := range []string{"Lỗi", "Giao dịch", "Phân loại sự cố", "Sự kiện theo ngày", "Lỗi theo dự án"} {
		if !strings.Contains(rhtml, want) {
			t.Errorf("vi report html missing %q", want)
		}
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

func TestRenderHeaderLogo(t *testing.T) {
	// Default (no logo URL configured): header falls back to the text badge.
	html, _, err := Render(Notification{Heading: "H", Body: "B"})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(html, "<img") {
		t.Fatalf("expected text-badge fallback when logo URL unset:\n%s", html)
	}

	// With a hosted logo, the header renders an <img> pointing at it.
	SetLogoURL("https://bugs.example.com/favicon-192.png")
	defer SetLogoURL("")
	html, _, err = Render(Notification{Heading: "H", Body: "B"})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(html, `src="https://bugs.example.com/favicon-192.png"`) {
		t.Fatalf("hosted logo not rendered in header:\n%s", html)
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
			Preheader: "New issue in Checkout Service",
			Heading:   "New issue in Checkout Service",
			Body:      "TypeError: Cannot read properties of undefined (reading 'id')",
			Meta: []MetaRow{
				{Label: "Environment", Value: "production"}, {Label: "Culprit", Value: "GET /checkout/submit"},
				{Label: "Level", Value: "error"}, {Label: "User", Value: "buyer@example.com"},
			},
			ExceptionType:  "TypeError",
			ExceptionValue: "Cannot read properties of undefined (reading 'id')",
			Frames: []Frame{
				{Function: "renderCart", Location: "src/checkout.ts:88", InApp: true},
				{Function: "handler", Location: "src/server.ts:41", InApp: true},
				{Function: "dispatch", Location: "node_modules/next/dist/server.js:1200", InApp: false},
			},
			Tags:        []MetaRow{{Label: "region", Value: "eu-west"}, {Label: "browser", Value: "Chrome 120"}},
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

	reportHTML, _, err := RenderReport(Report{
		Preheader: "1,234 errors, 45,678 transactions this week",
		Heading:   "Weekly report",
		Period:    "Jun 23 – Jun 29, 2026",
		Events:    1234, Transactions: 45678, NewIssues: 18, Unresolved: 42, CrashFree: 97.4,
		Breakdown: []ReportSegment{
			{Label: "New", Count: 18, Pct: 9, Color: "#6366f1"},
			{Label: "Ongoing", Count: 96, Pct: 48, Color: "#f59e0b"},
			{Label: "Resolved", Count: 74, Pct: 37, Color: "#22c55e"},
			{Label: "Ignored", Count: 12, Pct: 6, Color: "#a1a1aa"},
		},
		Volume: []ReportBar{
			{Label: "Mon", Count: 120, HeightPx: 43, Color: "#6366f1"}, {Label: "Tue", Count: 250, HeightPx: 90, Color: "#8b5cf6"},
			{Label: "Wed", Count: 90, HeightPx: 32, Color: "#0ea5e9"}, {Label: "Thu", Count: 200, HeightPx: 72, Color: "#14b8a6"},
			{Label: "Fri", Count: 180, HeightPx: 65, Color: "#f59e0b"}, {Label: "Sat", Count: 40, HeightPx: 14, Color: "#ef4444"},
			{Label: "Sun", Count: 0, HeightPx: 0, Color: "#ec4899"},
		},
		Projects: []ReportProject{
			{Name: "Checkout Service", Events: 900, Unresolved: 20, CrashFree: 96.1, BarPct: 100, Color: "#6366f1"},
			{Name: "Web App", Events: 300, Unresolved: 15, CrashFree: 99.2, BarPct: 33, Color: "#8b5cf6"},
			{Name: "Worker", Events: 34, Unresolved: 7, CrashFree: -1, BarPct: 4, Color: "#0ea5e9"},
		},
		TopIssues: []ReportIssue{
			{Title: "KeyError: 'shipping_address'", Level: "error", Count: 412, URL: "https://bt.example.com/i/1"},
			{Title: "TimeoutError: upstream timed out", Level: "error", Count: 208, URL: "https://bt.example.com/i/2"},
			{Title: "OutOfMemoryError: heap exceeded", Level: "fatal", Count: 96, URL: "https://bt.example.com/i/3"},
		},
		TopTxns: []ReportTxn{
			{Transaction: "GET /api/orders", Op: "http.server", P95Ms: 1240},
			{Transaction: "POST /checkout/pay", Op: "http.server", P95Ms: 812},
		},
		ButtonLabel: "Open dashboard", ButtonURL: "https://bt.example.com/dashboard",
	})
	if err != nil {
		t.Fatalf("render report: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "weekly_report.html"), []byte(reportHTML), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}

	// Vietnamese variants (localized labels + Go-built headings/segments).
	viAlert, _, _ := Render(Notification{
		Locale: "vi", Heading: "Sự cố mới trong Checkout Service",
		Body:          "PaymentGatewayError: gateway 502 from stripe upstream",
		Meta:          []MetaRow{{Label: T("vi", "meta_environment"), Value: "production"}, {Label: T("vi", "meta_level"), Value: "error"}, {Label: T("vi", "meta_user"), Value: "vip@example.com"}},
		ExceptionType: "PaymentGatewayError", ExceptionValue: "gateway 502 from stripe upstream",
		Frames:      []Frame{{Function: "charge", Location: "gateway/stripe.py:63", InApp: true}, {Function: "main", Location: "app.py:10"}},
		Tags:        []MetaRow{{Label: "region", Value: "eu-west"}, {Label: "payment_provider", Value: "stripe"}},
		ButtonLabel: T("vi", "btn_view_issue"), ButtonURL: "https://bt.example.com/i/1",
	})
	_ = os.WriteFile(filepath.Join(dir, "issue_alert_vi.html"), []byte(viAlert), 0o644)

	viReport, _, _ := RenderReport(Report{
		Locale: "vi", Heading: T("vi", "report_title"), Period: "Jun 23 – Jun 29, 2026",
		Events: 1234, Transactions: 45678, NewIssues: 18, Unresolved: 42, CrashFree: 97.4,
		Breakdown: []ReportSegment{
			{Label: T("vi", "seg_new"), Count: 18, Pct: 9, Color: "#6366f1"},
			{Label: T("vi", "seg_ongoing"), Count: 96, Pct: 48, Color: "#f59e0b"},
			{Label: T("vi", "seg_resolved"), Count: 74, Pct: 37, Color: "#22c55e"},
			{Label: T("vi", "seg_ignored"), Count: 12, Pct: 6, Color: "#a1a1aa"},
		},
		Volume: []ReportBar{
			{Label: "Mon", Count: 120, HeightPx: 43, Color: "#6366f1"}, {Label: "Tue", Count: 250, HeightPx: 90, Color: "#8b5cf6"},
			{Label: "Wed", Count: 90, HeightPx: 32, Color: "#0ea5e9"},
		},
		Projects: []ReportProject{
			{Name: "Checkout Service", Events: 900, Unresolved: 20, CrashFree: 96.1, BarPct: 100, Color: "#6366f1"},
			{Name: "Web App", Events: 300, Unresolved: 15, CrashFree: 99.2, BarPct: 33, Color: "#8b5cf6"},
		},
		TopIssues:   []ReportIssue{{Title: "KeyError: 'shipping_address'", Level: "error", Count: 412}},
		TopTxns:     []ReportTxn{{Transaction: "GET /api/orders", Op: "http.server", P95Ms: 1240}},
		ButtonLabel: T("vi", "btn_open_dashboard"), ButtonURL: "https://bt.example.com/dashboard",
	})
	_ = os.WriteFile(filepath.Join(dir, "weekly_report_vi.html"), []byte(viReport), 0o644)
}
