package quota

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "quota.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestAllowWithinAndOverLimit(t *testing.T) {
	db := newDB(t)
	s := NewService(db,
		Limits{Per5Min: 3, PerHour: 100, PerMonth: 1000},
		Limits{Per5Min: 100000, PerHour: 100000, PerMonth: 100000},
	)
	clock := time.Date(2026, 6, 24, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	ctx := context.Background()

	for i := 1; i <= 3; i++ {
		d, err := s.Allow(ctx, "p1", 1)
		if err != nil {
			t.Fatalf("allow %d: %v", i, err)
		}
		if !d.Allowed {
			t.Fatalf("event %d should be allowed (limit 3)", i)
		}
	}
	// 4th over the 5min limit.
	d, err := s.Allow(ctx, "p1", 1)
	if err != nil {
		t.Fatalf("allow 4: %v", err)
	}
	if d.Allowed {
		t.Fatal("4th event should be rejected")
	}
	if d.Scope != scopeProject || d.Reason != "quota_exceeded" {
		t.Fatalf("decision = %+v", d)
	}
	if d.RetryAfter <= 0 || d.RetryAfter > 300 {
		t.Fatalf("retry-after = %d, want 1..300", d.RetryAfter)
	}
	if got := d.RateLimitHeader(); got == "" {
		t.Fatal("empty rate-limit header")
	}

	// After the 5min window rolls, allowed again.
	clock = clock.Add(6 * time.Minute)
	d, err = s.Allow(ctx, "p1", 1)
	if err != nil {
		t.Fatalf("allow after roll: %v", err)
	}
	if !d.Allowed {
		t.Fatal("should be allowed after window rollover")
	}
}

func TestAllowGlobalScope(t *testing.T) {
	db := newDB(t)
	s := NewService(db,
		Limits{Per5Min: 100000, PerHour: 100000, PerMonth: 100000}, // project effectively unlimited
		Limits{Per5Min: 2, PerHour: 100, PerMonth: 1000},           // global tight
	)
	clock := time.Date(2026, 6, 24, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	ctx := context.Background()

	// Two different projects share the global budget of 2.
	if d, _ := s.Allow(ctx, "p1", 1); !d.Allowed {
		t.Fatal("p1 #1 should be allowed")
	}
	if d, _ := s.Allow(ctx, "p2", 1); !d.Allowed {
		t.Fatal("p2 #1 should be allowed")
	}
	d, _ := s.Allow(ctx, "p1", 1)
	if d.Allowed {
		t.Fatal("global budget exhausted; should reject")
	}
	if d.Scope != scopeGlobal {
		t.Fatalf("scope = %q, want global", d.Scope)
	}
}

func TestAllowBatchCount(t *testing.T) {
	db := newDB(t)
	s := NewService(db,
		Limits{Per5Min: 5, PerHour: 100, PerMonth: 1000},
		Limits{Per5Min: 100000, PerHour: 100000, PerMonth: 100000},
	)
	s.now = func() time.Time { return time.Date(2026, 6, 24, 10, 0, 0, 0, time.UTC) }
	// A batch of 6 in one call exceeds the 5/5min limit.
	d, err := s.Allow(context.Background(), "p1", 6)
	if err != nil {
		t.Fatalf("allow: %v", err)
	}
	if d.Allowed {
		t.Fatal("batch of 6 over limit 5 should be rejected")
	}
}

func TestProjectUsage(t *testing.T) {
	db := newDB(t)
	s := NewService(db,
		Limits{Per5Min: 1000, PerHour: 1000, PerMonth: 1000},
		Limits{Per5Min: 100000, PerHour: 100000, PerMonth: 100000},
	)
	s.now = func() time.Time { return time.Date(2026, 6, 24, 10, 0, 0, 0, time.UTC) }
	ctx := context.Background()
	for i := 0; i < 7; i++ {
		if _, err := s.Allow(ctx, "p1", 1); err != nil {
			t.Fatalf("allow: %v", err)
		}
	}
	u, err := s.ProjectUsage(ctx, "p1")
	if err != nil {
		t.Fatalf("usage: %v", err)
	}
	if u.Per5Min != 7 || u.PerHour != 7 || u.PerMonth != 7 {
		t.Fatalf("usage = %+v, want 7/7/7", u)
	}
	// An untouched project reports zeroes (no rows).
	u0, err := s.ProjectUsage(ctx, "ghost")
	if err != nil {
		t.Fatalf("usage ghost: %v", err)
	}
	if u0.Per5Min != 0 || u0.PerHour != 0 || u0.PerMonth != 0 {
		t.Fatalf("ghost usage = %+v, want zeroes", u0)
	}
}
