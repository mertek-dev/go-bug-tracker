package perf

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"path/filepath"
	"testing"
	"time"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/sentry"
	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

const projID = "p1"

func newStore(t *testing.T) (*Store, *sql.DB) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "perf.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO projects (id, project_number, slug, name, created_at) VALUES (?, 1, 'p', 'P', 0)`, projID); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewStore(db), db
}

// txEvent builds a transaction event. durMs sets timestamp - start_timestamp.
func txEvent(eventID, traceID, name string, durMs float64, spans string) *sentry.Event {
	start := 1_000_000.0 // seconds (arbitrary, well in the past relative to now)
	end := start + durMs/1000
	j := fmt.Sprintf(`{"event_id":%q,"type":"transaction","transaction":%q,
		"start_timestamp":%g,"timestamp":%g,
		"contexts":{"trace":{"trace_id":%q,"span_id":"root","op":"http.server","status":"ok"}}%s}`,
		eventID, name, start, end, traceID, spans)
	e, err := sentry.ParseEvent([]byte(j))
	if err != nil {
		panic(err)
	}
	return e
}

func TestPersistAndPercentiles(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	// 10 transactions of the same name with durations 1..10 ms.
	for i := 1; i <= 10; i++ {
		if err := s.Persist(ctx, projID, txEvent(ids.New(), "t", "GET /users", float64(i), ""), time.Now()); err != nil {
			t.Fatalf("persist %d: %v", i, err)
		}
	}
	stats, err := s.ListTransactions(ctx, projID, 0, 10) // 10-minute window
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(stats) != 1 {
		t.Fatalf("want 1 transaction name, got %d", len(stats))
	}
	st := stats[0]
	if st.Count != 10 {
		t.Fatalf("count = %d, want 10", st.Count)
	}
	approx := func(label string, got, want float64) {
		if math.Abs(got-want) > 0.01 {
			t.Errorf("%s = %.3f, want %.3f", label, got, want)
		}
	}
	approx("avg", st.AvgMs, 5.5)
	approx("p50", st.P50, 5.5)
	approx("p75", st.P75, 7.75)
	approx("p95", st.P95, 9.55)
	approx("p99", st.P99, 9.91)
	approx("tpm", st.Tpm, 1.0) // 10 over a 10-minute window
	if st.Op != "http.server" {
		t.Errorf("op = %q", st.Op)
	}
}

func TestGetTraceAssembly(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	spans := `,"spans":[
		{"span_id":"db1","parent_span_id":"root","op":"db.query","description":"SELECT * FROM users","start_timestamp":1000000.001,"timestamp":1000000.005},
		{"span_id":"http1","parent_span_id":"root","op":"http.client","description":"GET upstream","start_timestamp":1000000.006,"timestamp":1000000.020}
	]`
	if err := s.Persist(ctx, projID, txEvent(ids.New(), "trace-1", "GET /users", 30, spans), time.Now()); err != nil {
		t.Fatalf("persist: %v", err)
	}
	tr, err := s.GetTrace(ctx, projID, "trace-1")
	if err != nil {
		t.Fatalf("GetTrace: %v", err)
	}
	if len(tr.Spans) != 3 { // 1 transaction root + 2 spans
		t.Fatalf("spans = %d, want 3", len(tr.Spans))
	}
	roots, dbq := 0, false
	for _, sp := range tr.Spans {
		if sp.IsTransaction {
			roots++
			if sp.Transaction != "GET /users" {
				t.Errorf("root txn name = %q", sp.Transaction)
			}
		}
		if sp.Op == "db.query" && sp.Description == "SELECT * FROM users" {
			dbq = true
			if math.Abs(sp.DurationMs-4) > 0.01 {
				t.Errorf("db span duration = %.3f, want 4", sp.DurationMs)
			}
		}
	}
	if roots != 1 || !dbq {
		t.Fatalf("expected 1 root + the db.query span (roots=%d dbq=%v)", roots, dbq)
	}

	if _, err := s.GetTrace(ctx, projID, "missing"); err != ErrTraceNotFound {
		t.Errorf("missing trace err = %v, want ErrTraceNotFound", err)
	}
}

func TestEvictOlderThan(t *testing.T) {
	s, db := newStore(t)
	ctx := context.Background()
	old := time.Now().Add(-48 * time.Hour)
	recent := time.Now()
	if err := s.Persist(ctx, projID, txEvent(ids.New(), "old", "GET /a", 5, `,"spans":[{"span_id":"x","parent_span_id":"root","op":"db","start_timestamp":1000000.0,"timestamp":1000000.002}]`), old); err != nil {
		t.Fatalf("persist old: %v", err)
	}
	if err := s.Persist(ctx, projID, txEvent(ids.New(), "new", "GET /b", 5, ""), recent); err != nil {
		t.Fatalf("persist recent: %v", err)
	}
	cutoff := time.Now().Add(-24 * time.Hour).UnixMilli()
	n, err := s.EvictOlderThan(ctx, projID, cutoff)
	if err != nil || n != 1 {
		t.Fatalf("evict = (%d, %v), want 1", n, err)
	}
	var txns, spans int
	_ = db.QueryRow(`SELECT COUNT(*) FROM transactions`).Scan(&txns)
	_ = db.QueryRow(`SELECT COUNT(*) FROM spans`).Scan(&spans)
	if txns != 1 || spans != 0 {
		t.Fatalf("after evict: txns=%d spans=%d, want 1/0 (old txn + its span gone)", txns, spans)
	}
}

func TestIdempotentAndNoTraceDropped(t *testing.T) {
	s, db := newStore(t)
	ctx := context.Background()
	e := txEvent("dup", "t", "GET /x", 5, "")
	for i := 0; i < 3; i++ {
		if err := s.Persist(ctx, projID, e, time.Now()); err != nil {
			t.Fatalf("persist: %v", err)
		}
	}
	// A transaction with no trace context is dropped.
	noTrace, _ := sentry.ParseEvent([]byte(`{"event_id":"nt","type":"transaction","transaction":"GET /y","start_timestamp":1,"timestamp":2}`))
	if err := s.Persist(ctx, projID, noTrace, time.Now()); err != nil {
		t.Fatalf("persist no-trace: %v", err)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM transactions`).Scan(&n)
	if n != 1 {
		t.Fatalf("transactions = %d, want 1 (idempotent + no-trace dropped)", n)
	}
}
