package issues

import (
	"context"
	"testing"
)

// collectPages walks every page via the returned cursor, asserting no row is
// duplicated across pages and that pagination terminates.
func collectPages(t *testing.T, ctx context.Context, r Repository, f ListFilter) []int64 {
	t.Helper()
	var all []int64
	seen := map[int64]bool{}
	cursor := ""
	for pages := 0; ; pages++ {
		if pages > 1000 {
			t.Fatal("pagination did not terminate")
		}
		f.Cursor = cursor
		page, next, err := r.List(ctx, testProject, f)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		for _, it := range page {
			if seen[it.ShortID] {
				t.Fatalf("duplicate short_id %d across pages", it.ShortID)
			}
			seen[it.ShortID] = true
			all = append(all, it.ShortID)
		}
		if next == "" {
			break
		}
		cursor = next
	}
	return all
}

func eq(t *testing.T, got, want []int64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestKeysetPaginationOrderedAndComplete(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	// short ids 1..5 with last_seen/times/users = id*100 → all descend 5..1.
	for i := int64(1); i <= 5; i++ {
		seedFull(t, db, i, i*100, i*100, i*100, "")
	}
	// Paging by 2 must reproduce the single-page order with no gaps/dupes.
	eq(t, collectPages(t, ctx, repo, ListFilter{Limit: 2}), []int64{5, 4, 3, 2, 1})
	eq(t, collectPages(t, ctx, repo, ListFilter{Limit: 2, Sort: SortEvents}), []int64{5, 4, 3, 2, 1})
	eq(t, collectPages(t, ctx, repo, ListFilter{Limit: 2, Sort: SortUsers}), []int64{5, 4, 3, 2, 1})
	eq(t, collectPages(t, ctx, repo, ListFilter{Limit: 3, Sort: SortFirstSeen}), []int64{5, 4, 3, 2, 1})
}

func TestKeysetPaginationHandlesTies(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	// Identical last_seen across all rows: the id tiebreaker must keep paging
	// exact (no duplicate, no skip) — the classic keyset-with-ties hazard.
	for i := int64(1); i <= 7; i++ {
		seedFull(t, db, i, 500, 1, 1, "")
	}
	got := collectPages(t, ctx, repo, ListFilter{Limit: 2})
	if len(got) != 7 {
		t.Fatalf("paged %d rows, want 7 unique", len(got))
	}
}

func TestOffsetFallbackPaginationComplete(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	// SortPriority uses offset pagination (computed CASE rank, not a stored
	// column); it must still page through everything.
	for i := int64(1); i <= 5; i++ {
		seedFull(t, db, i, i*100, 1, 1, "")
	}
	if got := collectPages(t, ctx, repo, ListFilter{Limit: 2, Sort: SortPriority}); len(got) != 5 {
		t.Fatalf("priority offset paging returned %d rows, want 5", len(got))
	}
}
