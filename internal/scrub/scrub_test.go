package scrub

import (
	"encoding/json"
	"strings"
	"testing"
)

func scrubMap(t *testing.T, in map[string]any, cfg Config) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(in)
	out, err := Scrub(raw, cfg)
	if err != nil {
		t.Fatalf("scrub: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return m
}

func TestScrubDefaults(t *testing.T) {
	in := map[string]any{
		"message": "ok",
		"extra": map[string]any{
			"password":   "hunter2",
			"api_key":    "sk_live_abc",
			"safe_field": "keep me",
			"note":       "card 4111 1111 1111 1111 here",
		},
		"request": map[string]any{
			"url": "https://x.io/login",
			"headers": map[string]any{
				"Authorization": "Bearer xyz",
				"Cookie":        "sid=abc",
				"Content-Type":  "application/json",
			},
		},
		"user": map[string]any{"email": "a@x.io", "id": "u1"},
	}
	m := scrubMap(t, in, Config{Defaults: true})

	extra := m["extra"].(map[string]any)
	if extra["password"] != Marker || extra["api_key"] != Marker {
		t.Errorf("secrets not redacted: %+v", extra)
	}
	if extra["safe_field"] != "keep me" {
		t.Errorf("safe field clobbered: %v", extra["safe_field"])
	}
	if extra["note"] != Marker {
		t.Errorf("credit-card value not redacted: %v", extra["note"])
	}
	hdr := m["request"].(map[string]any)["headers"].(map[string]any)
	if hdr["Authorization"] != Marker || hdr["Cookie"] != Marker {
		t.Errorf("sensitive headers not redacted: %+v", hdr)
	}
	if hdr["Content-Type"] != "application/json" {
		t.Errorf("safe header clobbered: %v", hdr["Content-Type"])
	}
	// user identity preserved by default (used for users-affected)
	if m["user"].(map[string]any)["email"] != "a@x.io" {
		t.Errorf("default scrubbing should not redact user email")
	}
}

func TestScrubSensitiveSubtreeFullyRedacted(t *testing.T) {
	// a sensitive KEY whose value is an object → every leaf redacted, shape kept.
	in := map[string]any{
		"credentials": map[string]any{"user": "admin", "pass": "x", "nested": map[string]any{"k": "v"}},
	}
	m := scrubMap(t, in, Config{Defaults: true})
	cr := m["credentials"].(map[string]any)
	if cr["user"] != Marker || cr["pass"] != Marker {
		t.Errorf("subtree leaves not redacted: %+v", cr)
	}
	if cr["nested"].(map[string]any)["k"] != Marker {
		t.Errorf("nested subtree leaf not redacted")
	}
}

func TestScrubCustomFieldsAndRegex(t *testing.T) {
	in := map[string]any{
		"extra": map[string]any{"secret_sauce": "1234", "ticket": "ABC-9"},
	}
	m := scrubMap(t, in, Config{
		Defaults: false,
		Fields:   []string{"secret_sauce"},
		Regexes:  []string{`ABC-\d+`},
	})
	extra := m["extra"].(map[string]any)
	if extra["secret_sauce"] != Marker {
		t.Errorf("custom field not redacted: %v", extra["secret_sauce"])
	}
	if extra["ticket"] != Marker {
		t.Errorf("custom regex value not redacted: %v", extra["ticket"])
	}
}

func TestScrubNoopWhenDisabled(t *testing.T) {
	raw := []byte(`{"extra":{"password":"hunter2"}}`)
	out, err := Scrub(raw, Config{Defaults: false})
	if err != nil {
		t.Fatalf("scrub: %v", err)
	}
	if string(out) != string(raw) {
		t.Errorf("disabled scrub should be a no-op, got %s", out)
	}
}

func TestScrubInvalidJSONUnchanged(t *testing.T) {
	raw := []byte(`not json`)
	out, _ := Scrub(raw, Config{Defaults: true})
	if string(out) != string(raw) {
		t.Errorf("invalid JSON should pass through, got %s", out)
	}
}

func TestScrubArrays(t *testing.T) {
	in := map[string]any{
		"items": []any{
			map[string]any{"token": "t1", "name": "a"},
			map[string]any{"token": "t2", "name": "b"},
		},
	}
	m := scrubMap(t, in, Config{Defaults: true})
	items := m["items"].([]any)
	for _, it := range items {
		row := it.(map[string]any)
		if row["token"] != Marker {
			t.Errorf("token in array not redacted: %+v", row)
		}
		if !strings.HasPrefix(row["name"].(string), "") || row["name"] == Marker {
			t.Errorf("name in array clobbered: %+v", row)
		}
	}
}
