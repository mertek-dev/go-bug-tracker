package issues

import (
	"context"
	"database/sql"
	"testing"
)

func seedTag(t *testing.T, db *sql.DB, issueID, key, value string, seen int64) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, ?, ?, ?, 0)`,
		issueID, key, value, seen); err != nil {
		t.Fatalf("seed tag %s:%s: %v", key, value, err)
	}
}

func TestTagDistribution(t *testing.T) {
	r, db := newRepo(t)
	ctx := context.Background()
	// browser (total 100, 3 values) outranks environment (total 50, 1 value).
	seedTag(t, db, "i1", "browser", "Chrome", 62)
	seedTag(t, db, "i1", "browser", "Firefox", 23)
	seedTag(t, db, "i1", "browser", "Safari", 15)
	seedTag(t, db, "i1", "environment", "production", 50)
	seedTag(t, db, "i1", "other", "x", 1) // a different issue's tag must not leak
	seedTag(t, db, "i2", "browser", "Edge", 99)

	keys, err := r.TagDistribution(ctx, "i1", 2)
	if err != nil {
		t.Fatalf("tag distribution: %v", err)
	}
	if len(keys) != 3 {
		t.Fatalf("want 3 keys, got %d (%+v)", len(keys), keys)
	}
	// Ordered by total desc → browser (100) first.
	br := keys[0]
	if br.Key != "browser" || br.Total != 100 || br.Unique != 3 {
		t.Fatalf("browser key = %+v, want total 100 / unique 3", br)
	}
	if len(br.Values) != 2 { // top=2 truncates Safari
		t.Fatalf("browser values = %d, want 2 (top truncation)", len(br.Values))
	}
	if br.Values[0].Value != "Chrome" || br.Values[0].Count != 62 {
		t.Errorf("top value = %+v, want Chrome/62", br.Values[0])
	}
	if br.Values[0].Pct < 61.9 || br.Values[0].Pct > 62.1 {
		t.Errorf("Chrome pct = %.2f, want ~62", br.Values[0].Pct)
	}
	if br.Values[1].Value != "Firefox" {
		t.Errorf("2nd value = %s, want Firefox", br.Values[1].Value)
	}

	// environment is single-value → 100%.
	var env *TagKey
	for i := range keys {
		if keys[i].Key == "environment" {
			env = &keys[i]
		}
	}
	if env == nil || len(env.Values) != 1 || env.Values[0].Pct != 100 {
		t.Errorf("environment = %+v, want one value at 100%%", env)
	}

	// i2's tag did not leak.
	for _, k := range keys {
		for _, v := range k.Values {
			if v.Value == "Edge" {
				t.Error("cross-issue tag leaked into i1 distribution")
			}
		}
	}
}
