package sentry

import "testing"

func TestDerivedTags(t *testing.T) {
	raw := []byte(`{
		"event_id": "abc",
		"transaction": "GET /api/orders",
		"server_name": "web-01",
		"request": {"url": "https://shop.example.com/checkout", "method": "POST"},
		"sdk": {"name": "sentry.javascript.nextjs", "version": "10.1.0"},
		"user": {"id": "u42", "email": "kai@example.com", "username": "kai"},
		"contexts": {
			"browser": {"name": "Chrome", "version": "120.0"},
			"os": {"name": "Mac OS X", "version": "14.5"},
			"runtime": {"name": "node", "version": "20.11"},
			"device": {"family": "Apple", "model": "MacBookPro18,1", "brand": "Apple", "arch": "arm64"}
		}
	}`)
	e, err := ParseEvent(raw)
	if err != nil {
		t.Fatalf("ParseEvent: %v", err)
	}
	got := e.DerivedTags()
	want := map[string]string{
		"transaction":   "GET /api/orders",
		"server_name":   "web-01",
		"url":           "https://shop.example.com/checkout",
		"http.method":   "POST",
		"sdk.name":      "sentry.javascript.nextjs",
		"sdk.version":   "10.1.0",
		"user.id":       "u42",
		"user.email":    "kai@example.com",
		"user.username": "kai",
		"browser":       "Chrome 120.0",
		"browser.name":  "Chrome",
		"os":            "Mac OS X 14.5",
		"os.name":       "Mac OS X",
		"runtime":       "node 20.11",
		"runtime.name":  "node",
		"device":        "MacBookPro18,1",
		"device.family": "Apple",
		"device.brand":  "Apple",
		"device.arch":   "arm64",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("DerivedTags[%q] = %q, want %q", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("DerivedTags has %d keys, want %d: %v", len(got), len(want), got)
	}
}

func TestDerivedTagsEmpty(t *testing.T) {
	// A bare error event with no contexts/request/user/sdk yields no derived tags.
	e, err := ParseEvent([]byte(`{"event_id":"x","level":"error"}`))
	if err != nil {
		t.Fatalf("ParseEvent: %v", err)
	}
	if got := e.DerivedTags(); len(got) != 0 {
		t.Errorf("DerivedTags = %v, want empty", got)
	}
}

func TestVersionContextLabel(t *testing.T) {
	cases := []struct {
		vc   *VersionContext
		want string
	}{
		{nil, ""},
		{&VersionContext{Name: "Chrome", Version: "120"}, "Chrome 120"},
		{&VersionContext{Name: "Firefox"}, "Firefox"},
		{&VersionContext{Version: "1.2"}, "1.2"},
	}
	for _, c := range cases {
		if got := c.vc.Label(); got != c.want {
			t.Errorf("Label(%+v) = %q, want %q", c.vc, got, c.want)
		}
	}
}
