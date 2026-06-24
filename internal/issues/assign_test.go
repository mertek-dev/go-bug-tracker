package issues

import (
	"context"
	"testing"
)

func TestAssignSetAndClear(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	seedIssue(t, db, 1, StatusUnresolved, 100)

	list, _, err := repo.List(ctx, testProject, ListFilter{Limit: 10})
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v (n=%d)", err, len(list))
	}
	id := list[0].ID
	if list[0].AssigneeID != "" {
		t.Fatalf("new issue should be unassigned, got %q", list[0].AssigneeID)
	}

	if err := repo.Assign(ctx, id, "user-7"); err != nil {
		t.Fatalf("assign: %v", err)
	}
	got, err := repo.Get(ctx, id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.AssigneeID != "user-7" {
		t.Fatalf("assignee = %q, want user-7", got.AssigneeID)
	}

	if err := repo.Assign(ctx, id, ""); err != nil {
		t.Fatalf("clear: %v", err)
	}
	got, _ = repo.Get(ctx, id)
	if got.AssigneeID != "" {
		t.Fatalf("assignee after clear = %q, want empty", got.AssigneeID)
	}
}

func TestAssignUnknownIssue(t *testing.T) {
	repo, _ := newRepo(t)
	if err := repo.Assign(context.Background(), "nope", "user-1"); err != ErrIssueNotFound {
		t.Fatalf("err = %v, want ErrIssueNotFound", err)
	}
}
