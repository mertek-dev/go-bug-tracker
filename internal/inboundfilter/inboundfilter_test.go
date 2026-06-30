package inboundfilter

import (
	"testing"

	"go-bug-tracker/internal/sentry"
)

func evWith(ua, url, release string) *sentry.Event {
	e := &sentry.Event{Release: release}
	if ua != "" || url != "" {
		e.Request = &sentry.Request{URL: url, Headers: sentry.Tags{"User-Agent": ua}}
	}
	return e
}

func TestMatch(t *testing.T) {
	exc := func(typ, val string) *sentry.Event {
		return &sentry.Event{Exception: &sentry.ExceptionInterface{
			Values: []sentry.Exception{{Type: typ, Value: val}},
		}}
	}

	cases := []struct {
		name       string
		ev         *sentry.Event
		cfg        Config
		wantDrop   bool
		wantReason string
	}{
		{"crawler dropped", evWith("Mozilla/5.0 (compatible; Googlebot/2.1)", "", ""), Config{Crawlers: true}, true, "crawler"},
		{"crawler off → kept", evWith("Googlebot/2.1", "", ""), Config{}, false, ""},
		{"legacy IE dropped", evWith("Mozilla/5.0 (Windows NT 6.1; Trident/7.0; rv:11.0)", "", ""), Config{LegacyBrowsers: true}, true, "legacy_browser"},
		{"modern browser kept", evWith("Mozilla/5.0 (Macintosh) Chrome/120", "", ""), Config{LegacyBrowsers: true, Crawlers: true}, false, ""},
		{"localhost url dropped", evWith("", "http://localhost:3000/app", ""), Config{Localhost: true}, true, "localhost"},
		{"127.0.0.1 dropped", evWith("", "http://127.0.0.1/x", ""), Config{Localhost: true}, true, "localhost"},
		{"public url kept", evWith("", "https://example.com/x", ""), Config{Localhost: true}, false, ""},
		{"release denylist", evWith("", "", "v1.2.3"), Config{Releases: []string{"v1.2.3"}}, true, "release"},
		{"release not listed", evWith("", "", "v1.2.4"), Config{Releases: []string{"v1.2.3"}}, false, ""},
		{"message regex (case-insensitive)", exc("ChunkLoadError", "Loading chunk 5 failed"), Config{Messages: []string{"chunk \\d+ failed"}}, true, "message"},
		{"message no match", exc("TypeError", "x is undefined"), Config{Messages: []string{"chunk failed"}}, false, ""},
		{"empty config keeps everything", evWith("Googlebot", "http://localhost/x", "v1"), Config{}, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			drop, reason := Match(tc.ev, tc.cfg)
			if drop != tc.wantDrop || reason != tc.wantReason {
				t.Fatalf("Match = (%v, %q), want (%v, %q)", drop, reason, tc.wantDrop, tc.wantReason)
			}
		})
	}
}
