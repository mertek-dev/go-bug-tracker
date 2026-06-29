package issues

import (
	"context"
	"testing"
	"time"
)

func TestDerivePriority(t *testing.T) {
	cases := []struct {
		name      string
		level     string
		events    int64
		users     int64
		substatus string
		want      string
	}{
		{"escalating always high", "info", 0, 0, SubstatusEscalating, PriorityHigh},
		{"regressed always high", "info", 0, 0, SubstatusRegressed, PriorityHigh},
		{"fatal floored high", "fatal", 0, 0, SubstatusOngoing, PriorityHigh},
		{"error floored medium", "error", 0, 0, SubstatusOngoing, PriorityMedium},
		{"info quiet → low", "info", 0, 0, SubstatusOngoing, PriorityLow},
		{"high volume → high", "info", 600, 0, SubstatusOngoing, PriorityHigh},
		{"many users → high", "info", 0, 100, SubstatusOngoing, PriorityHigh},
		{"medium volume → medium", "info", 60, 0, SubstatusOngoing, PriorityMedium},
		{"few users → medium", "info", 0, 6, SubstatusOngoing, PriorityMedium},
	}
	for _, c := range cases {
		if got := DerivePriority(c.level, c.events, c.users, c.substatus); got != c.want {
			t.Errorf("%s: DerivePriority(%q,%d,%d,%q) = %q, want %q",
				c.name, c.level, c.events, c.users, c.substatus, got, c.want)
		}
	}
}

func TestSweeperAutoDerivesPriority(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	now := time.Now()
	hour := (now.UnixMilli() / 3_600_000) * 3_600_000

	for i := int64(1); i <= 5; i++ {
		seedIssue(t, db, i, StatusUnresolved, now.UnixMilli())
	}
	list, _, _ := repo.List(ctx, testProject, ListFilter{Sort: SortFirstSeen})
	by := map[int64]string{}
	for _, it := range list {
		by[it.ShortID] = it.ID
	}

	// 1: error + big volume → high. 2: error + quiet → medium (floor).
	// 3: info + quiet → low. 4: locked low + big volume → stays low.
	// 5: escalating → high regardless.
	mustExec(t, db, `UPDATE issues SET level='error', priority='medium' WHERE id=?`, by[1])
	seedBucket(t, db, by[1], hour, 600)
	mustExec(t, db, `UPDATE issues SET level='error', priority='high' WHERE id=?`, by[2])
	mustExec(t, db, `UPDATE issues SET level='info', priority='high' WHERE id=?`, by[3])
	mustExec(t, db, `UPDATE issues SET level='info', priority='low', priority_locked=1 WHERE id=?`, by[4])
	seedBucket(t, db, by[4], hour, 600)
	mustExec(t, db, `UPDATE issues SET level='info', priority='low', substatus='escalating' WHERE id=?`, by[5])

	sw := NewSweeper(db, time.Minute, nil)
	if err := sw.Tick(ctx, now); err != nil {
		t.Fatalf("Tick: %v", err)
	}

	want := map[int64]string{1: PriorityHigh, 2: PriorityMedium, 3: PriorityLow, 4: PriorityLow, 5: PriorityHigh}
	for short, w := range want {
		got, _ := repo.Get(ctx, by[short])
		if got.Priority != w {
			t.Errorf("issue %d priority = %q, want %q", short, got.Priority, w)
		}
	}
}

func TestSetPriorityLocks(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	now := time.Now()
	hour := (now.UnixMilli() / 3_600_000) * 3_600_000
	seedIssue(t, db, 1, StatusUnresolved, now.UnixMilli())
	id := firstIssueID(t, repo)
	mustExec(t, db, `UPDATE issues SET level='error' WHERE id=?`, id)
	seedBucket(t, db, id, hour, 600) // big volume would auto-derive high

	// User pins it low → locked → the deriver must not raise it.
	if err := repo.SetPriority(ctx, id, PriorityLow); err != nil {
		t.Fatalf("SetPriority: %v", err)
	}
	if got := scanInt(t, db, `SELECT priority_locked FROM issues WHERE id=?`, id); got != 1 {
		t.Fatal("expected priority_locked=1 after manual set")
	}
	sw := NewSweeper(db, time.Minute, nil)
	if err := sw.Tick(ctx, now); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if got, _ := repo.Get(ctx, id); got.Priority != PriorityLow {
		t.Errorf("locked priority = %q, want low (deriver must skip locked)", got.Priority)
	}
}
