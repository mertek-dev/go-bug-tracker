package issues

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// Pure parser: structure (AND/OR/NOT/parens) + bound args, no DB.
func TestParseSearchSQL(t *testing.T) {
	t.Run("implicit AND", func(t *testing.T) {
		frag, args := parseSearchSQL("a:b c:d", 0)
		if !strings.Contains(frag, " AND ") || strings.Contains(frag, " OR ") {
			t.Errorf("frag = %q, want AND join", frag)
		}
		if !reflect.DeepEqual(args, []any{"a", "b", "c", "d"}) {
			t.Errorf("args = %v", args)
		}
	})
	t.Run("OR", func(t *testing.T) {
		frag, args := parseSearchSQL("a:b OR c:d", 0)
		if !strings.Contains(frag, " OR ") {
			t.Errorf("frag = %q, want OR", frag)
		}
		if !reflect.DeepEqual(args, []any{"a", "b", "c", "d"}) {
			t.Errorf("args = %v", args)
		}
	})
	t.Run("negation", func(t *testing.T) {
		frag, args := parseSearchSQL("!a:b", 0)
		if !strings.HasPrefix(frag, "NOT (") {
			t.Errorf("frag = %q, want NOT(...)", frag)
		}
		if !reflect.DeepEqual(args, []any{"a", "b"}) {
			t.Errorf("args = %v", args)
		}
	})
	t.Run("precedence: OR looser than AND", func(t *testing.T) {
		// a:b OR c:d e:f  ==  a:b OR (c:d AND e:f): an OR whose right side is a
		// parenthesized AND group.
		frag, _ := parseSearchSQL("a:b OR c:d e:f", 0)
		or := strings.Index(frag, " OR ")
		if or < 0 || !strings.Contains(frag[or:], " AND ") {
			t.Errorf("frag = %q, want OR over an AND group", frag)
		}
	})
	t.Run("parentheses regroup", func(t *testing.T) {
		// (a:b OR c:d) e:f  →  AND at the top, OR nested.
		frag, _ := parseSearchSQL("(a:b OR c:d) e:f", 0)
		if !strings.HasPrefix(frag, "((") || !strings.Contains(frag, " OR ") {
			t.Errorf("frag = %q, want a top-level AND with a nested OR", frag)
		}
	})
	t.Run("is: predicates", func(t *testing.T) {
		f1, a1 := parseSearchSQL("is:resolved", 0)
		if f1 != "issues.status = ?" || !reflect.DeepEqual(a1, []any{"resolved"}) {
			t.Errorf("is:resolved = %q %v", f1, a1)
		}
		f2, _ := parseSearchSQL("is:unassigned", 0)
		if f2 != "issues.assignee_id IS NULL" {
			t.Errorf("is:unassigned = %q", f2)
		}
		f3, a3 := parseSearchSQL("is:archived", 0)
		if f3 != "issues.status = ?" || !reflect.DeepEqual(a3, []any{"ignored"}) {
			t.Errorf("is:archived = %q %v (want ignored alias)", f3, a3)
		}
	})
	t.Run("empty", func(t *testing.T) {
		if f, _ := parseSearchSQL("   ", 0); f != "" {
			t.Errorf("empty query frag = %q", f)
		}
	})
}

func TestDateAndNumberPredicates(t *testing.T) {
	const now = int64(1_700_000_000_000)
	const hour, day = int64(3_600_000), int64(86_400_000)
	cases := []struct {
		q       string
		wantSQL string
		wantArg any
	}{
		{"age:-24h", "issues.first_seen >= ?", now - 24*hour},     // newer than 24h
		{"age:+7d", "issues.first_seen <= ?", now - 7*day},        // older than 7d
		{"age:>24h", "issues.first_seen <= ?", now - 24*hour},     // older
		{"age:<24h", "issues.first_seen >= ?", now - 24*hour},     // younger
		{"lastSeen:-1h", "issues.last_seen >= ?", now - hour},     // recently seen
		{"timestamp:+30d", "issues.last_seen <= ?", now - 30*day}, // not seen in 30d
		{"timesSeen:>100", "issues.times_seen > ?", int64(100)},   // operator
		{"userCount:>=5", "issues.users_seen >= ?", int64(5)},     // operator
		{"timesSeen:10", "issues.times_seen >= ?", int64(10)},     // bare → >=
	}
	for _, c := range cases {
		frag, args := parseSearchSQL(c.q, now)
		if frag != c.wantSQL || len(args) != 1 || args[0] != c.wantArg {
			t.Errorf("%s → %q %v, want %q [%v]", c.q, frag, args, c.wantSQL, c.wantArg)
		}
	}
	// Unparseable relative/number → lenient no-op.
	if f, _ := parseSearchSQL("age:soon", now); f != "1=1" {
		t.Errorf("age:soon → %q, want 1=1", f)
	}
}

