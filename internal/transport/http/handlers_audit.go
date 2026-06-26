package http

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/audit"
)

// recordAudit logs a security/admin action, filling actor + request context
// from the Fiber ctx. Best-effort (the recorder swallows errors).
func (s *Server) recordAudit(c *fiber.Ctx, action, targetType, targetID, detail string) {
	if s.audit == nil {
		return
	}
	e := audit.Entry{
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     detail,
		IP:         c.IP(),
		RequestID:  c.Get("X-Request-ID"),
	}
	if u := currentUser(c); u != nil {
		e.ActorID = u.ID
		e.ActorEmail = u.Email
	}
	s.audit.Record(c.UserContext(), e)
}

// recordAuditActor is like recordAudit but with an explicit actor (used where
// the user isn't yet in locals, e.g. login).
func (s *Server) recordAuditActor(c *fiber.Ctx, actorID, actorEmail, action, targetType, targetID, detail string) {
	if s.audit == nil {
		return
	}
	s.audit.Record(c.UserContext(), audit.Entry{
		ActorID: actorID, ActorEmail: actorEmail, Action: action,
		TargetType: targetType, TargetID: targetID, Detail: detail,
		IP: c.IP(), RequestID: c.Get("X-Request-ID"),
	})
}

type auditView struct {
	ID         string `json:"id"`
	ActorEmail string `json:"actor_email"`
	Action     string `json:"action"`
	TargetType string `json:"target_type,omitempty"`
	TargetID   string `json:"target_id,omitempty"`
	Detail     string `json:"detail,omitempty"`
	IP         string `json:"ip,omitempty"`
	CreatedAt  string `json:"created_at"`
}

// handleListAuditLog returns recent audit entries (admin only).
func (s *Server) handleListAuditLog(c *fiber.Ctx) error {
	if s.audit == nil {
		return ok(c, []auditView{})
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	entries, err := s.audit.List(c.UserContext(), c.Query("action"), limit)
	if err != nil {
		return err
	}
	out := make([]auditView, 0, len(entries))
	for _, e := range entries {
		out = append(out, auditView{
			ID: e.ID, ActorEmail: e.ActorEmail, Action: e.Action,
			TargetType: e.TargetType, TargetID: e.TargetID, Detail: e.Detail, IP: e.IP,
			CreatedAt: e.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return ok(c, out)
}
