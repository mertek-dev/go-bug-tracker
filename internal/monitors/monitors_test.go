package monitors

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/notify"
	"go-bug-tracker/internal/sentry"
	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newStore(t *testing.T) (*Store, *sql.DB) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "mon.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`INSERT INTO projects (id, project_number, slug, name, created_at) VALUES ('p1', 1, 'p', 'P', 0)`); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	return NewStore(db), db
}

type fakeNotifier struct{ alerts []notify.MonitorAlert }

func (f *fakeNotifier) MonitorAlert(_ context.Context, a notify.MonitorAlert) {
	f.alerts = append(f.alerts, a)
}

func cronConfig(expr string, margin, maxRuntime int) *sentry.MonitorConfig {
	return &sentry.MonitorConfig{
		Schedule:      sentry.ScheduleConfig{Type: "crontab", Value: sentry.FlexStr(expr)},
		CheckinMargin: &margin, MaxRuntime: &maxRuntime,
	}
}

func TestCheckInAutoCreatesMonitor(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 10, 30, 0, 0, time.UTC)

	ci := &sentry.CheckIn{CheckInID: "a", MonitorSlug: "nightly", Status: "ok", MonitorConfig: cronConfig("0 * * * *", 5, 30)}
	if err := s.PersistCheckIn(ctx, "p1", ci, now); err != nil {
		t.Fatalf("PersistCheckIn: %v", err)
	}
	mons, err := s.ListMonitors(ctx, "p1")
	if err != nil || len(mons) != 1 {
		t.Fatalf("ListMonitors = (%d, %v), want 1", len(mons), err)
	}
	m := mons[0]
	if m.Type != TypeCron || m.Status != StatusOK || m.Slug != "nightly" {
		t.Fatalf("monitor = %+v", m)
	}
	if m.ScheduleType != "crontab" || m.Schedule != "0 * * * *" || m.CheckinMargin != 5 || m.MaxRuntime != 30 {
		t.Fatalf("schedule not applied: %+v", m)
	}
	// next expected = 11:00 (next top of hour after 10:30)
	if want := time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC).UnixMilli(); m.NextExpectedAt != want {
		t.Fatalf("next_expected_at = %d, want %d", m.NextExpectedAt, want)
	}
}

func TestCheckInInProgressThenTerminalIdempotent(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	now := time.Now()

	start := &sentry.CheckIn{CheckInID: "run-1", MonitorSlug: "job", Status: "in_progress", MonitorConfig: cronConfig("*/5 * * * *", 1, 10)}
	if err := s.PersistCheckIn(ctx, "p1", start, now); err != nil {
		t.Fatalf("in_progress: %v", err)
	}
	dur := 4.2
	done := &sentry.CheckIn{CheckInID: "run-1", MonitorSlug: "job", Status: "ok", Duration: &dur}
	if err := s.PersistCheckIn(ctx, "p1", done, now.Add(4*time.Second)); err != nil {
		t.Fatalf("ok: %v", err)
	}

	mons, _ := s.ListMonitors(ctx, "p1")
	cis, err := s.ListCheckIns(ctx, mons[0].ID, 50)
	if err != nil {
		t.Fatalf("ListCheckIns: %v", err)
	}
	if len(cis) != 1 {
		t.Fatalf("check-ins = %d, want 1 (in_progress updated in place)", len(cis))
	}
	if cis[0].Status != "ok" || cis[0].DurationMS < 4199 || cis[0].DurationMS > 4201 {
		t.Fatalf("check-in = %+v, want ok ~4200ms", cis[0])
	}
	if mons[0].Status != StatusOK {
		t.Fatalf("monitor status = %q, want ok", mons[0].Status)
	}
}

