package alerts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"go-bug-tracker/internal/notify"
	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

type fakeEnq struct {
	mu       sync.Mutex
	payloads []string
}

func (f *fakeEnq) Enqueue(_ context.Context, _, payload string, _ time.Time) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.payloads = append(f.payloads, payload)
	return "job", nil
}
func (f *fakeEnq) last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.payloads) == 0 {
		return ""
	}
	return f.payloads[len(f.payloads)-1]
}

type fakeSender struct {
	mu       sync.Mutex
	sent     int
	lastTo   []string
	lastSub  string
	lastHTML string
	lastText string
	fail     bool
}

func (f *fakeSender) Send(_ context.Context, to []string, msg notify.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("smtp boom")
	}
	f.sent++
	f.lastTo = to
	f.lastSub = msg.Subject
	f.lastHTML = msg.HTML
	f.lastText = msg.Text
	return nil
}

func newTestService(t *testing.T) (*Service, *sql.DB, *fakeEnq, *fakeSender) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "a.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	enq := &fakeEnq{}
	sender := &fakeSender{}
	svc := NewService(Config{
		DB: db, Queue: enq, Sender: sender, BaseURL: "http://x",
		Members:             func(context.Context) ([]string, error) { return []string{"a@x.io", "b@x.io"}, nil },
		ProjectName:         func(context.Context, string) (string, error) { return "Proj", nil },
		WebhookAllowPrivate: true, // tests POST to httptest on 127.0.0.1
	})
	return svc, db, enq, sender
}

func seedProject(t *testing.T, db *sql.DB, id string, num int64, alertNew, alertReg int) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO projects (id, project_number, slug, name, alert_on_new_issue, alert_on_regression, created_at)
		 VALUES (?,?,?,?,?,?,0)`, id, num, id, id, alertNew, alertReg); err != nil {
		t.Fatalf("seed project: %v", err)
	}
}

func emailChannel(t *testing.T, svc *Service, project string) Channel {
	t.Helper()
	ch, err := svc.CreateChannel(context.Background(), project, ChannelInput{
		Type: ChannelEmail, Name: "members", Config: json.RawMessage(`{"members":true}`), Enabled: true,
	})
	if err != nil {
		t.Fatalf("create channel: %v", err)
	}
	return ch
}

func deliveryStatus(t *testing.T, db *sql.DB, id string) (string, int) {
	t.Helper()
	var status string
	var attempts int
	if err := db.QueryRow(`SELECT status, attempts FROM alert_deliveries WHERE id=?`, id).Scan(&status, &attempts); err != nil {
		t.Fatalf("query delivery: %v", err)
	}
	return status, attempts
}

func deliveryCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM alert_deliveries`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func lastDeliveryID(t *testing.T, db *sql.DB) string {
	t.Helper()
	var id string
	if err := db.QueryRow(`SELECT id FROM alert_deliveries ORDER BY created_at DESC LIMIT 1`).Scan(&id); err != nil {
		t.Fatalf("last delivery: %v", err)
	}
	return id
}

func TestDispatchAndEmailDelivery(t *testing.T) {
	svc, db, enq, sender := newTestService(t)
	ctx := context.Background()
	seedProject(t, db, "p1", 1, 1, 1)
	ch := emailChannel(t, svc, "p1")
	if _, err := svc.CreateRule(ctx, "p1", RuleInput{
		Name: "New", Trigger: TriggerNewIssue, Enabled: true, ChannelIDs: []string{ch.ID},
	}); err != nil {
		t.Fatalf("create rule: %v", err)
	}

	svc.Dispatch(ctx, Event{Trigger: TriggerNewIssue, ProjectID: "p1", IssueID: "i1", Title: "boom", Level: "error"})
	if deliveryCount(t, db) != 1 {
		t.Fatalf("want 1 delivery, got %d", deliveryCount(t, db))
	}
	id := lastDeliveryID(t, db)
	if st, _ := deliveryStatus(t, db, id); st != StatusPending {
		t.Errorf("status before job = %s, want pending", st)
	}

	// Run the enqueued delivery job → email sent, status flips to sent.
	if err := svc.HandleDelivery(ctx, enq.last(), 1, 5); err != nil {
		t.Fatalf("handle delivery: %v", err)
	}
	if sender.sent != 1 || len(sender.lastTo) != 2 {
		t.Errorf("email not sent to members: sent=%d to=%v", sender.sent, sender.lastTo)
	}
	if st, _ := deliveryStatus(t, db, id); st != StatusSent {
		t.Errorf("status after job = %s, want sent", st)
	}
}

