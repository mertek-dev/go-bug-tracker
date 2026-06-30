package flags

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	db, err := sqlite.Open("file:" + filepath.Join(t.TempDir(), "f.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewStore(db)
}

func evt(flag string, result string) []byte {
	return []byte(fmt.Sprintf(`{"contexts":{"flags":{"values":[{"flag":%q,"result":%s}]}}}`, flag, result))
}

func TestFlagChangeDerivation(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	const proj = "proj"

	must := func(ms int64, flag, result string) {
		t.Helper()
		if err := s.ObserveEvent(ctx, proj, ms, evt(flag, result)); err != nil {
			t.Fatalf("observe: %v", err)
		}
	}

	must(1000, "checkout", "true")  // baseline (no change)
	must(2000, "checkout", "true")  // same → no change
	must(3000, "checkout", "false") // flip true→false (change @3000)
	must(2500, "checkout", "true")  // out-of-order older → ignored

	// A change around firstSeen=3000 is a suspect.
	sus, err := s.SuspectChanges(ctx, proj, 3000)
	if err != nil {
		t.Fatalf("suspect: %v", err)
	}
	if len(sus) != 1 {
		t.Fatalf("suspects = %d, want 1", len(sus))
	}
	if sus[0].Flag != "checkout" || sus[0].OldResult != "true" || sus[0].NewResult != "false" {
		t.Fatalf("change = %+v, want checkout true→false", sus[0])
	}

	// A change far before first_seen is outside the window.
	far, _ := s.SuspectChanges(ctx, proj, 3000+48*60*60*1000)
	if len(far) != 0 {
		t.Fatalf("expected no suspects outside the window, got %d", len(far))
	}

	// First observation alone never records a change.
	must(5000, "new-flag", "true")
	all, _ := s.SuspectChanges(ctx, proj, 5000)
	for _, c := range all {
		if c.Flag == "new-flag" {
			t.Fatal("first observation should not be a change")
		}
	}
}