func TestEvalMissed(t *testing.T) {
	s, db := newStore(t)
	ctx := context.Background()
	now := time.Now()

	ci := &sentry.CheckIn{CheckInID: "a", MonitorSlug: "hourly", Status: "ok", MonitorConfig: cronConfig("0 * * * *", 5, 0)}
	if err := s.PersistCheckIn(ctx, "p1", ci, now); err != nil {
		t.Fatalf("seed check-in: %v", err)
	}
	mons, _ := s.ListMonitors(ctx, "p1")
	// Force the next-expected time into the past (10 min ago) so it's overdue past the 5m margin.
	past := now.Add(-10 * time.Minute).UnixMilli()
	if _, err := db.Exec(`UPDATE monitors SET next_expected_at = ? WHERE id = ?`, past, mons[0].ID); err != nil {
		t.Fatalf("force overdue: %v", err)
	}

	fn := &fakeNotifier{}
	sched := NewScheduler(db, fn, time.Minute, nil)
	if err := sched.evalMissed(ctx, now); err != nil {
		t.Fatalf("evalMissed: %v", err)
	}

	m, _ := s.GetMonitor(ctx, "p1", mons[0].ID)
	if m.Status != StatusMissed {
		t.Fatalf("status = %q, want missed", m.Status)
	}
	if m.NextExpectedAt <= now.UnixMilli() {
		t.Fatalf("next_expected_at not advanced to the future: %d", m.NextExpectedAt)
	}
	cis, _ := s.ListCheckIns(ctx, m.ID, 50)
	hasMissed := false
	for _, ci := range cis {
		if ci.Status == "missed" {
			hasMissed = true
		}
	}
	if !hasMissed {
		t.Fatalf("expected a synthetic missed check-in, got %+v", cis)
	}
	if len(fn.alerts) != 1 || fn.alerts[0].Kind != notify.KindMonitorMissed {
		t.Fatalf("alerts = %+v, want one missed", fn.alerts)
	}

	// A second eval should not re-alert (next_expected is now in the future).
	if err := sched.evalMissed(ctx, now); err != nil {
		t.Fatalf("evalMissed 2: %v", err)
	}
	if len(fn.alerts) != 1 {
		t.Fatalf("re-alerted: %d alerts", len(fn.alerts))
	}
}

func TestEvalTimeout(t *testing.T) {
	s, db := newStore(t)
	ctx := context.Background()
	now := time.Now()

	start := &sentry.CheckIn{CheckInID: "run", MonitorSlug: "long", Status: "in_progress", MonitorConfig: cronConfig("0 * * * *", 1, 10)}
	// started 20 min ago, max_runtime 10 min → timed out.
	if err := s.PersistCheckIn(ctx, "p1", start, now.Add(-20*time.Minute)); err != nil {
		t.Fatalf("seed: %v", err)
	}
	mons, _ := s.ListMonitors(ctx, "p1")
	fn := &fakeNotifier{}
	sched := NewScheduler(db, fn, time.Minute, nil)
	if err := sched.evalTimeouts(ctx, now); err != nil {
		t.Fatalf("evalTimeouts: %v", err)
	}
	m, _ := s.GetMonitor(ctx, "p1", mons[0].ID)
	if m.Status != StatusTimeout {
		t.Fatalf("status = %q, want timeout", m.Status)
	}
	if len(fn.alerts) != 1 || fn.alerts[0].Kind != notify.KindMonitorTimeout {
		t.Fatalf("alerts = %+v, want one timeout", fn.alerts)
	}
}

func TestUptimeTransition(t *testing.T) {
	cases := []struct {
		prev, cur string
		wantKind  string
		wantOK    bool
	}{
		{StatusUnknown, StatusDown, notify.KindUptimeDown, true},
		{StatusUnknown, StatusUp, "", false}, // initial healthy is silent
		{StatusUp, StatusDown, notify.KindUptimeDown, true},
		{StatusDown, StatusUp, notify.KindUptimeUp, true},
		{StatusDown, StatusDown, "", false}, // steady down: no re-alert
		{StatusUp, StatusUp, "", false},
	}
	for _, c := range cases {
		kind, ok := uptimeTransition(c.prev, c.cur)
		if kind != c.wantKind || ok != c.wantOK {
			t.Errorf("uptimeTransition(%q,%q) = (%q,%v), want (%q,%v)", c.prev, c.cur, kind, ok, c.wantKind, c.wantOK)
		}
	}
}

