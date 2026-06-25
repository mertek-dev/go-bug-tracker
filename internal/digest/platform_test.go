package digest

import (
	"testing"

	"go-bug-tracker/internal/sentry"
)

func TestDerivePlatform(t *testing.T) {
	cases := []struct {
		name     string
		sdk      string
		platform string
		want     string
	}{
		{"nextjs SDK → framework id", "sentry.javascript.nextjs", "javascript", "javascript-nextjs"},
		{"react SDK → framework id", "sentry.javascript.react", "javascript", "javascript-react"},
		{"node SDK falls back to event platform", "sentry.javascript.node", "node", "node"},
		{"django SDK → framework id", "sentry.python.django", "python", "python-django"},
		{"unknown SDK falls back", "sentry.javascript.someframework", "javascript", "javascript"},
		{"case-insensitive SDK name", "Sentry.JavaScript.NextJS", "javascript", "javascript-nextjs"},
		{"empty event platform stays empty", "", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := &sentry.Event{Platform: c.platform}
			if c.sdk != "" {
				e.SDK = &sentry.SDK{Name: c.sdk}
			}
			if got := derivePlatform(e); got != c.want {
				t.Fatalf("derivePlatform(sdk=%q, platform=%q) = %q, want %q", c.sdk, c.platform, got, c.want)
			}
		})
	}

	// nil SDK → event platform.
	if got := derivePlatform(&sentry.Event{Platform: "go"}); got != "go" {
		t.Fatalf("nil SDK = %q, want go", got)
	}
}
