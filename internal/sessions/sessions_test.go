package sessions

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newRecorder(t *testing.T) (*Recorder, *sql.DB) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "sess.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewRecorder(db), db
}

// agg sums the rollup for one release across all buckets.
func agg(t *testing.T, db *sql.DB, release string) (total, crashed, errored, abnormal int64) {
	t.Helper()
	err := db.QueryRow(
		`SELECT COALESCE(SUM(sessions),0), COALESCE(SUM(sessions_crashed),0),
		        COALESCE(SUM(sessions_errored),0), COALESCE(SUM(sessions_abnormal),0)
		 FROM session_aggregates WHERE project_id='p1' AND release=?`, release).
		Scan(&total, &crashed, &errored, &abnormal)
	if err != nil {
		t.Fatalf("agg: %v", err)
	}
	return
}

func TestRecordSession_LifecycleCounts(t *testing.T) {
	r, db := newRecorder(t)
	ctx := context.Background()
	rel := `{"attrs":{"release":"web@1.0.0","environment":"prod"},`

	// A healthy session: init(ok) then a clean exit (no errors).
	mustRecord(t, r, ctx, rel+`"init":true,"status":"ok","started":"2026-06-25T10:00:00Z"}`)
	mustRecord(t, r, ctx, rel+`"init":false,"status":"exited","errors":0,"started":"2026-06-25T10:00:00Z"}`)
	// A crashed session: init then crash.
	mustRecord(t, r, ctx, rel+`"init":true,"status":"ok","started":"2026-06-25T10:00:00Z"}`)
	mustRecord(t, r, ctx, rel+`"init":false,"status":"crashed","started":"2026-06-25T10:00:00Z"}`)
	// An errored-but-exited session (errors>0 on a clean exit).
	mustRecord(t, r, ctx, rel+`"init":true,"status":"ok","started":"2026-06-25T10:00:00Z"}`)
	mustRecord(t, r, ctx, rel+`"init":false,"status":"exited","errors":2,"started":"2026-06-25T10:00:00Z"}`)
	// A repeated "ok" heartbeat must NOT add a session or a bad outcome.
	mustRecord(t, r, ctx, rel+`"init":false,"status":"ok","started":"2026-06-25T10:00:00Z"}`)

	total, crashed, errored, abnormal := agg(t, db, "web@1.0.0")
	if total != 3 {
		t.Fatalf("total = %d, want 3", total)
	}
	if crashed != 1 || errored != 1 || abnormal != 0 {
		t.Fatalf("crashed/errored/abnormal = %d/%d/%d, want 1/1/0", crashed, errored, abnormal)
	}
}

func TestRecordSession_NoReleaseDropped(t *testing.T) {
	r, db := newRecorder(t)
	mustRecord(t, r, context.Background(), `{"init":true,"status":"ok","attrs":{"environment":"prod"}}`)
	total, _, _, _ := agg(t, db, "")
	if total != 0 {
		t.Fatalf("a session without a release should be dropped, got total=%d", total)
	}
}

func TestRecordSessions_Aggregated(t *testing.T) {
	r, db := newRecorder(t)
	ctx := context.Background()
	payload := `{"attrs":{"release":"web@2.0.0","environment":"prod"},
		"aggregates":[
			{"started":"2026-06-25T10:00:00Z","exited":10,"errored":3,"crashed":2,"abnormal":1},
			{"started":"2026-06-25T11:00:00Z","exited":5,"crashed":1}
		]}`
	if err := r.RecordSessions(ctx, "p1", []byte(payload)); err != nil {
		t.Fatalf("RecordSessions: %v", err)
	}
	total, crashed, errored, abnormal := agg(t, db, "web@2.0.0")
	// total = (10+3+2+1) + (5+1) = 22; crashed = 3; errored = 3; abnormal = 1.
	if total != 22 || crashed != 3 || errored != 3 || abnormal != 1 {
		t.Fatalf("agg = %d/%d/%d/%d, want 22/3/3/1", total, crashed, errored, abnormal)
	}
	// Two distinct hour buckets must be kept separate.
	var buckets int
	if err := db.QueryRow(`SELECT COUNT(*) FROM session_aggregates WHERE release='web@2.0.0'`).Scan(&buckets); err != nil {
		t.Fatalf("count buckets: %v", err)
	}
	if buckets != 2 {
		t.Fatalf("buckets = %d, want 2", buckets)
	}
}

func TestNilRecorderIsNoop(t *testing.T) {
	var r *Recorder
	if err := r.RecordSession(context.Background(), "p1", []byte(`{}`)); err != nil {
		t.Fatalf("nil RecordSession: %v", err)
	}
	if err := r.RecordSessions(context.Background(), "p1", []byte(`{}`)); err != nil {
		t.Fatalf("nil RecordSessions: %v", err)
	}
}

func mustRecord(t *testing.T, r *Recorder, ctx context.Context, payload string) {
	t.Helper()
	if err := r.RecordSession(ctx, "p1", []byte(payload)); err != nil {
		t.Fatalf("RecordSession: %v", err)
	}
}
