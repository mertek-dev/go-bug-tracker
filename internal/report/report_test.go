package report

import (
	"context"
	"strings"
	"testing"
	"time"

	"go-bug-tracker/internal/dashboards"
	"go-bug-tracker/internal/notify"
)

type fakeOverview struct {
	ov *dashboards.Overview
	bd dashboards.Breakdown
}

func (f fakeOverview) Overview(_ context.Context, _ string, _, _, _ int64) (*dashboards.Overview, error) {
	return f.ov, nil
}

func (f fakeOverview) IssueBreakdown(_ context.Context, _ string, _, _ int64) (dashboards.Breakdown, error) {
	return f.bd, nil
}

type capSender struct {
	calls int
	msg   notify.Message
	to    []string
}

func (c *capSender) Send(_ context.Context, to []string, msg notify.Message) error {
	c.calls++
	c.to = to
	c.msg = msg
	return nil
}

func recipients(addrs ...string) RecipientFunc {
	return func(context.Context) ([]string, error) { return addrs, nil }
}

func newSvc(ov *dashboards.Overview, bd dashboards.Breakdown, s notify.Sender, rcpt RecipientFunc) *Service {
	return NewService(Config{
		Dashboards: fakeOverview{ov: ov, bd: bd}, Sender: s, Recipients: rcpt,
		BaseURL: "https://bt.example.com", WeekStart: time.Monday, Hour: 9, Enabled: true,
	})
}

func TestBuildAndSendSkipsWhenNoEvents(t *testing.T) {
	sender := &capSender{}
	svc := newSvc(&dashboards.Overview{}, dashboards.Breakdown{}, sender, recipients("a@example.com"))
	sent, err := svc.BuildAndSend(context.Background(), time.Now().AddDate(0, 0, -7), time.Now())
	if err != nil {
		t.Fatalf("BuildAndSend: %v", err)
	}
	if sent {
		t.Fatal("expected no send for a week with 0 events")
	}
	if sender.calls != 0 {
		t.Fatalf("sender called %d times; want 0", sender.calls)
	}
}

func TestBuildAndSendRendersReport(t *testing.T) {
	ov := &dashboards.Overview{
		Summary: dashboards.Summary{
			Events: 1234, Transactions: 5678, NewIssues: 9, UnresolvedIssues: 20, CrashFreeSessions: 97.5,
		},
		Projects: []dashboards.ProjectSummary{
			{ProjectID: "p1", Name: "Checkout", Events: 1000, UnresolvedIssues: 12, CrashFreeSessions: 96.1},
			{ProjectID: "p2", Name: "Web", Events: 234, UnresolvedIssues: 8, CrashFreeSessions: -1},
		},
		TopIssues: []dashboards.TopIssue{
			{ID: "i1", ProjectID: "p1", Type: "KeyError", Value: "'shipping_address'", Level: "error", Count: 300},
		},
		TopTxns: []dashboards.TopTxn{
			{ProjectID: "p1", Transaction: "GET /api/orders", Op: "http.server", P95: 812.5},
		},
		Volume: []dashboards.Slot{
			{StartMS: time.Date(2026, 6, 23, 0, 0, 0, 0, time.UTC).UnixMilli(), Count: 500}, // Tue, busiest
			{StartMS: time.Date(2026, 6, 24, 0, 0, 0, 0, time.UTC).UnixMilli(), Count: 250},
			{StartMS: time.Date(2026, 6, 25, 0, 0, 0, 0, time.UTC).UnixMilli(), Count: 0},
		},
	}
	bd := dashboards.Breakdown{New: 10, Ongoing: 80, Resolved: 90, Ignored: 20, Total: 200}
	sender := &capSender{}
	svc := newSvc(ov, bd, sender, recipients("team@example.com"))

	sent, err := svc.BuildAndSend(context.Background(),
		time.Date(2026, 6, 23, 0, 0, 0, 0, time.UTC), time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("BuildAndSend: %v", err)
	}
	if !sent || sender.calls != 1 {
		t.Fatalf("expected exactly one send; sent=%v calls=%d", sent, sender.calls)
	}
	if got := sender.to; len(got) != 1 || got[0] != "team@example.com" {
		t.Fatalf("recipients = %v", got)
	}
	if !strings.Contains(sender.msg.Subject, "1234 errors") {
		t.Errorf("subject missing error count: %q", sender.msg.Subject)
	}
	for _, want := range []string{
		"Weekly report", "Jun 23", "Jun 29, 2026", // period is [start, end) → last day is end-1
		"1,234", "5,678", // formatted totals
		"Checkout", "Web", "—", // project rows incl. the no-session "—"
		"KeyError", "shipping_address", "300",
		"GET /api/orders", "812ms",
		"Issues breakdown", "Resolved", "width=\"45%\"", "background-color:#22c55e", "(45%)", // stacked bar segment
		"Daily events", "height:90px", "Tue", // busiest day → full-height bar
		"background-color:#6366f1", "background-color:#8b5cf6", // distinct per-bar colors
		"Errors by project", "width=\"100%\"", // Checkout is the busiest project bar
		"https://bt.example.com/projects/p1/issues/i1", // issue link
		"https://bt.example.com/dashboard",             // button
	} {
		if !strings.Contains(sender.msg.HTML, want) {
			t.Errorf("report HTML missing %q", want)
		}
	}
	for _, want := range []string{"Weekly report", "1,234", "Checkout", "KeyError"} {
		if !strings.Contains(sender.msg.Text, want) {
			t.Errorf("report text missing %q", want)
		}
	}
}

