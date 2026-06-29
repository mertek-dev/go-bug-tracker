package participants

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func setup(t *testing.T) (*Service, string, []string) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "p.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	pid := ids.New()
	if _, err := db.Exec(`INSERT INTO projects (id, project_number, slug, name, created_at) VALUES (?, 1, 'p', 'P', 0)`, pid); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	issueID := ids.New()
	if _, err := db.Exec(
		`INSERT INTO issues (id, project_id, short_id, status, first_seen, last_seen, created_at) VALUES (?, ?, 1, 'unresolved', 0, 0, 0)`,
		issueID, pid); err != nil {
		t.Fatalf("seed issue: %v", err)
	}
	var uids []string
	for i, name := range []string{"Alice", "Bob", "Carol"} {
		uid := ids.New()
		if _, err := db.Exec(
			`INSERT INTO users (id, email, password_hash, display_name, role, is_active, created_at) VALUES (?, ?, 'h', ?, 'member', 1, ?)`,
			uid, name+"@x.com", name, int64(i)); err != nil {
			t.Fatalf("seed user: %v", err)
		}
		uids = append(uids, uid)
	}
	return NewService(db), issueID, uids
}

func TestSeenAndViewers(t *testing.T) {
	svc, issue, u := setup(t)
	ctx := context.Background()
	base := time.Unix(1_700_000_000, 0)
	svc.now = func() time.Time { return base }
	if err := svc.Seen(ctx, issue, u[0]); err != nil {
		t.Fatalf("seen: %v", err)
	}
	svc.now = func() time.Time { return base.Add(time.Minute) }
	if err := svc.Seen(ctx, issue, u[1]); err != nil {
		t.Fatalf("seen: %v", err)
	}
	// Alice views again later → moves to the front, no duplicate row.
	svc.now = func() time.Time { return base.Add(2 * time.Minute) }
	if err := svc.Seen(ctx, issue, u[0]); err != nil {
		t.Fatalf("seen: %v", err)
	}
	vs, err := svc.Viewers(ctx, issue)
	if err != nil {
		t.Fatalf("viewers: %v", err)
	}
	if len(vs) != 2 {
		t.Fatalf("viewers = %d, want 2 (no dup)", len(vs))
	}
	if vs[0].UserID != u[0] || vs[1].UserID != u[1] {
		t.Errorf("viewer order = %s,%s; want Alice then Bob (most-recent first)", vs[0].DisplayName, vs[1].DisplayName)
	}
}

func TestSubscribeReasonsAndManual(t *testing.T) {
	svc, issue, u := setup(t)
	ctx := context.Background()

	// First reason wins; a second auto-subscribe doesn't change it.
	if err := svc.Subscribe(ctx, issue, u[0], ReasonAssigned); err != nil {
		t.Fatal(err)
	}
	if err := svc.Subscribe(ctx, issue, u[0], ReasonCommented); err != nil {
		t.Fatal(err)
	}
	// Explicit unsubscribe must survive a later implicit subscribe.
	if err := svc.SetSubscribed(ctx, issue, u[1], false); err != nil {
		t.Fatal(err)
	}
	if err := svc.Subscribe(ctx, issue, u[1], ReasonMentioned); err != nil {
		t.Fatal(err)
	}
	// u[2] mentioned.
	if err := svc.Subscribe(ctx, issue, u[2], ReasonMentioned); err != nil {
		t.Fatal(err)
	}

	parts, err := svc.Participants(ctx, issue)
	if err != nil {
		t.Fatalf("participants: %v", err)
	}
	got := map[string]string{}
	for _, p := range parts {
		got[p.UserID] = p.Reason
	}
	if got[u[0]] != ReasonAssigned {
		t.Errorf("u0 reason = %q, want assigned (first wins)", got[u[0]])
	}
	if _, ok := got[u[1]]; ok {
		t.Error("u1 should be unsubscribed (explicit unsubscribe survives mention)")
	}
	if got[u[2]] != ReasonMentioned {
		t.Errorf("u2 reason = %q, want mentioned", got[u[2]])
	}

	sub, exists, _ := svc.Subscribed(ctx, issue, u[1])
	if !exists || sub {
		t.Errorf("u1 subscribed=(%v,exists=%v), want (false,true)", sub, exists)
	}
	sub, exists, _ = svc.Subscribed(ctx, issue, u[0])
	if !exists || !sub {
		t.Errorf("u0 subscribed=(%v,exists=%v), want (true,true)", sub, exists)
	}
	// Re-subscribe u1 manually.
	if err := svc.SetSubscribed(ctx, issue, u[1], true); err != nil {
		t.Fatal(err)
	}
	if sub, _, _ := svc.Subscribed(ctx, issue, u[1]); !sub {
		t.Error("u1 should be subscribed after manual re-subscribe")
	}
}

func TestParseMentions(t *testing.T) {
	cases := []struct {
		body string
		want []string
	}{
		{"hey @alice can you look", []string{"alice"}},
		{"cc @bob@x.com and @Carol", []string{"bob@x.com", "carol"}},
		{"no mentions here", nil},
		{"dup @alice @alice", []string{"alice"}},
		{"email user@example.com not a mention", []string{"example.com"}},
		{"trailing @dave.", []string{"dave"}},
	}
	for _, c := range cases {
		if got := ParseMentions(c.body); !reflect.DeepEqual(got, c.want) {
			t.Errorf("ParseMentions(%q) = %v, want %v", c.body, got, c.want)
		}
	}
}
