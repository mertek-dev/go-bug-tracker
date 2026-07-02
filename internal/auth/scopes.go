package auth

import "strings"

// Token permission scopes, modeled on Sentry's auth-token scopes. They restrict
// what a *bearer* principal (personal or organization API token) may do; session
// logins are governed by role, not scopes. Scopes only ever narrow a principal —
// a member's personal token can never exceed the member's role, and a scoped org
// token can never exceed admin.
//
// A principal with an EMPTY scope set is treated as UNRESTRICTED. This preserves
// the behavior of tokens minted before scopes existed (and of session logins,
// whose User.Scopes is nil).
const (
	ScopeEventRead  = "event:read"
	ScopeEventWrite = "event:write"
	ScopeEventAdmin = "event:admin"

	ScopeProjectRead     = "project:read"
	ScopeProjectWrite    = "project:write"
	ScopeProjectAdmin    = "project:admin"
	ScopeProjectReleases = "project:releases"

	ScopeOrgRead  = "org:read"
	ScopeOrgWrite = "org:write"
	ScopeOrgAdmin = "org:admin"
)

// AllScopes is the canonical catalog offered when minting a token, in display
// order (grouped by domain). Any scope not in this set is rejected at creation.
var AllScopes = []string{
	ScopeEventRead, ScopeEventWrite, ScopeEventAdmin,
	ScopeProjectRead, ScopeProjectWrite, ScopeProjectAdmin, ScopeProjectReleases,
	ScopeOrgRead, ScopeOrgWrite, ScopeOrgAdmin,
}

// scopeImplications maps a granted scope to the additional scopes it satisfies.
// e.g. holding event:admin also grants event:write and event:read; project:write
// also covers project:releases (a writer can release). The relation is applied
// transitively by ExpandScopes.
var scopeImplications = map[string][]string{
	ScopeEventAdmin:   {ScopeEventWrite, ScopeEventRead},
	ScopeEventWrite:   {ScopeEventRead},
	ScopeProjectAdmin: {ScopeProjectWrite, ScopeProjectRead, ScopeProjectReleases},
	ScopeProjectWrite: {ScopeProjectRead, ScopeProjectReleases},
	ScopeOrgAdmin:     {ScopeOrgWrite, ScopeOrgRead},
	ScopeOrgWrite:     {ScopeOrgRead},
}

var validScope = func() map[string]struct{} {
	m := make(map[string]struct{}, len(AllScopes))
	for _, s := range AllScopes {
		m[s] = struct{}{}
	}
	return m
}()

// ValidScope reports whether s is a recognized scope.
func ValidScope(s string) bool {
	_, ok := validScope[s]
	return ok
}

// SanitizeScopes trims, lowercases, dedupes, and drops unrecognized scopes,
// preserving catalog order. Used when minting a token so only valid scopes are
// persisted.
func SanitizeScopes(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	for _, s := range in {
		s = strings.ToLower(strings.TrimSpace(s))
		if ValidScope(s) {
			seen[s] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for _, s := range AllScopes {
		if _, ok := seen[s]; ok {
			out = append(out, s)
		}
	}
	return out
}

// ExpandScopes returns the full set a principal effectively holds, applying the
// implication graph transitively.
func ExpandScopes(granted []string) map[string]struct{} {
	out := make(map[string]struct{}, len(granted)*2)
	var add func(s string)
	add = func(s string) {
		if _, ok := out[s]; ok {
			return
		}
		out[s] = struct{}{}
		for _, imp := range scopeImplications[s] {
			add(imp)
		}
	}
	for _, s := range granted {
		add(strings.ToLower(strings.TrimSpace(s)))
	}
	return out
}

// HasAnyScope reports whether a principal holding `granted` scopes satisfies at
// least one of `need`. An empty `granted` set is UNRESTRICTED (legacy tokens and
// session principals) and always passes. An empty `need` also passes.
func HasAnyScope(granted, need []string) bool {
	if len(granted) == 0 || len(need) == 0 {
		return true
	}
	have := ExpandScopes(granted)
	for _, n := range need {
		if _, ok := have[n]; ok {
			return true
		}
	}
	return false
}

// joinScopes / splitScopes marshal a scope slice to/from the comma-separated
// column form used by the repository.
func joinScopes(scopes []string) string { return strings.Join(scopes, ",") }

func splitScopes(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
