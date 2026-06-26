package http

import (
	"encoding/json"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// handleSlackConnect (admin) returns the Slack OAuth install URL for a project.
// The SPA opens it; Slack redirects back to the callback below.
func (s *Server) handleSlackConnect(c *fiber.Ctx) error {
	if s.alerts == nil || !s.alerts.SlackEnabled() {
		return apiErr(fiber.StatusBadRequest, "slack_not_configured",
			"Slack is not configured on this server (set SLACK_CLIENT_ID / SLACK_CLIENT_SECRET).")
	}
	projectID := c.Params("id")
	url := s.alerts.SlackAuthorizeURL(s.alerts.SignState(projectID))
	return ok(c, fiber.Map{"url": url})
}

// handleSlackCallback completes the OAuth install: it verifies the signed state,
// exchanges the code for a workspace token, creates a Slack channel, and
// redirects back to the project's alerts page. Public (Slack-initiated).
func (s *Server) handleSlackCallback(c *fiber.Ctx) error {
	if s.alerts == nil || !s.alerts.SlackEnabled() {
		return c.Redirect("/", fiber.StatusSeeOther)
	}
	projectID, ok := s.alerts.VerifyState(c.Query("state"))
	if !ok {
		return c.Status(fiber.StatusBadRequest).SendString("invalid state")
	}
	dest := "/projects/" + projectID + "/alerts"
	if errMsg := c.Query("error"); errMsg != "" {
		return c.Redirect(dest+"?slack_error="+errMsg, fiber.StatusSeeOther)
	}
	if _, err := s.alerts.ConnectSlack(c.UserContext(), projectID, c.Query("code")); err != nil {
		s.log.Warn("slack: connect failed", "err", err, "project", projectID)
		return c.Redirect(dest+"?slack_error=connect_failed", fiber.StatusSeeOther)
	}
	return c.Redirect(dest+"?slack_connected=1", fiber.StatusSeeOther)
}

// slackInteraction is the subset of Slack's interactivity payload we act on.
type slackInteraction struct {
	ResponseURL string `json:"response_url"`
	User        struct {
		Username string `json:"username"`
	} `json:"user"`
	Actions []struct {
		ActionID string `json:"action_id"`
		Value    string `json:"value"`
	} `json:"actions"`
}

// handleSlackInteractions receives Slack action button clicks (resolve / ignore),
// verifies the request signature, performs the issue action, and updates the
// original message. Public, signature-verified (no session/CSRF).
func (s *Server) handleSlackInteractions(c *fiber.Ctx) error {
	if s.alerts == nil {
		return c.SendStatus(fiber.StatusNotFound)
	}
	raw := c.Body()
	if !s.alerts.VerifySlackRequest(
		c.Get("X-Slack-Request-Timestamp"), c.Get("X-Slack-Signature"), raw) {
		return c.Status(fiber.StatusUnauthorized).SendString("bad signature")
	}
	var p slackInteraction
	if err := json.Unmarshal([]byte(c.FormValue("payload")), &p); err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("bad payload")
	}
	if len(p.Actions) == 0 {
		return c.SendStatus(fiber.StatusOK)
	}
	a := p.Actions[0]
	parts := strings.SplitN(a.Value, "|", 2)
	if len(parts) != 2 {
		return c.SendStatus(fiber.StatusOK)
	}
	issueID := parts[1]
	ctx := c.UserContext()
	by := p.User.Username
	if by == "" {
		by = "Slack"
	}
	var msg string
	switch a.ActionID {
	case "resolve":
		if _, err := s.issues.Resolve(ctx, issueID, ""); err != nil {
			s.log.Warn("slack: resolve failed", "err", err, "issue", issueID)
			return c.SendStatus(fiber.StatusOK)
		}
		msg = "✅ Resolved by " + by + " from Slack"
	case "ignore":
		if _, err := s.issues.Mute(ctx, issueID, "", nil); err != nil {
			s.log.Warn("slack: ignore failed", "err", err, "issue", issueID)
			return c.SendStatus(fiber.StatusOK)
		}
		msg = "🔕 Ignored by " + by + " from Slack"
	default:
		return c.SendStatus(fiber.StatusOK)
	}
	if p.ResponseURL != "" {
		_ = s.alerts.SlackRespond(ctx, p.ResponseURL, msg)
	}
	return c.SendStatus(fiber.StatusOK)
}
