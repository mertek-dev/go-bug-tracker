package ingest_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-bug-tracker/internal/digest"
	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/ingest"
	"go-bug-tracker/internal/jobs"
	"go-bug-tracker/internal/monitors"
	"go-bug-tracker/internal/perf"
	"go-bug-tracker/internal/profiles"
	"go-bug-tracker/internal/projects"
	"go-bug-tracker/internal/sessions"
	"go-bug-tracker/internal/storage/blob"
	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func setupPipeline(t *testing.T) (*ingest.Service, *jobs.Queue, *digest.Store, *sql.DB, int64) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "pipe.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	pid := ids.New()
	const projectNumber int64 = 42
	if _, err := db.Exec(`INSERT INTO projects (id, project_number, slug, name, created_at) VALUES (?, ?, 'p', 'P', ?)`,
		pid, projectNumber, time.Now().UnixMilli()); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO project_keys (id, project_id, sentry_key, label, is_active, created_at) VALUES (?, ?, 'goodkey', 'default', 1, ?)`,
		ids.New(), pid, time.Now().UnixMilli()); err != nil {
		t.Fatalf("seed key: %v", err)
	}

	queue := jobs.NewQueue(db)
	projectsSvc := projects.NewService(projects.NewRepository(db), projects.Config{BaseURL: "http://localhost:8080"})
	svc := ingest.NewService(ingest.Config{
		Projects:         projectsSvc,
		Queue:            queue,
		MaxEventBytes:    1 << 20,
		MaxEnvelopeBytes: 100 << 20,
	})
	return svc, queue, digest.NewStore(db), db, projectNumber
}

func envelope(eventID, typ, value, txn string) string {
	payload := fmt.Sprintf(`{"event_id":%q,"platform":"go","transaction":%q,"exception":{"values":[{"type":%q,"value":%q}]}}`,
		eventID, txn, typ, value)
	return fmt.Sprintf("{\"event_id\":%q}\n{\"type\":\"event\",\"length\":%d}\n%s\n", eventID, len(payload), payload)
}

func TestEnvelopePipeline(t *testing.T) {
	svc, queue, store, db, num := setupPipeline(t)
	ctx := context.Background()

	id, err := svc.Envelope(ctx, num, "Sentry sentry_key=goodkey", "", "",
		strings.NewReader(envelope("abc123", "ValueError", "boom", "GET /x")))
	if err != nil {
		t.Fatalf("Envelope: %v", err)
	}
	if id != "abc123" {
		t.Errorf("returned id = %q, want abc123", id)
	}

	// A digest job was enqueued; run it.
	job, err := queue.Dequeue(ctx)
	if err != nil || job == nil {
		t.Fatalf("dequeue = (%v, %v), want a job", job, err)
	}
	if job.Kind != digest.JobKind {
		t.Fatalf("job kind = %q, want %q", job.Kind, digest.JobKind)
	}
	if err := store.HandleJob(ctx, job.Payload); err != nil {
		t.Fatalf("HandleJob: %v", err)
	}

	// The event became a grouped issue.
	var typ string
	var seen int
	if err := db.QueryRow(`SELECT calculated_type, times_seen FROM issues`).Scan(&typ, &seen); err != nil {
		t.Fatalf("query issue: %v", err)
	}
	if typ != "ValueError" || seen != 1 {
		t.Fatalf("issue = (%q, %d), want (ValueError, 1)", typ, seen)
	}
}

// TestEnvelopeSessionsRouted verifies that "sessions" envelope items reach the
// SessionRecorder and land in session_aggregates (end-to-end wiring).
func TestEnvelopeSessionsRouted(t *testing.T) {
	_, _, _, db, num := setupPipeline(t)
	ctx := context.Background()

	// A service wired with the real recorder (setupPipeline's has none).
	projectsSvc := projects.NewService(projects.NewRepository(db), projects.Config{BaseURL: "http://localhost:8080"})
	svc := ingest.NewService(ingest.Config{
		Projects:         projectsSvc,
		Queue:            jobs.NewQueue(db),
		Sessions:         sessions.NewRecorder(db),
		MaxEventBytes:    1 << 20,
		MaxEnvelopeBytes: 100 << 20,
	})

	payload := `{"attrs":{"release":"web@1.2.3","environment":"prod"},` +
		`"aggregates":[{"started":"2026-06-25T10:00:00Z","exited":8,"crashed":2}]}`
	env := "{}\n" + fmt.Sprintf("{\"type\":\"sessions\",\"length\":%d}\n%s\n", len(payload), payload)

	if _, err := svc.Envelope(ctx, num, "Sentry sentry_key=goodkey", "", "", strings.NewReader(env)); err != nil {
		t.Fatalf("Envelope: %v", err)
	}

	var total, crashed int64
	if err := db.QueryRow(
		`SELECT COALESCE(SUM(sessions),0), COALESCE(SUM(sessions_crashed),0)
		 FROM session_aggregates WHERE release='web@1.2.3'`).Scan(&total, &crashed); err != nil {
		t.Fatalf("query aggregates: %v", err)
	}
	if total != 10 || crashed != 2 {
		t.Fatalf("aggregates = %d/%d, want 10/2", total, crashed)
	}
}

// TestEnvelopeTransactionRouted verifies a "transaction" envelope item is routed
// to a perf job and persisted by the perf store (end-to-end).
func TestEnvelopeTransactionRouted(t *testing.T) {
	svc, queue, _, db, num := setupPipeline(t)
	ctx := context.Background()
	payload := `{"event_id":"tx1","type":"transaction","transaction":"GET /x",` +
		`"start_timestamp":1000000.0,"timestamp":1000000.2,` +
		`"contexts":{"trace":{"trace_id":"tr1","span_id":"root","op":"http.server"}}}`
	env := "{}\n" + fmt.Sprintf("{\"type\":\"transaction\",\"length\":%d}\n%s\n", len(payload), payload)

	if _, err := svc.Envelope(ctx, num, "Sentry sentry_key=goodkey", "", "", strings.NewReader(env)); err != nil {
		t.Fatalf("Envelope: %v", err)
	}
	job, err := queue.Dequeue(ctx)
	if err != nil || job == nil {
		t.Fatalf("dequeue = (%v, %v), want a job", job, err)
	}
	if job.Kind != perf.JobKind {
		t.Fatalf("job kind = %q, want %q", job.Kind, perf.JobKind)
	}
	if err := perf.NewStore(db).HandleJob(ctx, job.Payload); err != nil {
		t.Fatalf("HandleJob: %v", err)
	}
	var n int
	var dur float64
	if err := db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(duration_ms),0) FROM transactions WHERE trace_id='tr1'`).Scan(&n, &dur); err != nil {
		t.Fatalf("query: %v", err)
	}
	if n != 1 || dur < 199 || dur > 201 {
		t.Fatalf("transactions = %d / dur %.3f, want 1 / ~200ms", n, dur)
	}
}

