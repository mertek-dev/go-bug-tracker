package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func adminID(t *testing.T, s *Service) string {
	t.Helper()
	seedUser(t, s) // creates user@example.com (admin)
	u, err := s.repo.GetUserByEmail(context.Background(), "user@example.com")
	if err != nil {
		t.Fatalf("get admin: %v", err)
	}
	return u.ID
}

func TestOrgTokenCreateListRevoke(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	uid := adminID(t, s)

	raw, tok, err := s.CreateOrgToken(ctx, "ci-deploy", uid, nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !strings.HasPrefix(raw, "gbto_") {
		t.Errorf("raw = %q, want gbto_ prefix", raw)
	}

	list, err := s.ListOrgTokens(ctx)
	if err != nil || len(list) != 1 || list[0].Name != "ci-deploy" {
		t.Fatalf("list = %+v (err %v), want one 'ci-deploy'", list, err)
	}

	// A bearer org token authenticates as a synthetic admin principal, distinct
	// from any real user id.
	p, err := s.AuthenticateToken(ctx, raw)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if p.Role != RoleAdmin || !p.IsActive {
		t.Errorf("principal = %+v, want active admin", p)
	}
	if !strings.HasPrefix(p.ID, OrgTokenActorPrefix) {
		t.Errorf("principal id = %q, want %s prefix", p.ID, OrgTokenActorPrefix)
	}

	if err := s.RevokeOrgToken(ctx, tok.ID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := s.AuthenticateToken(ctx, raw); !errors.Is(err, ErrTokenNotFound) {
		t.Errorf("after revoke err = %v, want ErrTokenNotFound", err)
	}
}

func TestAuthenticateTokenPersonalVsOrg(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	uid := adminID(t, s)

	// Personal token → the real user.
	praw, _, err := s.CreateAPIToken(ctx, uid, "laptop", nil)
	if err != nil {
		t.Fatalf("create personal: %v", err)
	}
	pu, err := s.AuthenticateToken(ctx, praw)
	if err != nil || pu.ID != uid {
		t.Fatalf("personal principal = %+v (err %v), want the user", pu, err)
	}

	// Org token → a synthetic admin, never the same id as a real user.
	oraw, _, _ := s.CreateOrgToken(ctx, "ci", uid, nil)
	ou, err := s.AuthenticateToken(ctx, oraw)
	if err != nil || ou.ID == uid || ou.Role != RoleAdmin {
		t.Fatalf("org principal = %+v (err %v), want distinct admin", ou, err)
	}

	if _, err := s.AuthenticateToken(ctx, "gbt_garbage"); !errors.Is(err, ErrTokenNotFound) {
		t.Errorf("garbage err = %v, want ErrTokenNotFound", err)
	}
}

func TestPersonalTokenInactiveUserRejected(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	uid := adminID(t, s)
	praw, _, _ := s.CreateAPIToken(ctx, uid, "laptop", nil)

	if err := s.repo.SetActive(ctx, uid, false); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	// A valid personal token for an inactive user must be rejected, not fall
	// through to the org-token lookup.
	if _, err := s.AuthenticateToken(ctx, praw); !errors.Is(err, ErrUserInactive) {
		t.Errorf("err = %v, want ErrUserInactive", err)
	}
}
