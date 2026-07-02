package dashboards

import (
	"context"
	"database/sql"
	"math"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

// fixed reference epoch (ms) so windows are deterministic.
const refMS = int64(1_700_000_000_000)

func newStore(t *testing.T) (*Store, *sql.DB) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "dash.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewStore(db), db
}

func exec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

func seedProject(t *testing.T, db *sql.DB, id string, num int64) {
	exec(t, db, `INSERT INTO projects (id, project_number, slug, name, created_at) VALUES (?,?,?,?,?)`,
		id, num, id, id, refMS)
}

func seedProjBucket(t *testing.T, db *sql.DB, proj string, tsMS, count int64) {
	exec(t, db, `INSERT INTO event_buckets (scope, scope_id, bucket_ts, count) VALUES ('project',?,?,?)`,
		proj, tsMS, count)
}

func seedIssueBucket(t *testing.T, db *sql.DB, issueID string, tsMS, count int64) {
	exec(t, db, `INSERT INTO event_buckets (scope, scope_id, bucket_ts, count) VALUES ('issue',?,?,?)`,
		issueID, tsMS, count)
}

func seedIssue(t *testing.T, db *sql.DB, id, proj string, short int64, status string, firstSeen, lastSeen int64) {
	exec(t, db, `INSERT INTO issues (id, project_id, short_id, calculated_type, calculated_value, level, status, first_seen, last_seen, created_at)
		VALUES (?,?,?,'TypeError','boom','error',?,?,?,?)`,
		id, proj, short, status, firstSeen, lastSeen, firstSeen)
}

// session_aggregates.bucket_ts is epoch SECONDS.
func seedSessions(t *testing.T, db *sql.DB, proj, rel string, tsSec, sessions, crashed int64) {
	exec(t, db, `INSERT INTO session_aggregates (project_id, release, environment, bucket_ts, sessions, sessions_crashed)
		VALUES (?,?,'prod',?,?,?)`, proj, rel, tsSec, sessions, crashed)
}

func seedTxn(t *testing.T, db *sql.DB, id, proj, name string, startMS, dur float64) {
	exec(t, db, `INSERT INTO transactions (id, event_id, project_id, trace_id, span_id, txn, op, start_ms, end_ms, duration_ms, received_at)
		VALUES (?,?,?,?,?,?,'http.server',?,?,?,?)`,
		id, id, proj, "tr-"+id, "sp-"+id, name, startMS, startMS+dur, dur, int64(startMS))
}

func seedUptime(t *testing.T, db *sql.DB, id, proj, status string, checkedMS int64) {
	exec(t, db, `INSERT INTO uptime_results (id, monitor_id, project_id, status, checked_at) VALUES (?, 'm1', ?, ?, ?)`,
		id, proj, status, checkedMS)
}

