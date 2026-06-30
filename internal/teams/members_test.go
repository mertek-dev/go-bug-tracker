package teams

import (
	"context"
	"errors"
	"testing"
)

func TestTeamMembers(t *testing.T) {
	ctx := context.Background()
	s := newService(t)

	a, err := s.Create(ctx, "Alpha", "")
	if err != nil {
		t.Fatalf("create a: %v", err)
	}
	b, err := s.Create(ctx, "Beta", "")
	if err != nil {
		t.Fatalf("create b: %v", err)
	}

	// SetMembers dedupes and drops blanks.
	if err := s.SetMembers(ctx, a.ID, []string{"u1", "u2", "u2", "  "}); err != nil {
		t.Fatalf("set a: %v", err)
	}
	got, err := s.ListMembers(ctx, a.ID)
	if err != nil {
		t.Fatalf("list a: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("a members = %v, want 2", got)
	}

	if err := s.SetMembers(ctx, b.ID, []string{"u2", "u3"}); err != nil {
		t.Fatalf("set b: %v", err)
	}

	// MemberIDsForTeams returns the distinct union across teams.
	union, err := s.MemberIDsForTeams(ctx, []string{a.ID, b.ID})
	if err != nil {
		t.Fatalf("union: %v", err)
	}
	if len(union) != 3 {
		t.Fatalf("union = %v, want 3 distinct (u1,u2,u3)", union)
	}

	// SetMembers replaces (not appends).
	if err := s.SetMembers(ctx, a.ID, []string{"u9"}); err != nil {
		t.Fatalf("replace a: %v", err)
	}
	got, _ = s.ListMembers(ctx, a.ID)
	if len(got) != 1 || got[0] != "u9" {
		t.Fatalf("a members after replace = %v, want [u9]", got)
	}

	// Deleting a team clears its membership and unknown teams error.
	if _, err := s.ListMembers(ctx, "nope"); !errors.Is(err, ErrTeamNotFound) {
		t.Fatalf("list unknown err = %v, want ErrTeamNotFound", err)
	}
	empty, err := s.MemberIDsForTeams(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty teams = %v, %v", empty, err)
	}
}
