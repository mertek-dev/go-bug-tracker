package http

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/auth"
)

type memberView struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	IsActive    bool   `json:"is_active"`
	CreatedAt   string `json:"created_at"`
}

func toMemberView(u *auth.User) memberView {
	return memberView{
		ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Role: u.Role,
		IsActive: u.IsActive, CreatedAt: u.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type inviteView struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	Token     string `json:"token"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
}

func toInviteView(inv *auth.Invitation) inviteView {
	return inviteView{
		ID: inv.ID, Email: inv.Email, Role: inv.Role, Token: inv.Token,
		CreatedAt: inv.CreatedAt.UTC().Format(time.RFC3339),
		ExpiresAt: inv.ExpiresAt.UTC().Format(time.RFC3339),
	}
}

func (s *Server) handleListMembers(c *fiber.Ctx) error {
	users, err := s.auth.ListMembers(c.UserContext())
	if err != nil {
		return err
	}
	views := make([]memberView, 0, len(users))
	for i := range users {
		views = append(views, toMemberView(&users[i]))
	}
	return ok(c, views)
}

func (s *Server) handleInviteMember(c *fiber.Ctx) error {
	var body struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	inv, err := s.auth.Invite(c.UserContext(), body.Email, body.Role, currentUser(c).ID)
	if err != nil {
		return mapMemberError(err)
	}
	s.recordAudit(c, "member.invite", "user", "", inv.Email+" ("+inv.Role+")")
	return created(c, toInviteView(inv))
}

func (s *Server) handleListInvitations(c *fiber.Ctx) error {
	invs, err := s.auth.ListInvitations(c.UserContext())
	if err != nil {
		return err
	}
	views := make([]inviteView, 0, len(invs))
	for i := range invs {
		views = append(views, toInviteView(&invs[i]))
	}
	return ok(c, views)
}

func (s *Server) handleRevokeInvitation(c *fiber.Ctx) error {
	if err := s.auth.RevokeInvitation(c.UserContext(), c.Params("id")); err != nil {
		return mapMemberError(err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) handleUpdateMember(c *fiber.Ctx) error {
	var body struct {
		Role     *string `json:"role"`
		IsActive *bool   `json:"is_active"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	ctx := c.UserContext()
	actor := currentUser(c).ID
	id := c.Params("id")
	if body.Role != nil {
		if err := s.auth.SetRole(ctx, actor, id, *body.Role); err != nil {
			return mapMemberError(err)
		}
	}
	if body.IsActive != nil {
		if err := s.auth.SetActive(ctx, actor, id, *body.IsActive); err != nil {
			return mapMemberError(err)
		}
	}
	u, err := s.auth.GetUser(ctx, id)
	if err != nil {
		return mapMemberError(err)
	}
	s.recordAudit(c, "member.update", "user", id, u.Email)
	return ok(c, toMemberView(u))
}

func (s *Server) handleRemoveMember(c *fiber.Ctx) error {
	if err := s.auth.RemoveMember(c.UserContext(), currentUser(c).ID, c.Params("id")); err != nil {
		return mapMemberError(err)
	}
	s.recordAudit(c, "member.remove", "user", c.Params("id"), "")
	return c.SendStatus(fiber.StatusNoContent)
}

// --- public invite acceptance (no auth) ---

func (s *Server) handleGetInvite(c *fiber.Ctx) error {
	inv, err := s.auth.GetInvitation(c.UserContext(), c.Params("token"))
	if err != nil {
		return mapMemberError(err)
	}
	return ok(c, fiber.Map{"email": inv.Email, "role": inv.Role})
}

func (s *Server) handleAcceptInvite(c *fiber.Ctx) error {
	var body struct {
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	sess, u, err := s.auth.AcceptInvitation(c.UserContext(), c.Params("token"),
		body.DisplayName, body.Password, c.Get("User-Agent"), c.IP())
	if err != nil {
		return mapMemberError(err)
	}
	s.setSessionCookie(c, sess.ID, s.auth.SessionTTL())
	return created(c, toUserView(u))
}

func mapMemberError(err error) error {
	switch {
	case errors.Is(err, auth.ErrUserNotFound):
		return apiErr(fiber.StatusNotFound, "user_not_found", "user not found")
	case errors.Is(err, auth.ErrInvitationNotFound):
		return apiErr(fiber.StatusNotFound, "invite_not_found", "invitation not found or already used")
	case errors.Is(err, auth.ErrInvitationExpired):
		return apiErr(fiber.StatusGone, "invite_expired", "this invitation has expired")
	case errors.Is(err, auth.ErrInvalidRole):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_role", "role must be admin or member")
	case errors.Is(err, auth.ErrLastAdmin):
		return apiErr(fiber.StatusConflict, "last_admin", "cannot remove or demote the last active admin")
	case errors.Is(err, auth.ErrSelfTarget):
		return apiErr(fiber.StatusConflict, "self_target", "you cannot perform this action on your own account")
	case errors.Is(err, auth.ErrEmailTaken):
		return apiErr(fiber.StatusConflict, "email_taken", "an account with that email already exists")
	case errors.Is(err, auth.ErrInvalidEmail):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_email", "invalid email address")
	case errors.Is(err, auth.ErrWeakPassword):
		return apiErr(fiber.StatusUnprocessableEntity, "weak_password", "password must be at least 8 characters")
	default:
		return err
	}
}
