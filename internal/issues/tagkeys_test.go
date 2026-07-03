package issues

import (
	"context"
	"reflect"
	"testing"
)

func TestTagKeys(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	a := seedFull(t, db, 1, 100, 0, 0, "")
	b := seedFull(t, db, 2, 200, 0, 0, "")

	// browser seen most (11×), then os (4×), then region (2×). Empty values are ignored.
	mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'browser', 'chrome', 8, 0)`, a)
	mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'browser', 'firefox', 3, 0)`, b)
	mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'os', 'macos', 4, 0)`, a)
	mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'region', 'us-east', 2, 0)`, b)
	mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'blank', '', 9, 0)`, a)

	// Most-frequent first, aggregated across the project; empty-valued key excluded.
	got, err := repo.TagKeys(ctx, testProject, "", 50)
	if err != nil {
		t.Fatalf("TagKeys: %v", err)
	}
	if !reflect.DeepEqual(got, []string{"browser", "os", "region"}) {
		t.Errorf("keys = %v, want [browser os region]", got)
	}

	// Prefix filter on the key name.
	pf, _ := repo.TagKeys(ctx, testProject, "b", 50)
	if !reflect.DeepEqual(pf, []string{"browser"}) {
		t.Errorf("prefix b = %v, want [browser]", pf)
	}

	// Unknown project → empty.
	none, _ := repo.TagKeys(ctx, "no-such-project", "", 50)
	if len(none) != 0 {
		t.Errorf("unknown project = %v, want empty", none)
	}
}
