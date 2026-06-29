package http

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

type personView struct {
	UserID      string `json:"user_id"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
	Reason      string `json:"reason,omitempty"`
	LastSeen    string `json:"last_seen,omitempty"`
}

// handleMarkSeen records that the current user viewed the issue (seen-by).
func (s *Server) handleMarkSeen(c *fiber.Ctx) error {
	if err := s.participants.Seen(c.UserContext(), c.Params("id"), issueUserID(c)); err != nil {
		return err
	}
	return ok(c, fiber.Map{"ok": true})
}

// handleIssuePeople returns an issue's viewers (seen-by), participants
// (subscribers), and whether the current user is subscribed.
func (s *Server) handleIssuePeople(c *fiber.Ctx) error {
	id := c.Params("id")
	ctx := c.UserContext()
	viewers, err := s.participants.Viewers(ctx, id)
	if err != nil {
		return err
	}
	parts, err := s.participants.Participants(ctx, id)
	if err != nil {
		return err
	}
	subscribed, _, err := s.participants.Subscribed(ctx, id, issueUserID(c))
	if err != nil {
		return err
	}
	vv := make([]personView, 0, len(viewers))
	for _, v := range viewers {
		vv = append(vv, personView{
			UserID: v.UserID, DisplayName: v.DisplayName, Email: v.Email,
			LastSeen: v.LastSeen.UTC().Format(time.RFC3339),
		})
	}
	pv := make([]personView, 0, len(parts))
	for _, p := range parts {
		pv = append(pv, personView{
			UserID: p.UserID, DisplayName: p.DisplayName, Email: p.Email, Reason: p.Reason,
		})
	}
	return ok(c, fiber.Map{"viewers": vv, "participants": pv, "subscribed": subscribed})
}

// handleSetSubscription sets the current user's manual subscribe/unsubscribe.
func (s *Server) handleSetSubscription(c *fiber.Ctx) error {
	var body struct {
		Subscribed bool `json:"subscribed"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	uid := issueUserID(c)
	if uid == "" {
		return apiErr(fiber.StatusUnauthorized, "unauthorized", "no current user")
	}
	if err := s.participants.SetSubscribed(c.UserContext(), c.Params("id"), uid, body.Subscribed); err != nil {
		return err
	}
	return ok(c, fiber.Map{"subscribed": body.Subscribed})
}

// resolveMentions matches @-mention tokens to users by email, email local-part,
// or display-name-without-spaces (case-insensitive), de-duplicated.
func (s *Server) resolveMentions(c *fiber.Ctx, tokens []string) []mentionUser {
	if len(tokens) == 0 {
		return nil
	}
	users, _ := s.auth.ListUsers(c.UserContext())
	var out []mentionUser
	seen := map[string]bool{}
	for _, tok := range tokens {
		for _, u := range users {
			if seen[u.ID] {
				continue
			}
			if mentionMatches(u.Email, u.DisplayName, tok) {
				out = append(out, mentionUser{ID: u.ID, Email: u.Email})
				seen[u.ID] = true
				break
			}
		}
	}
	return out
}

type mentionUser struct {
	ID    string
	Email string
}

// mentionMatches reports whether a mention token names this user — by full
// email, email local-part, or display name with spaces removed (all
// case-insensitive).
func mentionMatches(email, displayName, tok string) bool {
	if strings.EqualFold(email, tok) {
		return true
	}
	if local, _, ok := strings.Cut(email, "@"); ok && strings.EqualFold(local, tok) {
		return true
	}
	handle := strings.ToLower(strings.ReplaceAll(displayName, " ", ""))
	return handle != "" && handle == tok
}
