package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestInviteAndAccept(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	admin, _ := s.Setup(ctx, "admin@example.com", "supersecret", "Admin")

	inv, err := s.Invite(ctx, "Dev@Example.com", RoleMember, admin.ID)
	if err != nil {
		t.Fatalf("Invite: %v", err)
	}
	if inv.Email != "dev@example.com" || inv.Token == "" || inv.Role != RoleMember {
		t.Fatalf("invite = %+v", inv)
	}

	// Inviting an email that already has an account is rejected.
	if _, err := s.Invite(ctx, "admin@example.com", RoleMember, admin.ID); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("invite existing email err = %v, want ErrEmailTaken", err)
	}

	// Accept → creates an active user with the invited role and a session.
	sess, u, err := s.AcceptInvitation(ctx, inv.Token, "Dev", "devsecret1", "agent", "1.2.3.4")
	if err != nil {
		t.Fatalf("AcceptInvitation: %v", err)
	}
	if !u.IsActive || u.Role != RoleMember || u.Email != "dev@example.com" || sess.ID == "" {
		t.Fatalf("accepted user = %+v sess=%+v", u, sess)
	}
	if _, _, err := s.Login(ctx, "dev@example.com", "devsecret1", "", "", ""); err != nil {
		t.Fatalf("login after accept: %v", err)
	}
	// Token is single-use.
	if _, _, err := s.AcceptInvitation(ctx, inv.Token, "X", "whatever1", "", ""); !errors.Is(err, ErrInvitationNotFound) {
		t.Fatalf("reuse token err = %v, want ErrInvitationNotFound", err)
	}
}

func TestInviteReplacesPending(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	admin, _ := s.Setup(ctx, "admin@example.com", "supersecret", "")
	a, _ := s.Invite(ctx, "dev@example.com", RoleMember, admin.ID)
	b, _ := s.Invite(ctx, "dev@example.com", RoleAdmin, admin.ID) // re-invite

	pending, _ := s.ListInvitations(ctx)
	if len(pending) != 1 {
		t.Fatalf("pending = %d, want 1 (re-invite replaces)", len(pending))
	}
	// Old token no longer valid; new one is.
	if _, err := s.GetInvitation(ctx, a.Token); !errors.Is(err, ErrInvitationNotFound) {
		t.Fatalf("old token err = %v, want ErrInvitationNotFound", err)
	}
	if _, err := s.GetInvitation(ctx, b.Token); err != nil {
		t.Fatalf("new token: %v", err)
	}
}

func TestInviteExpired(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	admin, _ := s.Setup(ctx, "admin@example.com", "supersecret", "")
	inv, _ := s.Invite(ctx, "dev@example.com", RoleMember, admin.ID)
	s.now = func() time.Time { return time.Now().Add(InvitationTTL + time.Hour) }
	if _, err := s.GetInvitation(ctx, inv.Token); !errors.Is(err, ErrInvitationExpired) {
		t.Fatalf("err = %v, want ErrInvitationExpired", err)
	}
}

func TestLastAdminGuards(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	admin, _ := s.Setup(ctx, "admin@example.com", "supersecret", "")
	member, _ := s.createUser(ctx, "dev@example.com", "supersecret", "Dev", RoleMember)

	// Demote the only admin → blocked.
	if err := s.SetRole(ctx, admin.ID, admin.ID, RoleMember); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("demote last admin err = %v, want ErrLastAdmin", err)
	}
	// Deactivate / remove yourself → blocked.
	if err := s.SetActive(ctx, admin.ID, admin.ID, false); !errors.Is(err, ErrSelfTarget) {
		t.Fatalf("deactivate self err = %v, want ErrSelfTarget", err)
	}
	if err := s.RemoveMember(ctx, admin.ID, admin.ID); !errors.Is(err, ErrSelfTarget) {
		t.Fatalf("remove self err = %v, want ErrSelfTarget", err)
	}

	// Promote the member → now two admins, demoting the original is allowed.
	if err := s.SetRole(ctx, admin.ID, member.ID, RoleAdmin); err != nil {
		t.Fatalf("promote: %v", err)
	}
	if err := s.SetRole(ctx, member.ID, admin.ID, RoleMember); err != nil {
		t.Fatalf("demote with 2 admins: %v", err)
	}
}

func TestRemoveMember(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	admin, _ := s.Setup(ctx, "admin@example.com", "supersecret", "")
	member, _ := s.createUser(ctx, "dev@example.com", "supersecret", "Dev", RoleMember)

	if err := s.RemoveMember(ctx, admin.ID, member.ID); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}
	if _, err := s.GetUser(ctx, member.ID); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("user should be gone, err = %v", err)
	}
	members, _ := s.ListMembers(ctx)
	if len(members) != 1 {
		t.Fatalf("members = %d, want 1", len(members))
	}
}