func TestRuleMatchingConditions(t *testing.T) {
	svc, db, _, _ := newTestService(t)
	ctx := context.Background()
	seedProject(t, db, "p1", 1, 1, 1)
	ch := emailChannel(t, svc, "p1")
	if _, err := svc.CreateRule(ctx, "p1", RuleInput{
		Trigger: TriggerNewIssue, Enabled: true, Environment: "production", MinLevel: "error",
		ChannelIDs: []string{ch.ID},
	}); err != nil {
		t.Fatalf("rule: %v", err)
	}

	// wrong env → no delivery
	svc.Dispatch(ctx, Event{Trigger: TriggerNewIssue, ProjectID: "p1", IssueID: "i1", Environment: "dev", Level: "error"})
	// below min level → no delivery
	svc.Dispatch(ctx, Event{Trigger: TriggerNewIssue, ProjectID: "p1", IssueID: "i2", Environment: "production", Level: "warning"})
	if deliveryCount(t, db) != 0 {
		t.Fatalf("conditions should reject; got %d deliveries", deliveryCount(t, db))
	}
	// matches both → delivery
	svc.Dispatch(ctx, Event{Trigger: TriggerNewIssue, ProjectID: "p1", IssueID: "i3", Environment: "production", Level: "fatal"})
	if deliveryCount(t, db) != 1 {
		t.Fatalf("matching event should deliver; got %d", deliveryCount(t, db))
	}
}

func TestRateLimit(t *testing.T) {
	svc, db, _, _ := newTestService(t)
	ctx := context.Background()
	seedProject(t, db, "p1", 1, 1, 1)
	ch := emailChannel(t, svc, "p1")
	if _, err := svc.CreateRule(ctx, "p1", RuleInput{
		Trigger: TriggerNewIssue, Enabled: true, RateLimitMinutes: 60, ChannelIDs: []string{ch.ID},
	}); err != nil {
		t.Fatalf("rule: %v", err)
	}
	ev := Event{Trigger: TriggerNewIssue, ProjectID: "p1", IssueID: "i1", DedupKey: "i1", Level: "error"}
	svc.Dispatch(ctx, ev)
	svc.Dispatch(ctx, ev) // within window, same dedup → suppressed
	if deliveryCount(t, db) != 1 {
		t.Fatalf("rate limit should suppress 2nd; got %d", deliveryCount(t, db))
	}
}

func TestWebhookDeliverySignedAndFormats(t *testing.T) {
	svc, db, enq, _ := newTestService(t)
	ctx := context.Background()
	seedProject(t, db, "p1", 1, 1, 1)

	var gotSig string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get("X-Alert-Signature")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(200)
	}))
	defer srv.Close()

	ch, err := svc.CreateChannel(ctx, "p1", ChannelInput{
		Type: ChannelWebhook, Name: "hook", Enabled: true,
		Config: json.RawMessage(`{"url":"` + srv.URL + `","format":"sentry","secret":"shh"}`),
	})
	if err != nil {
		t.Fatalf("channel: %v", err)
	}
	if _, err := svc.CreateRule(ctx, "p1", RuleInput{
		Trigger: TriggerNewIssue, Enabled: true, ChannelIDs: []string{ch.ID},
	}); err != nil {
		t.Fatalf("rule: %v", err)
	}
	svc.Dispatch(ctx, Event{Trigger: TriggerNewIssue, ProjectID: "p1", IssueID: "i1", Title: "boom", Level: "error"})
	if err := svc.HandleDelivery(ctx, enq.last(), 1, 5); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if gotSig == "" {
		t.Error("expected X-Alert-Signature header")
	}
	var payload map[string]any
	if err := json.Unmarshal(gotBody, &payload); err != nil {
		t.Fatalf("body: %v", err)
	}
	if payload["action"] != "created" {
		t.Errorf("sentry payload action = %v, want created", payload["action"])
	}
	if st, _ := deliveryStatus(t, db, lastDeliveryID(t, db)); st != StatusSent {
		t.Errorf("status = %s, want sent", st)
	}
}

