package issues

import (
	"context"
	"reflect"
	"testing"
)

func TestTagValues(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	a := seedFull(t, db, 1, 100, 0, 0, "")
	b := seedFull(t, db, 2, 200, 0, 0, "")

	// browser: chrome seen 10x (across both issues), firefox 3x, safari 1x.
	mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'browser', 'chrome', 7, 0)`, a)
	mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'browser', 'chrome', 3, 0)`, b)
	mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'browser', 'firefox', 3, 0)`, a)
	mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'browser', 'safari', 1, 0)`, b)

	// Most-frequent first, aggregated across the project's issues.
	got, err := repo.TagValues(ctx, testProject, "browser", "", 10)
	if err != nil {
		t.Fatalf("TagValues: %v", err)
	}
	if !reflect.DeepEqual(got, []string{"chrome", "firefox", "safari"}) {
		t.Errorf("values = %v, want [chrome firefox safari]", got)
	}

	// Prefix filter.
	pf, _ := repo.TagValues(ctx, testProject, "browser", "f", 10)
	if !reflect.DeepEqual(pf, []string{"firefox"}) {
		t.Errorf("prefix f = %v, want [firefox]", pf)
	}

	// Unknown key → empty.
	none, _ := repo.TagValues(ctx, testProject, "nope", "", 10)
	if len(none) != 0 {
		t.Errorf("unknown key = %v, want empty", none)
	}

	// A LIKE-wildcard prefix is matched literally, not as a wildcard.
	mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'os', '100%pure', 1, 0)`, a)
	mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'os', 'linux', 1, 0)`, a)
	pct, _ := repo.TagValues(ctx, testProject, "os", "100%", 10)
	if !reflect.DeepEqual(pct, []string{"100%pure"}) {
		t.Errorf("prefix 100%% = %v, want [100%%pure] (wildcard escaped)", pct)
	}
}