func approx(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestProjectOverview(t *testing.T) {
	st, db := newStore(t)
	ctx := context.Background()
	until := refMS
	since := until - 14*dayMS
	step := dayMS

	seedProject(t, db, "p1", 1)

	// Project event volume: 30 + 20 in-window, plus out-of-window noise.
	seedProjBucket(t, db, "p1", since+dayMS, 30)
	seedProjBucket(t, db, "p1", since+2*dayMS, 20)
	seedProjBucket(t, db, "p1", since-dayMS, 999) // before window
	seedProjBucket(t, db, "p1", until+dayMS, 999) // after window

	// Issues: i1 new+unresolved, i2 old+unresolved, i3 resolved.
	seedIssue(t, db, "i1", "p1", 1, "unresolved", since+dayMS, since+2*dayMS)
	seedIssue(t, db, "i2", "p1", 2, "unresolved", since-5*dayMS, since+dayMS)
	seedIssue(t, db, "i3", "p1", 3, "resolved", since-5*dayMS, since+dayMS)
	seedIssueBucket(t, db, "i1", since+dayMS, 50)
	seedIssueBucket(t, db, "i2", since+dayMS, 10)

	// Sessions: 100 total / 5 crashed in window → 95% crash-free.
	seedSessions(t, db, "p1", "1.0", (since+dayMS)/1000, 100, 5)
	seedSessions(t, db, "p1", "1.0", (since-5*dayMS)/1000, 999, 999) // before window

	// Transactions: durations 100/200/300 → p95 ≈ 290, all one name.
	seedTxn(t, db, "t1", "p1", "GET /x", float64(since+dayMS), 100)
	seedTxn(t, db, "t2", "p1", "GET /x", float64(since+dayMS), 200)
	seedTxn(t, db, "t3", "p1", "GET /x", float64(since+dayMS), 300)

	// Uptime: 8 up, 2 down, 1 in-flight (ignored) → 80%.
	for i := 0; i < 8; i++ {
		seedUptime(t, db, "u-up-"+string(rune('a'+i)), "p1", "up", since+dayMS)
	}
	seedUptime(t, db, "u-d1", "p1", "down", since+dayMS)
	seedUptime(t, db, "u-d2", "p1", "down", since+dayMS)
	seedUptime(t, db, "u-ip", "p1", "in_progress", since+dayMS)

	o, err := st.Overview(ctx, "p1", since, until, step)
	if err != nil {
		t.Fatalf("overview: %v", err)
	}

	if o.Summary.Events != 50 {
		t.Errorf("Events = %d, want 50", o.Summary.Events)
	}
	if o.Summary.NewIssues != 1 {
		t.Errorf("NewIssues = %d, want 1", o.Summary.NewIssues)
	}
	if o.Summary.UnresolvedIssues != 2 {
		t.Errorf("UnresolvedIssues = %d, want 2", o.Summary.UnresolvedIssues)
	}
	if o.Summary.Sessions != 100 || !approx(o.Summary.CrashFreeSessions, 95) {
		t.Errorf("sessions=%d crashFree=%.2f, want 100 / 95", o.Summary.Sessions, o.Summary.CrashFreeSessions)
	}
	if o.Summary.Transactions != 3 || !approx(o.Summary.P95Ms, 290) {
		t.Errorf("txns=%d p95=%.2f, want 3 / 290", o.Summary.Transactions, o.Summary.P95Ms)
	}
	if !approx(o.Summary.UptimePct, 80) {
		t.Errorf("UptimePct = %.2f, want 80", o.Summary.UptimePct)
	}

	// Volume series: dense daily slots, total == Events.
	var volTotal int64
	for _, s := range o.Volume {
		volTotal += s.Count
	}
	if volTotal != 50 {
		t.Errorf("volume total = %d, want 50", volTotal)
	}
	if len(o.Volume) < 13 || len(o.Volume) > 15 {
		t.Errorf("volume slots = %d, want ~14", len(o.Volume))
	}

	// Crash-free series has a 95% point.
	found := false
	for _, cp := range o.CrashFree {
		if cp.Sessions == 100 && approx(cp.Pct, 95) {
			found = true
		}
	}
	if !found {
		t.Errorf("crash-free series missing the 95%% bucket: %+v", o.CrashFree)
	}

	// Top issues ordered by window volume: i1 (50) before i2 (10).
	if len(o.TopIssues) < 2 || o.TopIssues[0].ID != "i1" || o.TopIssues[0].Count != 50 {
		t.Fatalf("top issues = %+v, want i1=50 first", o.TopIssues)
	}
	if o.TopIssues[1].ID != "i2" {
		t.Errorf("second top issue = %s, want i2", o.TopIssues[1].ID)
	}

	// Top transactions: one name, p95 290, count 3.
	if len(o.TopTxns) != 1 || o.TopTxns[0].Transaction != "GET /x" ||
		o.TopTxns[0].Count != 3 || !approx(o.TopTxns[0].P95, 290) {
		t.Fatalf("top txns = %+v", o.TopTxns)
	}

	// Project view carries no per-project breakdown.
	if o.Projects != nil {
		t.Errorf("project view should not populate Projects: %+v", o.Projects)
	}
}

func TestGlobalOverviewAggregatesAndNoDataSentinels(t *testing.T) {
	st, db := newStore(t)
	ctx := context.Background()
	until := refMS
	since := until - 14*dayMS
	step := dayMS

	seedProject(t, db, "p1", 1)
	seedProject(t, db, "p2", 2)

	seedProjBucket(t, db, "p1", since+dayMS, 30)
	seedProjBucket(t, db, "p2", since+dayMS, 12)

	// p1 has sessions; p2 has none → p2 crash-free is the -1 sentinel.
	seedSessions(t, db, "p1", "1.0", (since+dayMS)/1000, 50, 0)

	o, err := st.Overview(ctx, "", since, until, step)
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	if o.Summary.Events != 42 {
		t.Errorf("global Events = %d, want 42", o.Summary.Events)
	}
	if len(o.Projects) != 2 {
		t.Fatalf("Projects breakdown = %d rows, want 2", len(o.Projects))
	}
	byID := map[string]ProjectSummary{}
	for _, p := range o.Projects {
		byID[p.ProjectID] = p
	}
	if byID["p1"].Events != 30 || !approx(byID["p1"].CrashFreeSessions, 100) {
		t.Errorf("p1 = %+v, want events 30 crashFree 100", byID["p1"])
	}
	if byID["p2"].Events != 12 || byID["p2"].CrashFreeSessions != -1 {
		t.Errorf("p2 = %+v, want events 12 crashFree -1 (no data)", byID["p2"])
	}
	// No uptime checks anywhere → uptime sentinel.
	if o.Summary.UptimePct != -1 {
		t.Errorf("global UptimePct = %.2f, want -1 (no data)", o.Summary.UptimePct)
	}
}

func TestOverviewEmptyWindow(t *testing.T) {
	st, db := newStore(t)
	seedProject(t, db, "p1", 1)
	o, err := st.Overview(context.Background(), "p1", refMS-dayMS, refMS, hourMS)
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	if o.Summary.Events != 0 || o.Summary.CrashFreeSessions != -1 || o.Summary.UptimePct != -1 {
		t.Errorf("empty summary = %+v", o.Summary)
	}
	// Dense hourly series even with no data (24h window → ~24 slots, all zero;
	// one extra leading bucket when the window edge isn't hour-aligned).
	if len(o.Volume) < 24 || len(o.Volume) > 25 {
		t.Errorf("volume slots = %d, want 24-25", len(o.Volume))
	}
	if len(o.TopIssues) != 0 || len(o.TopTxns) != 0 {
		t.Errorf("expected empty top lists, got issues=%d txns=%d", len(o.TopIssues), len(o.TopTxns))
	}
}

func TestIssueBreakdown(t *testing.T) {
	s, db := newStore(t)
	seedProject(t, db, "p1", 1)
	var short int64
	ins := func(id, status, substatus string, lastSeen int64) {
		short++
		exec(t, db, `INSERT INTO issues (id, project_id, short_id, calculated_type, calculated_value, level, status, substatus, first_seen, last_seen, created_at)
			VALUES (?,?,?,'E','v','error',?,?,?,?,?)`, id, "p1", short, status, substatus, lastSeen, lastSeen, lastSeen)
	}
	const since, until = int64(1000), int64(2000)
	ins("i1", "unresolved", "new", 1200)
	ins("i2", "unresolved", "new", 1500)
	ins("i3", "unresolved", "ongoing", 1600)
	ins("i4", "resolved", "", 1700)
	ins("i5", "ignored", "archived_forever", 1800)
	ins("i6", "unresolved", "new", 500) // before window → excluded
	ins("i7", "resolved", "", 2500)     // after window → excluded

	b, err := s.IssueBreakdown(context.Background(), "p1", since, until)
	if err != nil {
		t.Fatalf("IssueBreakdown: %v", err)
	}
	if b.New != 2 || b.Ongoing != 1 || b.Resolved != 1 || b.Ignored != 1 || b.Total != 5 {
		t.Fatalf("breakdown = %+v; want New=2 Ongoing=1 Resolved=1 Ignored=1 Total=5", b)
	}
}
