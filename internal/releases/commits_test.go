package releases

import (
	"context"
	"testing"
)

func TestCommitsAndSuspects(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t)
	const rel = "rel-1"

	err := s.SetCommits(ctx, rel, []CommitInput{
		{SHA: "aaa", AuthorName: "Alice", Files: []string{"src/server/handler.go", "README.md"}},
		{SHA: "bbb", AuthorName: "Bob", Files: []string{"src/util/x.go"}},
		{SHA: "ccc", AuthorName: "Carol", Files: []string{"src/server/handler.go", "src/util/x.go"}},
		{SHA: "", AuthorName: "skip"}, // blank sha is dropped
	})
	if err != nil {
		t.Fatalf("set commits: %v", err)
	}

	list, err := s.ListCommits(ctx, rel)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("commits = %d, want 3 (blank sha dropped)", len(list))
	}

	// Frame files use different path prefixes — match is by basename.
	suspects, err := s.SuspectCommits(ctx, rel, []string{
		"app/server/handler.go", "main.go", "lib/util/x.go",
	})
	if err != nil {
		t.Fatalf("suspects: %v", err)
	}
	// aaa (handler.go), bbb (x.go), ccc (handler.go + x.go) all match; ccc ranks
	// first (2 matched files).
	if len(suspects) != 3 {
		t.Fatalf("suspects = %d, want 3", len(suspects))
	}
	if suspects[0].SHA != "ccc" || len(suspects[0].MatchedFiles) != 2 {
		t.Fatalf("top suspect = %+v, want ccc with 2 matches", suspects[0])
	}

	// No frame files → no suspects.
	none, _ := s.SuspectCommits(ctx, rel, nil)
	if len(none) != 0 {
		t.Fatalf("expected no suspects without frame files, got %d", len(none))
	}

	// SetCommits replaces (not appends).
	if err := s.SetCommits(ctx, rel, []CommitInput{{SHA: "zzz", Files: []string{"main.go"}}}); err != nil {
		t.Fatalf("replace: %v", err)
	}
	list, _ = s.ListCommits(ctx, rel)
	if len(list) != 1 || list[0].SHA != "zzz" {
		t.Fatalf("after replace = %+v, want [zzz]", list)
	}
}
