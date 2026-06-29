package issues

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"go-bug-tracker/internal/notify"
)

func scanInt(t *testing.T, db *sql.DB, q string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", q, err)
	}
	return n
}

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

func TestArchiveForecastsEscalationThreshold(t *testing.T) {
	repo, db := newRepo(t)
	seedIssue(t, db, 1, StatusUnresolved, 100)
	id := firstIssueID(t, repo)
	// Recent peak hourly rate of 5 → threshold = max(5*2, floor) = 10.
	seedBucket(t, db, id, 10*3_600_000, 5)
	svc := NewService(repo)

	got, err := svc.Archive(context.Background(), id, "u1", ArchiveOpts{})
	if err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if got.Status != StatusIgnored || got.Substatus != SubstatusArchivedUntilEscalating {
		t.Fatalf("status/substatus = %q/%q, want ignored/archived_until_escalating", got.Status, got.Substatus)
	}
	if th := scanInt(t, db, `SELECT escalation_threshold FROM issues WHERE id=?`, id); th != 10 {
		t.Errorf("escalation_threshold = %d, want 10 (max(2*peak, floor))", th)
	}
}

func TestArchiveUntilCountTargetsRelativeToNow(t *testing.T) {
	repo, db := newRepo(t)
	seedIssue(t, db, 1, StatusUnresolved, 100)
	id := firstIssueID(t, repo)
	if _, err := db.Exec(`UPDATE issues SET times_seen = 12 WHERE id=?`, id); err != nil {
		t.Fatalf("set times_seen: %v", err)
	}
	svc := NewService(repo)

	n := int64(5)
	got, err := svc.Archive(context.Background(), id, "u1", ArchiveOpts{UntilCount: &n})
	if err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if got.Substatus != SubstatusArchivedUntilConditionMet {
		t.Fatalf("substatus = %q, want archived_until_condition_met", got.Substatus)
	}
	if got.ArchiveUntilCount != 17 { // 12 seen + 5 more
		t.Errorf("archive_until_count = %d, want 17", got.ArchiveUntilCount)
	}
}

func TestArchiveForeverAndMarkReviewed(t *testing.T) {
	repo, db := newRepo(t)
	seedIssue(t, db, 1, StatusUnresolved, 100)
	id := firstIssueID(t, repo)
	svc := NewService(repo)

	got, err := svc.Archive(context.Background(), id, "u1", ArchiveOpts{Forever: true})
	if err != nil || got.Substatus != SubstatusArchivedForever {
		t.Fatalf("archive forever = (%+v, %v)", got, err)
	}

	// Resolve clears the substatus; review matures new → ongoing.
	res, _ := svc.Resolve(context.Background(), id, "u1")
	if res.Status != StatusResolved || res.Substatus != "" {
		t.Fatalf("resolved substatus = %q, want empty", res.Substatus)
	}
	if _, err := db.Exec(`UPDATE issues SET status='unresolved', substatus='new' WHERE id=?`, id); err != nil {
		t.Fatalf("reset: %v", err)
	}
	rev, err := svc.MarkReviewed(context.Background(), id)
	if err != nil || rev.Substatus != SubstatusOngoing {
		t.Fatalf("review = (%+v, %v), want ongoing", rev, err)
	}
}

// capture records IssueAlerts the sweeper fires.
type capture struct{ alerts []notify.Alert }

func (c *capture) IssueAlert(_ context.Context, a notify.Alert) { c.alerts = append(c.alerts, a) }

func TestSweeperUnarchivesAndAges(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	now := time.Now()

	// Issue 1: archived until a time that has already passed → should reopen.
	seedIssue(t, db, 1, StatusUnresolved, now.UnixMilli())
	// Issue 2: still archived to a future time → stays archived.
	seedIssue(t, db, 2, StatusUnresolved, now.UnixMilli())
	// Issue 3: a "new" issue older than the new-window → matures to ongoing.
	seedIssue(t, db, 3, StatusUnresolved, now.UnixMilli())
	// Issue 4: a "new" issue seen just now → stays new.
	seedIssue(t, db, 4, StatusUnresolved, now.UnixMilli())

	list, _, _ := repo.List(ctx, testProject, ListFilter{Sort: SortFirstSeen})
	byShort := map[int64]string{}
	for _, i := range list {
		byShort[i.ShortID] = i.ID
	}
	past := now.Add(-time.Minute).UnixMilli()
	future := now.Add(time.Hour).UnixMilli()
	oldFirst := now.Add(-8 * 24 * time.Hour).UnixMilli()

	mustExec(t, db, `UPDATE issues SET status='ignored', is_muted=1, substatus='archived_until_condition_met', mute_until=? WHERE id=?`, past, byShort[1])
	mustExec(t, db, `UPDATE issues SET status='ignored', is_muted=1, substatus='archived_until_condition_met', mute_until=? WHERE id=?`, future, byShort[2])
	mustExec(t, db, `UPDATE issues SET substatus='new', first_seen=? WHERE id=?`, oldFirst, byShort[3])
	mustExec(t, db, `UPDATE issues SET substatus='new', first_seen=? WHERE id=?`, now.UnixMilli(), byShort[4])

	cap := &capture{}
	sw := NewSweeper(db, time.Minute, nil)
	sw.SetNotifier(cap)
	if err := sw.Tick(ctx, now); err != nil {
		t.Fatalf("Tick: %v", err)
	}

	check := func(short int64, wantStatus, wantSub string) {
		i, _ := repo.Get(ctx, byShort[short])
		if i.Status != wantStatus || i.Substatus != wantSub {
			t.Errorf("issue %d = %s/%s, want %s/%s", short, i.Status, i.Substatus, wantStatus, wantSub)
		}
	}
	check(1, StatusUnresolved, SubstatusOngoing)                // time passed → reopened
	check(2, StatusIgnored, SubstatusArchivedUntilConditionMet) // future → untouched
	check(3, StatusUnresolved, SubstatusOngoing)                // aged out of new
	check(4, StatusUnresolved, SubstatusNew)                    // still new

	if len(cap.alerts) != 1 || cap.alerts[0].Kind != notify.KindUnmute || cap.alerts[0].ShortID != 1 {
		t.Fatalf("alerts = %+v, want one unmute alert for issue 1", cap.alerts)
	}
	if got := scanInt(t, db, `SELECT COUNT(*) FROM turning_points WHERE kind='ongoing'`); got != 1 {
		t.Errorf("ongoing turning points = %d, want 1", got)
	}
}
