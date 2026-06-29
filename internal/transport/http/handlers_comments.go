package http

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/comments"
	"go-bug-tracker/internal/notify"
	"go-bug-tracker/internal/participants"
)

type commentView struct {
	ID         string `json:"id"`
	IssueID    string `json:"issue_id"`
	UserID     string `json:"user_id"`
	AuthorName string `json:"author_name"`
	Body       string `json:"body"`
	CreatedAt  string `json:"created_at"`
}

func toCommentView(c comments.Comment) commentView {
	return commentView{
		ID: c.ID, IssueID: c.IssueID, UserID: c.UserID, AuthorName: c.AuthorName,
		Body: c.Body, CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func (s *Server) handleListComments(c *fiber.Ctx) error {
	list, err := s.comments.List(c.UserContext(), c.Params("id"))
	if err != nil {
		return err
	}
	views := make([]commentView, 0, len(list))
	for _, cm := range list {
		views = append(views, toCommentView(cm))
	}
	return ok(c, views)
}

func (s *Server) handleCreateComment(c *fiber.Ctx) error {
	var body struct {
		Body string `json:"body"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	issueID := c.Params("id")
	author := issueUserID(c)
	cm, err := s.comments.Add(c.UserContext(), issueID, author, body.Body)
	if err != nil {
		if errors.Is(err, comments.ErrEmptyBody) {
			return apiErr(fiber.StatusUnprocessableEntity, "empty_comment", "comment body must not be empty")
		}
		return err
	}
	s.onComment(c, issueID, author, body.Body)
	return created(c, toCommentView(*cm))
}

// onComment subscribes the comment author and anyone @mentioned, and emails the
// mentioned users. Best-effort: failures are swallowed so the comment still
// succeeds.
func (s *Server) onComment(c *fiber.Ctx, issueID, author, body string) {
	ctx := c.UserContext()
	_ = s.participants.Subscribe(ctx, issueID, author, participants.ReasonCommented)
	mentioned := s.resolveMentions(c, participants.ParseMentions(body))
	var emails []string
	for _, u := range mentioned {
		_ = s.participants.Subscribe(ctx, issueID, u.ID, participants.ReasonMentioned)
		if u.ID != author {
			emails = append(emails, u.Email)
		}
	}
	if len(emails) == 0 || s.notify == nil {
		return
	}
	iss, err := s.issues.Get(ctx, issueID)
	if err != nil {
		return
	}
	byName := ""
	if cu := currentUser(c); cu != nil {
		byName = cu.DisplayName
	}
	s.notify.MentionAlert(ctx, emails, notify.Alert{
		ProjectID: iss.ProjectID, IssueID: iss.ID, ShortID: iss.ShortID, Title: iss.Title(),
	}, byName)
}
