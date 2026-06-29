package issues

import (
	"context"
	"database/sql"
	"testing"

	"go-bug-tracker/internal/ids"
)

func seedFull(t *testing.T, db *sql.DB, shortID, lastSeen, times, users int64, env string) string {
	t.Helper()
	id := ids.New()
	if _, err := db.Exec(
		`INSERT INTO issues (id, project_id, short_id, status, times_seen, users_seen, first_seen, last_seen, created_at)
		 VALUES (?, ?, ?, 'unresolved', ?, ?, ?, ?, ?)`,
		id, testProject, shortID, times, users, lastSeen, lastSeen, lastSeen); err != nil {
		t.Fatalf("seed issue: %v", err)
	}
	if env != "" {
		if _, err := db.Exec(
			`INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'environment', ?, 1, ?)`,
			id, env, lastSeen); err != nil {
			t.Fatalf("seed env tag: %v", err)
		}
	}
	return id
}

func shortIDsOf(list []Issue) []int64 {
	out := make([]int64, len(list))
	for i, it := range list {
		out[i] = it.ShortID
	}
	return out
}

func TestListSortAndFilters(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	// A: recent, few events, some users, prod.
	seedFull(t, db, 1, 300, 5, 2, "production")
	// B: mid, many events, 1 user, staging.
	seedFull(t, db, 2, 200, 50, 1, "staging")
	// C: old, mid events, many users, prod.
	seedFull(t, db, 3, 100, 10, 9, "production")

	cases := []struct {
		name string
		f    ListFilter
		want []int64
	}{
		{"default last_seen", ListFilter{}, []int64{1, 2, 3}},
		{"sort events", ListFilter{Sort: SortEvents}, []int64{2, 3, 1}},
		{"sort users", ListFilter{Sort: SortUsers}, []int64{3, 1, 2}},
		{"sort first_seen", ListFilter{Sort: SortFirstSeen}, []int64{1, 2, 3}},
		{"env production", ListFilter{Environment: "production"}, []int64{1, 3}},
		{"env staging", ListFilter{Environment: "staging"}, []int64{2}},
		{"date since 150", ListFilter{SinceMS: 150}, []int64{1, 2}},
		{"date until 150", ListFilter{UntilMS: 150}, []int64{3}},
		{"date 150..250", ListFilter{SinceMS: 150, UntilMS: 250}, []int64{2}},
		{"env + sort users", ListFilter{Environment: "production", Sort: SortUsers}, []int64{3, 1}},
	}
	for _, c := range cases {
		got, _, err := repo.List(ctx, testProject, c.f)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		ids := shortIDsOf(got)
		if len(ids) != len(c.want) {
			t.Fatalf("%s: got %v, want %v", c.name, ids, c.want)
		}
		for i := range c.want {
			if ids[i] != c.want[i] {
				t.Fatalf("%s: got %v, want %v", c.name, ids, c.want)
			}
		}
	}
}

func TestListOffsetPagination(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	for i := int64(1); i <= 5; i++ {
		seedFull(t, db, i, i*100, 0, 0, "")
	}
	p1, next1, _ := repo.List(ctx, testProject, ListFilter{Limit: 2})
	if len(p1) != 2 || p1[0].ShortID != 5 || next1 == "" {
		t.Fatalf("p1 = %v next=%q", shortIDsOf(p1), next1)
	}
	p2, next2, _ := repo.List(ctx, testProject, ListFilter{Limit: 2, Cursor: next1})
	if len(p2) != 2 || p2[0].ShortID != 3 {
		t.Fatalf("p2 = %v", shortIDsOf(p2))
	}
	p3, next3, _ := repo.List(ctx, testProject, ListFilter{Limit: 2, Cursor: next2})
	if len(p3) != 1 || p3[0].ShortID != 1 || next3 != "" {
		t.Fatalf("p3 = %v next=%q", shortIDsOf(p3), next3)
	}
}

func TestEnvironmentsFor(t *testing.T) {
	repo, db := newRepo(t)
	seedFull(t, db, 1, 100, 0, 0, "production")
	seedFull(t, db, 2, 200, 0, 0, "staging")
	seedFull(t, db, 3, 300, 0, 0, "production")
	envs, err := repo.EnvironmentsFor(context.Background(), testProject)
	if err != nil {
		t.Fatalf("EnvironmentsFor: %v", err)
	}
	if len(envs) != 2 || envs[0] != "production" || envs[1] != "staging" {
		t.Fatalf("envs = %v, want [production staging]", envs)
	}
}

func TestListPriorityAndMinUsers(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	// A: last 300, 2 users; B: last 200, 1 user; C: last 100, 9 users.
	a := seedFull(t, db, 1, 300, 5, 2, "")
	b := seedFull(t, db, 2, 200, 50, 1, "")
	c := seedFull(t, db, 3, 100, 10, 9, "")
	for id, p := range map[string]string{a: "high", b: "low", c: "medium"} {
		if err := repo.SetPriority(ctx, id, p); err != nil {
			t.Fatalf("set priority: %v", err)
		}
	}

	// sort by priority: high(A) → medium(C) → low(B)
	list, _, err := repo.List(ctx, testProject, ListFilter{Sort: SortPriority})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if got := shortIDsOf(list); len(got) != 3 || got[0] != 1 || got[1] != 3 || got[2] != 2 {
		t.Errorf("priority sort = %v, want [1 3 2]", got)
	}

	// filter by priority
	high, _, _ := repo.List(ctx, testProject, ListFilter{Priority: "high"})
	if got := shortIDsOf(high); len(got) != 1 || got[0] != 1 {
		t.Errorf("priority=high = %v, want [1]", got)
	}

	// filter by min users (>=5) → only C
	mu, _, _ := repo.List(ctx, testProject, ListFilter{MinUsers: 5})
	if got := shortIDsOf(mu); len(got) != 1 || got[0] != 3 {
		t.Errorf("min_users=5 = %v, want [3]", got)
	}
	// min users (>=2) → A,C ordered by last_seen desc
	mu2, _, _ := repo.List(ctx, testProject, ListFilter{MinUsers: 2})
	if got := shortIDsOf(mu2); len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Errorf("min_users=2 = %v, want [1 3]", got)
	}
}
