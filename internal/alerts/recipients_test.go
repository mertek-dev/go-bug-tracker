package alerts

import (
	"context"
	"testing"
)

func TestEmailRecipients(t *testing.T) {
	ctx := context.Background()
	usersByID := map[string]string{
		"u1": "u1@x.io",
		"u2": "u2@x.io",
		"u3": "u3@x.io",
	}
	teamMembers := map[string][]string{
		"t1": {"u2@x.io", "u3@x.io"},
	}
	s := NewService(Config{
		Members: func(context.Context) ([]string, error) {
			return []string{"all1@x.io", "all2@x.io"}, nil
		},
		UserEmails: func(_ context.Context, ids []string) ([]string, error) {
			out := []string{}
			for _, id := range ids {
				if e, ok := usersByID[id]; ok {
					out = append(out, e)
				}
			}
			return out, nil
		},
		TeamEmails: func(_ context.Context, teamIDs []string) ([]string, error) {
			out := []string{}
			for _, id := range teamIDs {
				out = append(out, teamMembers[id]...)
			}
			return out, nil
		},
	})

	cases := []struct {
		name string
		cfg  EmailConfig
		want []string
	}{
		{"empty falls back to all members", EmailConfig{}, []string{"all1@x.io", "all2@x.io"}},
		{"members flag", EmailConfig{Members: true}, []string{"all1@x.io", "all2@x.io"}},
		{"explicit recipients only", EmailConfig{Recipients: []string{"a@x.io"}}, []string{"a@x.io"}},
		{"user ids only (no all-members)", EmailConfig{UserIDs: []string{"u1", "u3"}}, []string{"u1@x.io", "u3@x.io"}},
		{"team ids only", EmailConfig{TeamIDs: []string{"t1"}}, []string{"u2@x.io", "u3@x.io"}},
		{
			"union deduped, case-insensitive",
			EmailConfig{Recipients: []string{"U2@x.io"}, UserIDs: []string{"u1", "u2"}, TeamIDs: []string{"t1"}},
			// U2@x.io first; u2 (dup) + u3 from team add only u1@/u3@ new.
			[]string{"U2@x.io", "u1@x.io", "u3@x.io"},
		},
		{
			"members + targeting unions both",
			EmailConfig{Members: true, UserIDs: []string{"u1"}},
			[]string{"all1@x.io", "all2@x.io", "u1@x.io"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := s.emailRecipients(ctx, tc.cfg)
			if err != nil {
				t.Fatalf("emailRecipients: %v", err)
			}
			if !equalStrings(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
