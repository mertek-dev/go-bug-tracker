package audit

import (
	"context"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newRecorder(t *testing.T) *Recorder {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "audit.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewRecorder(db, nil)
}

func TestRecordAndList(t *testing.T) {
	r := newRecorder(t)
	ctx := context.Background()
	r.Record(ctx, Entry{ActorID: "u1", ActorEmail: "a@x.io", Action: "project.create", TargetType: "project", TargetID: "p1", Detail: "web", IP: "1.2.3.4"})
	r.Record(ctx, Entry{ActorEmail: "a@x.io", Action: "member.invite", TargetType: "user", Detail: "b@x.io"})

	all, err := r.List(ctx, "", 50)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("want 2 entries, got %d", len(all))
	}
	// newest first
	if all[0].Action != "member.invite" || all[1].Action != "project.create" {
		t.Errorf("ordering wrong: %+v", all)
	}
	if all[1].ActorEmail != "a@x.io" || all[1].TargetID != "p1" || all[1].IP != "1.2.3.4" {
		t.Errorf("entry fields not persisted: %+v", all[1])
	}

	// action prefix filter
	filtered, err := r.List(ctx, "project.", 50)
	if err != nil {
		t.Fatalf("filtered list: %v", err)
	}
	if len(filtered) != 1 || filtered[0].Action != "project.create" {
		t.Errorf("prefix filter = %+v, want only project.create", filtered)
	}
}

func TestRecordBestEffortNilSafe(t *testing.T) {
	var r *Recorder
	// must not panic on a nil recorder / nil db
	r.Record(context.Background(), Entry{Action: "x"})
	(&Recorder{}).Record(context.Background(), Entry{Action: "x"})
}
