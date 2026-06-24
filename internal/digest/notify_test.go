package digest

import (
	"context"
	"testing"

	"go-bug-tracker/internal/notify"
)

type recNotifier struct{ alerts []notify.Alert }

func (r *recNotifier) IssueAlert(_ context.Context, a notify.Alert) { r.alerts = append(r.alerts, a) }

func rawEvent(eventID string) string {
	return `{"event_id":"` + eventID + `","transaction":"GET /x",` +
		`"exception":{"values":[{"type":"TypeError","value":"boom"}]}}`
}

func handle(t *testing.T, s *Store, pid, raw string) {
	t.Helper()
	payload, err := EncodeJob(pid, raw)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if err := s.HandleJob(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
}

func TestHandleJobNotifiesOnCreateAndRegression(t *testing.T) {
	s, db, pid := setup(t)
	rn := &recNotifier{}
	s.SetNotifier(rn)

	// New issue → one "new" alert.
	handle(t, s, pid, rawEvent("a1"))
	if len(rn.alerts) != 1 || rn.alerts[0].Kind != notify.KindNew {
		t.Fatalf("after create: %+v", rn.alerts)
	}
	if rn.alerts[0].Title != "TypeError: boom" {
		t.Fatalf("title = %q", rn.alerts[0].Title)
	}

	// Same grouping, new event → reuse, NOT a new alert.
	handle(t, s, pid, rawEvent("a2"))
	if len(rn.alerts) != 1 {
		t.Fatalf("reuse should not alert, got %d", len(rn.alerts))
	}

	// Duplicate event id → idempotent no-op, no alert.
	handle(t, s, pid, rawEvent("a2"))
	if len(rn.alerts) != 1 {
		t.Fatalf("duplicate should not alert, got %d", len(rn.alerts))
	}

	// Resolve the issue, then a fresh event reopens it → regression alert.
	if _, err := db.Exec(`UPDATE issues SET status = 'resolved'`); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	handle(t, s, pid, rawEvent("a3"))
	if len(rn.alerts) != 2 || rn.alerts[1].Kind != notify.KindRegression {
		t.Fatalf("after regression: %+v", rn.alerts)
	}
}

func TestHandleJobNoNotifierIsFine(t *testing.T) {
	s, _, pid := setup(t)
	handle(t, s, pid, rawEvent("b1")) // must not panic without a notifier
}