// TestEnvelopeCheckInRouted verifies a "check_in" envelope item is routed to a
// monitor job and persisted (auto-creating the monitor), bypassing the quota.
func TestEnvelopeCheckInRouted(t *testing.T) {
	svc, queue, _, db, num := setupPipeline(t)
	ctx := context.Background()
	payload := `{"check_in_id":"ci1","monitor_slug":"nightly","status":"ok",` +
		`"monitor_config":{"schedule":{"type":"crontab","value":"0 * * * *"}}}`
	env := "{}\n" + fmt.Sprintf("{\"type\":\"check_in\",\"length\":%d}\n%s\n", len(payload), payload)

	if _, err := svc.Envelope(ctx, num, "Sentry sentry_key=goodkey", "", "", strings.NewReader(env)); err != nil {
		t.Fatalf("Envelope: %v", err)
	}
	job, err := queue.Dequeue(ctx)
	if err != nil || job == nil {
		t.Fatalf("dequeue = (%v, %v), want a job", job, err)
	}
	if job.Kind != monitors.JobKind {
		t.Fatalf("job kind = %q, want %q", job.Kind, monitors.JobKind)
	}
	if err := monitors.NewStore(db).HandleJob(ctx, job.Payload); err != nil {
		t.Fatalf("HandleJob: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM monitors WHERE slug='nightly' AND type='cron'`).Scan(&n); err != nil {
		t.Fatalf("query: %v", err)
	}
	if n != 1 {
		t.Fatalf("monitors = %d, want 1", n)
	}
	var status string
	if err := db.QueryRow(
		`SELECT status FROM check_ins WHERE monitor_id = (SELECT id FROM monitors WHERE slug='nightly')`).Scan(&status); err != nil {
		t.Fatalf("query check-in: %v", err)
	}
	if status != "ok" {
		t.Fatalf("check-in status = %q, want ok", status)
	}
}

// TestEnvelopeProfileRouted verifies a "profile" envelope item is routed to a
// profile job and persisted by the profiles store (end-to-end), bypassing the
// event quota.
func TestEnvelopeProfileRouted(t *testing.T) {
	svc, queue, _, db, num := setupPipeline(t)
	ctx := context.Background()
	payload := `{"event_id":"prof1","version":"1","platform":"python",` +
		`"profile":{"frames":[{"function":"main","in_app":true}],"stacks":[[0]],` +
		`"samples":[{"stack_id":0,"thread_id":"1","elapsed_since_start_ns":0},` +
		`{"stack_id":0,"thread_id":"1","elapsed_since_start_ns":5000000}]},` +
		`"transaction":{"id":"tx1","name":"GET /","trace_id":"tr9","active_thread_id":"1"}}`
	env := "{}\n" + fmt.Sprintf("{\"type\":\"profile\",\"length\":%d}\n%s\n", len(payload), payload)

	if _, err := svc.Envelope(ctx, num, "Sentry sentry_key=goodkey", "", "", strings.NewReader(env)); err != nil {
		t.Fatalf("Envelope: %v", err)
	}
	job, err := queue.Dequeue(ctx)
	if err != nil || job == nil {
		t.Fatalf("dequeue = (%v, %v), want a job", job, err)
	}
	if job.Kind != profiles.JobKind {
		t.Fatalf("job kind = %q, want %q", job.Kind, profiles.JobKind)
	}
	bs, err := blob.NewStore(filepath.Join(t.TempDir(), "blobs"))
	if err != nil {
		t.Fatalf("blob: %v", err)
	}
	if err := profiles.NewStore(db, bs).HandleJob(ctx, job.Payload); err != nil {
		t.Fatalf("HandleJob: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM profiles WHERE trace_id='tr9'`).Scan(&n); err != nil {
		t.Fatalf("query: %v", err)
	}
	if n != 1 {
		t.Fatalf("profiles = %d, want 1", n)
	}
}

func TestEnvelopeRejectsBadKey(t *testing.T) {
	svc, _, _, _, num := setupPipeline(t)
	_, err := svc.Envelope(context.Background(), num, "Sentry sentry_key=wrongkey", "", "",
		strings.NewReader(envelope("e1", "E", "v", "t")))
	if !errors.Is(err, ingest.ErrUnauthorized) {
		t.Fatalf("err = %v, want ErrUnauthorized", err)
	}
}
