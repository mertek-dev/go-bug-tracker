package feedback

import (
	"context"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func TestFeedback(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open("file:" + filepath.Join(t.TempDir(), "f.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	// An issue + grouping + event so feedback can resolve its linked issue.
	mustExec := func(q string, a ...any) {
		t.Helper()
		if _, err := db.Exec(q, a...); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}
	mustExec(`INSERT INTO issues (id,project_id,short_id,calculated_type,status,first_seen,last_seen,created_at)
	          VALUES ('iss1','proj',1,'BoomError','unresolved',1,1,1)`)
	mustExec(`INSERT INTO groupings (id,project_id,issue_id,grouping_key,grouping_key_hash,created_at)
	          VALUES ('g1','proj','iss1','k','h',1)`)
	mustExec(`INSERT INTO events (id,event_id,project_id,issue_id,grouping_id,received_at,timestamp)
	          VALUES ('e1','evt1','proj','iss1','g1',1,1)`)

	s := NewStore(db)
	if err := s.Save(ctx, "proj", "evt1", "Alice", "alice@x.io", "broke on submit"); err != nil {
		t.Fatalf("save: %v", err)
	}
	// Blank submission (no name + no comments) is skipped.
	if err := s.Save(ctx, "proj", "evt1", "", "", ""); err != nil {
		t.Fatalf("save blank: %v", err)
	}

	proj, err := s.ListForProject(ctx, "proj", 50)
	if err != nil {
		t.Fatalf("list project: %v", err)
	}
	if len(proj) != 1 {
		t.Fatalf("project feedback = %d, want 1 (blank skipped)", len(proj))
	}
	if proj[0].IssueID != "iss1" || proj[0].IssueTitle != "BoomError" {
		t.Fatalf("link = %q/%q, want iss1/BoomError", proj[0].IssueID, proj[0].IssueTitle)
	}

	iss, err := s.ListForIssue(ctx, "iss1", 50)
	if err != nil {
		t.Fatalf("list issue: %v", err)
	}
	if len(iss) != 1 || iss[0].Comments != "broke on submit" {
		t.Fatalf("issue feedback = %+v", iss)
	}

	// Feedback for an event we never stored still lands in the project inbox,
	// just without a linked issue.
	if err := s.Save(ctx, "proj", "unknown-evt", "Bob", "", "no event yet"); err != nil {
		t.Fatalf("save orphan: %v", err)
	}
	proj, _ = s.ListForProject(ctx, "proj", 50)
	if len(proj) != 2 {
		t.Fatalf("project feedback = %d, want 2", len(proj))
	}
}
