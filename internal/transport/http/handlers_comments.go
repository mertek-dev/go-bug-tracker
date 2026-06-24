package http

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/comments"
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
	cm, err := s.comments.Add(c.UserContext(), c.Params("id"), issueUserID(c), body.Body)
	if err != nil {
		if errors.Is(err, comments.ErrEmptyBody) {
			return apiErr(fiber.StatusUnprocessableEntity, "empty_comment", "comment body must not be empty")
		}
		return err
	}
	return created(c, toCommentView(*cm))
}