func TestDateNumberList(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	now := int64(1_700_000_000_000)
	hour, day := int64(3_600_000), int64(86_400_000)
	// A: 1h old, 5 events, 2 users.  B: 10 days old, 500 events, 60 users.
	a := seedFull(t, db, 1, now-hour, 5, 2, "")
	b := seedFull(t, db, 2, now-10*day, 500, 60, "")
	_ = a
	_ = b
	q := func(query string) []int64 {
		got, _, err := repo.List(ctx, testProject, ListFilter{Query: query, NowMS: now})
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return shortIDsOf(got)
	}
	chk := func(name, query string, want []int64) {
		got := q(query)
		set := map[int64]bool{}
		for _, g := range got {
			set[g] = true
		}
		ok := len(got) == len(want)
		for _, w := range want {
			ok = ok && set[w]
		}
		if !ok {
			t.Errorf("%s (%q) = %v, want %v", name, query, got, want)
		}
	}
	chk("recent", "age:-24h", []int64{1})
	chk("old", "age:+7d", []int64{2})
	chk("high volume", "timesSeen:>100", []int64{2})
	chk("many users", "userCount:>=60", []int64{2})
	chk("recent and busy", "age:-24h timesSeen:>1", []int64{1})
	chk("old OR many users", "age:+7d OR userCount:>=60", []int64{2})
}

// Integration: boolean queries over seeded tag data via repo.List.
func TestBooleanGrammarList(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	ids := []string{}
	for i := int64(1); i <= 4; i++ {
		ids = append(ids, seedFull(t, db, i, i*100, 0, 0, ""))
	}
	tag := func(id, k, v string) {
		mustExec(t, db, `INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, ?, ?, 1, 0)`, id, k, v)
	}
	// #1 chrome/error  #2 firefox/error  #3 safari/warning  #4 chrome/warning
	tag(ids[0], "browser", "chrome")
	tag(ids[0], "level", "error")
	tag(ids[1], "browser", "firefox")
	tag(ids[1], "level", "error")
	tag(ids[2], "browser", "safari")
	tag(ids[2], "level", "warning")
	tag(ids[3], "browser", "chrome")
	tag(ids[3], "level", "warning")

	cases := []struct {
		name  string
		query string
		want  []int64
	}{
		{"or", "browser:chrome OR browser:firefox", []int64{1, 2, 4}},
		{"explicit and", "browser:chrome AND level:warning", []int64{4}},
		{"implicit and", "browser:chrome level:warning", []int64{4}},
		{"parens then and", "(browser:chrome OR browser:firefox) level:error", []int64{1, 2}},
		{"precedence", "browser:firefox level:warning OR browser:chrome", []int64{1, 4}},
		{"negation", "!browser:chrome", []int64{2, 3}},
		{"or of levels", "level:error OR level:warning", []int64{1, 2, 3, 4}},
	}
	for _, c := range cases {
		got, _, err := repo.List(ctx, testProject, ListFilter{Query: c.query, Sort: SortFirstSeen})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		// seedFull last_seen ascending with short id; SortFirstSeen is DESC, so
		// compare as a set.
		set := map[int64]bool{}
		for _, it := range got {
			set[it.ShortID] = true
		}
		if len(set) != len(c.want) {
			t.Errorf("%s: got %v, want %v", c.name, shortIDsOf(got), c.want)
			continue
		}
		for _, w := range c.want {
			if !set[w] {
				t.Errorf("%s: got %v, want %v", c.name, shortIDsOf(got), c.want)
				break
			}
		}
	}
}
