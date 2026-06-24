package digest

import (
	"context"
	"strings"
	"testing"
)

// staticResolver returns a fixed rewritten event, simulating source-map resolution.
type staticResolver struct {
	out     string
	changed bool
}

func (r staticResolver) ResolveEventJSON(_ context.Context, _ string, _ []byte) ([]byte, bool, error) {
	return []byte(r.out), r.changed, nil
}

func TestHandleJobAppliesResolverBeforeGrouping(t *testing.T) {
	s, db, pid := setup(t)
	// The resolver "demangles" the exception type; grouping + storage must use it.
	resolved := `{"event_id":"sm1","transaction":"GET /x","exception":{"values":[{"type":"OriginalError","value":"boom"}]}}`
	s.SetResolver(staticResolver{out: resolved, changed: true})

	raw := `{"event_id":"sm1","transaction":"GET /x","exception":{"values":[{"type":"a.min.js Error","value":"boom"}]}}`
	handle(t, s, pid, raw)

	var calcType, data string
	if err := db.QueryRow(`SELECT calculated_type FROM issues`).Scan(&calcType); err != nil {
		t.Fatalf("query issue: %v", err)
	}
	if calcType != "OriginalError" {
		t.Fatalf("issue grouped on %q, want resolved OriginalError", calcType)
	}
	if err := db.QueryRow(`SELECT data FROM events`).Scan(&data); err != nil {
		t.Fatalf("query event: %v", err)
	}
	if !strings.Contains(data, "OriginalError") {
		t.Fatalf("stored event should be the resolved JSON, got %q", data)
	}
}

func TestHandleJobResolverNoChangeKeepsRaw(t *testing.T) {
	s, db, pid := setup(t)
	s.SetResolver(staticResolver{out: "ignored", changed: false}) // changed=false → keep raw

	raw := `{"event_id":"sm2","transaction":"GET /y","exception":{"values":[{"type":"KeepError","value":"v"}]}}`
	handle(t, s, pid, raw)

	var calcType string
	_ = db.QueryRow(`SELECT calculated_type FROM issues`).Scan(&calcType)
	if calcType != "KeepError" {
		t.Fatalf("calc type = %q, want KeepError (raw kept)", calcType)
	}
}
