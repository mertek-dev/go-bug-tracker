package auth

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestSanitizeScopes(t *testing.T) {
	got := SanitizeScopes([]string{"EVENT:READ ", "bogus", "project:write", "event:read"})
	// Deduped, lowercased, invalid dropped, catalog order.
	want := []string{"event:read", "project:write"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SanitizeScopes = %v, want %v", got, want)
	}
	if SanitizeScopes(nil) != nil && len(SanitizeScopes(nil)) != 0 {
		t.Errorf("SanitizeScopes(nil) should be empty")
	}
}

func TestHasAnyScopeHierarchy(t *testing.T) {
	cases := []struct {
		name    string
		granted []string
		need    []string
		want    bool
	}{
		{"empty granted is unrestricted", nil, []string{ScopeOrgAdmin}, true},
		{"empty need passes", []string{ScopeEventRead}, nil, true},
		{"admin implies write", []string{ScopeEventAdmin}, []string{ScopeEventWrite}, true},
		{"admin implies read", []string{ScopeEventAdmin}, []string{ScopeEventRead}, true},
		{"write does not imply admin", []string{ScopeEventWrite}, []string{ScopeEventAdmin}, false},
		{"write implies releases", []string{ScopeProjectWrite}, []string{ScopeProjectReleases}, true},
		{"releases does not imply write", []string{ScopeProjectReleases}, []string{ScopeProjectWrite}, false},
		{"read only cannot write", []string{ScopeEventRead}, []string{ScopeEventWrite}, false},
		{"OR across needs", []string{ScopeProjectReleases}, []string{ScopeProjectWrite, ScopeProjectReleases}, true},
		{"cross-domain isolation", []string{ScopeProjectAdmin}, []string{ScopeEventWrite}, false},
		{"org admin implies org read", []string{ScopeOrgAdmin}, []string{ScopeOrgRead}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := HasAnyScope(tc.granted, tc.need); got != tc.want {
				t.Errorf("HasAnyScope(%v, %v) = %v, want %v", tc.granted, tc.need, got, tc.want)
			}
		})
	}
}

// A scoped token round-trips its scopes through persistence and onto the
// authenticated principal.
func TestTokenScopesRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	uid := adminID(t, s)

	praw, _, err := s.CreateAPIToken(ctx, uid, "readonly", []string{"event:read", "bogus"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	pu, err := s.AuthenticateToken(ctx, praw)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if !reflect.DeepEqual(pu.Scopes, []string{"event:read"}) {
		t.Errorf("personal principal scopes = %v, want [event:read]", pu.Scopes)
	}

	oraw, _, err := s.CreateOrgToken(ctx, "ci", uid, []string{"project:releases"})
	if err != nil {
		t.Fatalf("create org: %v", err)
	}
	ou, err := s.AuthenticateToken(ctx, oraw)
	if err != nil {
		t.Fatalf("authenticate org: %v", err)
	}
	if !reflect.DeepEqual(ou.Scopes, []string{"project:releases"}) {
		t.Errorf("org principal scopes = %v, want [project:releases]", ou.Scopes)
	}
	// Legacy behavior: a token created with no scopes is unrestricted (nil).
	nraw, _, _ := s.CreateOrgToken(ctx, "legacy", uid, nil)
	nu, _ := s.AuthenticateToken(ctx, nraw)
	if len(nu.Scopes) != 0 || !HasAnyScope(nu.Scopes, []string{ScopeOrgAdmin}) {
		t.Errorf("no-scope token should be unrestricted, scopes=%v", nu.Scopes)
	}
}

// Token values must be "<prefix>_<base62>" — exactly one underscore (after the
// prefix) and no '-' in the random body.
func TestTokenValueIsAlphanumeric(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	uid := adminID(t, s)

	praw, _, _ := s.CreateAPIToken(ctx, uid, "t", nil)
	oraw, _, _ := s.CreateOrgToken(ctx, "t", uid, nil)

	for prefix, raw := range map[string]string{"gbt_": praw, "gbto_": oraw} {
		body, ok := strings.CutPrefix(raw, prefix)
		if !ok {
			t.Fatalf("%q missing prefix %q", raw, prefix)
		}
		if strings.ContainsAny(body, "_-") {
			t.Errorf("token body %q contains '_' or '-'", body)
		}
		for _, r := range body {
			isAlnum := (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
			if !isAlnum {
				t.Errorf("token body %q has non-alphanumeric %q", body, r)
			}
		}
	}
}

func TestJoinSplitScopes(t *testing.T) {
	if got := joinScopes([]string{"a", "b"}); got != "a,b" {
		t.Errorf("joinScopes = %q", got)
	}
	if got := splitScopes(" a , ,b "); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("splitScopes = %v", got)
	}
	if got := splitScopes(""); got != nil {
		t.Errorf("splitScopes(\"\") = %v, want nil", got)
	}
	if !strings.Contains(joinScopes(AllScopes), ScopeOrgAdmin) {
		t.Errorf("joinScopes(AllScopes) missing org:admin")
	}
}