func TestBuildAndSendLocalized(t *testing.T) {
	ov := &dashboards.Overview{Summary: dashboards.Summary{Events: 10, Transactions: 20}}
	bd := dashboards.Breakdown{New: 5, Total: 5}
	sender := &capSender{}
	svc := NewService(Config{
		Dashboards: fakeOverview{ov: ov, bd: bd}, Sender: sender, Recipients: recipients("v@example.com"),
		Locales: func(context.Context, []string) (map[string]string, error) {
			return map[string]string{"v@example.com": "vi"}, nil
		},
		BaseURL: "https://bt.example.com", WeekStart: time.Monday, Hour: 9, Enabled: true,
	})
	sent, err := svc.BuildAndSend(context.Background(),
		time.Date(2026, 6, 23, 0, 0, 0, 0, time.UTC), time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC))
	if err != nil || !sent || sender.calls != 1 {
		t.Fatalf("send: sent=%v calls=%d err=%v", sent, sender.calls, err)
	}
	if !strings.Contains(sender.msg.Subject, "Báo cáo hàng tuần —") {
		t.Errorf("subject not localized: %q", sender.msg.Subject)
	}
	for _, want := range []string{"Báo cáo hàng tuần", "Lỗi", "Phân loại sự cố", "Mới"} {
		if !strings.Contains(sender.msg.HTML, want) {
			t.Errorf("vi report missing %q", want)
		}
	}
}

func TestWeekStartOnOrBefore(t *testing.T) {
	// Wed 2026-07-01.
	wed := time.Date(2026, 7, 1, 15, 0, 0, 0, time.UTC)
	if got := weekStartOnOrBefore(wed, time.Monday); !got.Equal(time.Date(2026, 6, 29, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("Monday week start = %s; want 2026-06-29", got.Format("2006-01-02"))
	}
	if got := weekStartOnOrBefore(wed, time.Sunday); !got.Equal(time.Date(2026, 6, 28, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("Sunday week start = %s; want 2026-06-28", got.Format("2006-01-02"))
	}
	// On the boundary day itself, the week starts that day.
	mon := time.Date(2026, 6, 29, 8, 0, 0, 0, time.UTC)
	if got := weekStartOnOrBefore(mon, time.Monday); !got.Equal(time.Date(2026, 6, 29, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("boundary week start = %s; want 2026-06-29", got.Format("2006-01-02"))
	}
}