func TestWebhookRetryThenFail(t *testing.T) {
	svc, db, enq, _ := newTestService(t)
	ctx := context.Background()
	seedProject(t, db, "p1", 1, 1, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(500)
	}))
	defer srv.Close()
	ch, _ := svc.CreateChannel(ctx, "p1", ChannelInput{
		Type: ChannelWebhook, Name: "hook", Enabled: true,
		Config: json.RawMessage(`{"url":"` + srv.URL + `"}`),
	})
	if _, err := svc.CreateRule(ctx, "p1", RuleInput{
		Trigger: TriggerNewIssue, Enabled: true, ChannelIDs: []string{ch.ID},
	}); err != nil {
		t.Fatalf("rule: %v", err)
	}
	svc.Dispatch(ctx, Event{Trigger: TriggerNewIssue, ProjectID: "p1", IssueID: "i1", Level: "error"})
	id := lastDeliveryID(t, db)

	// Non-final attempt: error returned, stays pending for retry.
	if err := svc.HandleDelivery(ctx, enq.last(), 1, 5); err == nil {
		t.Error("expected error on failing webhook")
	}
	if st, _ := deliveryStatus(t, db, id); st != StatusPending {
		t.Errorf("attempt 1 status = %s, want pending", st)
	}
	// Final attempt: marked failed.
	_ = svc.HandleDelivery(ctx, enq.last(), 5, 5)
	if st, _ := deliveryStatus(t, db, id); st != StatusFailed {
		t.Errorf("attempt 5 status = %s, want failed", st)
	}
}

func TestEnsureDefaults(t *testing.T) {
	svc, db, _, _ := newTestService(t)
	ctx := context.Background()
	seedProject(t, db, "p1", 1, 1, 0) // new-issue alerts on, regression off

	if err := svc.EnsureDefaults(ctx, "p1"); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	chs, _ := svc.ListChannels(ctx, "p1")
	if len(chs) != 1 || chs[0].Type != ChannelEmail {
		t.Fatalf("want 1 email channel, got %+v", chs)
	}
	rules, _ := svc.ListRules(ctx, "p1")
	if len(rules) != 2 {
		t.Fatalf("want 2 seeded rules, got %d", len(rules))
	}
	byTrigger := map[string]bool{}
	for _, r := range rules {
		byTrigger[r.Trigger] = r.Enabled
	}
	if !byTrigger[TriggerNewIssue] || byTrigger[TriggerRegression] {
		t.Errorf("seeded enabled flags wrong: %+v", byTrigger)
	}

	// Idempotent: second call adds nothing.
	if err := svc.EnsureDefaults(ctx, "p1"); err != nil {
		t.Fatalf("ensure 2: %v", err)
	}
	if chs, _ := svc.ListChannels(ctx, "p1"); len(chs) != 1 {
		t.Errorf("re-seed created channels: %d", len(chs))
	}
}

func TestCRUDValidation(t *testing.T) {
	svc, db, _, _ := newTestService(t)
	ctx := context.Background()
	seedProject(t, db, "p1", 1, 1, 1)
	if _, err := svc.CreateChannel(ctx, "p1", ChannelInput{Type: "carrier_pigeon"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad channel type err = %v, want ErrInvalid", err)
	}
	if _, err := svc.CreateRule(ctx, "p1", RuleInput{Trigger: "explode"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad trigger err = %v, want ErrInvalid", err)
	}
}

func TestLocalizedAlertVietnamese(t *testing.T) {
	s := &Service{baseURL: "https://bt.example.com"}
	ev := Event{
		Trigger: TriggerNewIssue, ProjectID: "p1", IssueID: "i1", Title: "boom",
		Environment: "production", Level: "error", ExcType: "KeyError",
	}
	n := s.notification(ev, "Checkout", "vi")
	if n.Heading != "Sự cố mới trong Checkout" {
		t.Errorf("heading = %q, want localized", n.Heading)
	}
	var hasEnvVi bool
	for _, m := range n.Meta {
		if m.Label == "Môi trường" {
			hasEnvVi = true
		}
	}
	if !hasEnvVi {
		t.Errorf("meta labels not localized: %+v", n.Meta)
	}
	if got := subjectFor(ev, "Checkout", "vi"); got != "[Checkout] Sự cố mới: boom" {
		t.Errorf("subject = %q, want localized", got)
	}
}
