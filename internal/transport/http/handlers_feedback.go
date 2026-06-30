package http

import "github.com/gofiber/fiber/v2"

type feedbackView struct {
	ID         string `json:"id"`
	EventID    string `json:"event_id"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Comments   string `json:"comments"`
	IssueID    string `json:"issue_id,omitempty"`
	IssueTitle string `json:"issue_title,omitempty"`
	CreatedAt  string `json:"created_at"`
}

// handleProjectFeedback returns a project's user-feedback inbox (newest first).
func (s *Server) handleProjectFeedback(c *fiber.Ctx) error {
	if s.feedback == nil {
		return ok(c, []feedbackView{})
	}
	items, err := s.feedback.ListForProject(c.UserContext(), c.Params("id"), 100)
	if err != nil {
		return err
	}
	views := make([]feedbackView, 0, len(items))
	for _, f := range items {
		views = append(views, feedbackView{
			ID: f.ID, EventID: f.EventID, Name: f.Name, Email: f.Email,
			Comments: f.Comments, IssueID: f.IssueID, IssueTitle: f.IssueTitle,
			CreatedAt: f.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return ok(c, views)
}

// handleIssueFeedback returns the feedback tied to an issue's events.
func (s *Server) handleIssueFeedback(c *fiber.Ctx) error {
	if s.feedback == nil {
		return ok(c, []feedbackView{})
	}
	items, err := s.feedback.ListForIssue(c.UserContext(), c.Params("id"), 50)
	if err != nil {
		return err
	}
	views := make([]feedbackView, 0, len(items))
	for _, f := range items {
		views = append(views, feedbackView{
			ID: f.ID, EventID: f.EventID, Name: f.Name, Email: f.Email,
			Comments: f.Comments, CreatedAt: f.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return ok(c, views)
}
