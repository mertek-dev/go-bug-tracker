package digest

import (
	"testing"
)

// New issues start in substatus 'new'; a regression flips substatus to 'regressed'.
func TestSubstatusNewAndRegressed(t *testing.T) {
	s, db, pid := setup(t)
	r := persist(t, s, pid, evt("e1", "ValueError", "boom"))

	var sub string
	_ = db.QueryRow(`SELECT substatus FROM issues WHERE id = ?`, r.IssueID).Scan(&sub)
	if sub != "new" {
		t.Fatalf("new issue substatus = %q, want new", sub)
	}

	if _, err := db.Exec(`UPDATE issues SET status = 'resolved', substatus = NULL WHERE id = ?`, r.IssueID); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	persist(t, s, pid, evt("e2", "ValueError", "boom"))
	_ = db.QueryRow(`SELECT substatus FROM issues WHERE id = ?`, r.IssueID).Scan(&sub)
	if sub != "regressed" {
		t.Fatalf("regressed substatus = %q, want regressed", sub)
	}
}

// An archived_until_condition_met issue auto-reopens once times_seen reaches the
// stored target.
func TestArchiveUntilConditionMetReopens(t *testing.T) {
	s, db, pid := setup(t)
	r := persist(t, s, pid, evt("e1", "ValueError", "boom")) // times_seen=1

	// Archive until 3 total events seen.
	if _, err := db.Exec(
		`UPDATE issues SET status='ignored', is_muted=1, substatus='archived_until_condition_met', archive_until_count=3 WHERE id=?`,
		r.IssueID); err != nil {
		t.Fatalf("archive: %v", err)
	}

	// Second event: below target → stays archived.
	r2 := persist(t, s, pid, evt("e2", "ValueError", "boom")) // times_seen=2
	if r2.Escalated {
		t.Fatal("did not expect escalation at times_seen=2 (target 3)")
	}
	var status string
	_ = db.QueryRow(`SELECT status FROM issues WHERE id=?`, r.IssueID).Scan(&status)
	if status != "ignored" {
		t.Fatalf("status = %q, want still ignored", status)
	}

	// Third event: hits target → reopen.
	r3 := persist(t, s, pid, evt("e3", "ValueError", "boom")) // times_seen=3
	if !r3.Escalated {
		t.Fatal("expected Escalated = true at times_seen=3")
	}
	var sub string
	_ = db.QueryRow(`SELECT status, substatus FROM issues WHERE id=?`, r.IssueID).Scan(&status, &sub)
	if status != "unresolved" || sub != "ongoing" {
		t.Fatalf("after condition met: status=%q substatus=%q, want unresolved/ongoing", status, sub)
	}
	if got := scanInt(t, db, `SELECT archive_until_count IS NULL FROM issues WHERE id=?`, r.IssueID); got != 1 {
		t.Error("expected archive_until_count cleared on reopen")
	}
}

// An archived_until_escalating issue reopens (substatus 'escalating') once its
// hourly event count crosses the stored threshold.
func TestArchiveUntilEscalatingReopens(t *testing.T) {
	s, db, pid := setup(t)
	r := persist(t, s, pid, evt("e1", "ValueError", "boom"))

	// Archive until escalating with a small threshold of 3 events/hour.
	if _, err := db.Exec(
		`UPDATE issues SET status='ignored', is_muted=1, substatus='archived_until_escalating', escalation_threshold=3 WHERE id=?`,
		r.IssueID); err != nil {
		t.Fatalf("archive: %v", err)
	}

	// All events land in the same hour bucket. e1 already counts as 1.
	r2 := persist(t, s, pid, evt("e2", "ValueError", "boom")) // hour count = 2
	if r2.Escalated {
		t.Fatal("did not expect escalation at hourly count 2 (threshold 3)")
	}
	r3 := persist(t, s, pid, evt("e3", "ValueError", "boom")) // hour count = 3
	if !r3.Escalated {
		t.Fatal("expected Escalated = true at hourly count 3")
	}
	var status, sub string
	_ = db.QueryRow(`SELECT status, substatus FROM issues WHERE id=?`, r.IssueID).Scan(&status, &sub)
	if status != "unresolved" || sub != "escalating" {
		t.Fatalf("after escalation: status=%q substatus=%q, want unresolved/escalating", status, sub)
	}
	if got := scanInt(t, db, `SELECT COUNT(*) FROM turning_points WHERE issue_id=? AND kind='escalating'`, r.IssueID); got != 1 {
		t.Errorf("escalating turning points = %d, want 1", got)
	}
}

// An archived_forever issue never auto-reopens, however many events arrive.
func TestArchiveForeverNeverReopens(t *testing.T) {
	s, db, pid := setup(t)
	r := persist(t, s, pid, evt("e1", "ValueError", "boom"))
	if _, err := db.Exec(
		`UPDATE issues SET status='ignored', is_muted=1, substatus='archived_forever' WHERE id=?`,
		r.IssueID); err != nil {
		t.Fatalf("archive: %v", err)
	}
	for i := 0; i < 20; i++ {
		if got := persist(t, s, pid, evt("ev"+string(rune('a'+i)), "ValueError", "boom")); got.Escalated {
			t.Fatalf("archived_forever escalated at event %d", i)
		}
	}
	var status string
	_ = db.QueryRow(`SELECT status FROM issues WHERE id=?`, r.IssueID).Scan(&status)
	if status != "ignored" {
		t.Fatalf("status = %q, want still ignored", status)
	}
}
