package issues

import (
	"context"
	"reflect"
	"testing"

	"go-bug-tracker/internal/ids"
)

func TestSplitAssigned(t *testing.T) {
	cases := []struct {
		q        string
		wantRest string
		wantToks []AssignToken
	}{
		{"assigned:me browser:chrome", "browser:chrome", []AssignToken{{"me", false}}},
		{"!assigned:Alice", "", []AssignToken{{"alice", true}}},
		{"-assigned:none undefined", "undefined", []AssignToken{{"none", true}}},
		{"boom is:unresolved", "boom is:unresolved", nil},
		{"assigned:a@b.com assigned:me", "", []AssignToken{{"a@b.com", false}, {"me", false}}},
	}
	for _, c := range cases {
		rest, toks := SplitAssigned(c.q)
		if rest != c.wantRest || !reflect.DeepEqual(toks, c.wantToks) {
			t.Errorf("SplitAssigned(%q) = (%q, %+v), want (%q, %+v)", c.q, rest, toks, c.wantRest, c.wantToks)
		}
	}
}

func TestSearchGrammar(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()

	// A: unresolved, browser:chrome, assigned to user U.
	// B: resolved, browser:firefox, unassigned.
	// C: unresolved/escalating, browser:chrome, unassigned.
	a := seedFull(t, db, 1, 300, 0, 0, "")
	b := seedFull(t, db, 2, 200, 0, 0, "")
	c := seedFull(t, db, 3, 100, 0, 0, "")

	uid := ids.New()
	mustExec(t, db, `INSERT INTO users (id, email, password_hash, display_name, role, is_active, created_at) VALUES (?, 'u@x.com', 'h', 'Uma', 'member', 1, 0)`, uid)
	mustExec(t, db, `UPDATE issues SET assignee_id=? WHERE id=?`, uid, a)
	mustExec(t, db, `UPDATE issues SET status='resolved' WHERE id=?`, b)
	mustExec(t, db, `UPDATE issues SET substatus='escalating' WHERE id=?`, c)
	for _, id := range []string{a, c} {
		mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'browser', 'chrome', 1, 0)`, id)
	}
	mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'browser', 'firefox', 1, 0)`, b)

	cases := []struct {
		name string
		f    ListFilter
		want []int64
	}{
		{"is:resolved", ListFilter{Query: "is:resolved"}, []int64{2}},
		{"is:escalating", ListFilter{Query: "is:escalating"}, []int64{3}},
		{"tag include", ListFilter{Query: "browser:chrome"}, []int64{1, 3}},
		{"tag exclude", ListFilter{Query: "!browser:chrome"}, []int64{2}},
		{"unassigned", ListFilter{Unassigned: true}, []int64{2, 3}},
		{"assigned any", ListFilter{AssignedAny: true}, []int64{1}},
		{"assigned to U", ListFilter{AssignedTo: uid}, []int64{1}},
		{"assigned not U", ListFilter{AssignedNot: uid}, []int64{2, 3}},
		{"is:assigned via query", ListFilter{Query: "is:assigned"}, []int64{1}},
		{"combined exclude + unassigned", ListFilter{Query: "!browser:chrome", Unassigned: true}, []int64{2}},
	}
	for _, tc := range cases {
		got, _, err := repo.List(ctx, testProject, tc.f)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if ids := shortIDsOf(got); !reflect.DeepEqual(ids, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, ids, tc.want)
		}
	}
}