func TestUptimeDaily(t *testing.T) {
	s, db := newStore(t)
	ctx := context.Background()
	m, err := s.CreateMonitor(ctx, "p1", CreateInput{Type: TypeUptime, Name: "API", URL: "https://x.test/h"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	now := time.Now()
	day := int64(86_400_000)
	today := (now.UnixMilli() / day) * day
	ins := func(status string, atMS int64) {
		if _, err := db.Exec(
			`INSERT INTO uptime_results (id, monitor_id, project_id, status, status_code, latency_ms, error, checked_at)
			 VALUES (?, ?, 'p1', ?, 200, 5, '', ?)`, ids.New(), m.ID, status, atMS); err != nil {
			t.Fatalf("insert: %v", err)
		}
		// Mirror the poller: keep the per-day rollup (the read path's source) in sync.
		down := status != StatusUp && status != StatusOK
		if err := bumpUptimeDaily(ctx, db, m.ID, atMS, down); err != nil {
			t.Fatalf("rollup: %v", err)
		}
	}
	// today: 2 up; yesterday: 1 up + 1 down (degraded); 2 days ago: 1 down.
	ins(StatusUp, today+1000)
	ins(StatusUp, today+2000)
	ins(StatusUp, today-day+1000)
	ins(StatusDown, today-day+2000)
	ins(StatusDown, today-2*day+1000)

	buckets, overall, err := s.UptimeDaily(ctx, *m, 90, now)
	if err != nil {
		t.Fatalf("UptimeDaily: %v", err)
	}
	if len(buckets) != 90 {
		t.Fatalf("buckets = %d, want 90", len(buckets))
	}
	if buckets[89].Status != StatusUp {
		t.Errorf("today = %q, want up", buckets[89].Status)
	}
	if buckets[88].Status != "degraded" {
		t.Errorf("yesterday = %q, want degraded", buckets[88].Status)
	}
	if buckets[87].Status != StatusDown {
		t.Errorf("2 days ago = %q, want down", buckets[87].Status)
	}
	if buckets[0].Status != "nodata" {
		t.Errorf("oldest = %q, want nodata", buckets[0].Status)
	}
	// up=3, total=5 → 60%.
	if overall < 59.9 || overall > 60.1 {
		t.Errorf("overall = %.2f, want 60", overall)
	}
}

// TestUptimeDailyReadsRollup proves the uptime status page is served from the
// per-day rollup alone — no raw uptime_results rows are needed (so aggressive
// raw pruning never affects the daily history).
func TestUptimeDailyReadsRollup(t *testing.T) {
	s, db := newStore(t)
	ctx := context.Background()
	m, err := s.CreateMonitor(ctx, "p1", CreateInput{Type: TypeUptime, Name: "API", URL: "https://x.test/h"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	now := time.Now()
	// Populate ONLY the rollup: 3 up + 1 down today → degraded, 75%.
	for i := 0; i < 3; i++ {
		if err := bumpUptimeDaily(ctx, db, m.ID, now.UnixMilli(), false); err != nil {
			t.Fatalf("bump up: %v", err)
		}
	}
	if err := bumpUptimeDaily(ctx, db, m.ID, now.UnixMilli(), true); err != nil {
		t.Fatalf("bump down: %v", err)
	}

	var rawRows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM uptime_results WHERE monitor_id = ?`, m.ID).Scan(&rawRows); err != nil {
		t.Fatalf("count raw: %v", err)
	}
	if rawRows != 0 {
		t.Fatalf("expected no raw rows, got %d", rawRows)
	}

	buckets, overall, err := s.UptimeDaily(ctx, *m, 7, now)
	if err != nil {
		t.Fatalf("UptimeDaily: %v", err)
	}
	if got := buckets[len(buckets)-1].Status; got != "degraded" {
		t.Errorf("today = %q, want degraded (from rollup only)", got)
	}
	if buckets[len(buckets)-1].Total != 4 {
		t.Errorf("today total = %d, want 4", buckets[len(buckets)-1].Total)
	}
	if overall < 74.9 || overall > 75.1 {
		t.Errorf("overall = %.2f, want 75", overall)
	}
}

func TestCreateUptimeMonitor(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()

	if _, err := s.CreateMonitor(ctx, "p1", CreateInput{Type: TypeUptime, Name: "API", URL: "not-a-url"}); err == nil {
		t.Fatal("CreateMonitor(bad url) = nil error, want ErrInvalid")
	}
	m, err := s.CreateMonitor(ctx, "p1", CreateInput{Type: TypeUptime, Name: "API health", URL: "https://api.example.com/health"})
	if err != nil {
		t.Fatalf("CreateMonitor: %v", err)
	}
	if m.Type != TypeUptime || m.Method != "GET" || m.IntervalSeconds != 60 || m.TimeoutMS != 10000 {
		t.Fatalf("defaults not applied: %+v", m)
	}
	if m.Slug != "api-health" {
		t.Fatalf("slug = %q, want api-health", m.Slug)
	}

	// Update + delete round-trip.
	enabled := false
	if _, err := s.UpdateMonitor(ctx, "p1", m.ID, Patch{Enabled: &enabled}); err != nil {
		t.Fatalf("UpdateMonitor: %v", err)
	}
	got, _ := s.GetMonitor(ctx, "p1", m.ID)
	if got.Enabled {
		t.Fatal("monitor still enabled after disable")
	}
	if err := s.DeleteMonitor(ctx, "p1", m.ID); err != nil {
		t.Fatalf("DeleteMonitor: %v", err)
	}
	if _, err := s.GetMonitor(ctx, "p1", m.ID); err == nil {
		t.Fatal("monitor still present after delete")
	}
}
