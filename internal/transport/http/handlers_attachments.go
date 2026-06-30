package http

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/attachments"
)

type attachmentView struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	ContentType    string `json:"content_type"`
	AttachmentType string `json:"attachment_type"`
	Size           int64  `json:"size"`
	CreatedAt      string `json:"created_at"`
}

// handleEventAttachments lists the attachments stored for an event.
func (s *Server) handleEventAttachments(c *fiber.Ctx) error {
	if s.attachments == nil {
		return ok(c, []attachmentView{})
	}
	atts, err := s.attachments.ListForEvent(c.UserContext(), c.Params("id"), c.Params("eventId"))
	if err != nil {
		return err
	}
	views := make([]attachmentView, 0, len(atts))
	for _, a := range atts {
		views = append(views, attachmentView{
			ID: a.ID, Name: a.Name, ContentType: a.ContentType,
			AttachmentType: a.AttachmentType, Size: a.Size,
			CreatedAt: a.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return ok(c, views)
}

// handleDownloadAttachment streams one attachment's bytes. Images render inline;
// everything else downloads.
func (s *Server) handleDownloadAttachment(c *fiber.Ctx) error {
	if s.attachments == nil {
		return apiErr(fiber.StatusNotFound, "not_found", "attachment not found")
	}
	a, data, err := s.attachments.Get(c.UserContext(), c.Params("id"), c.Params("attId"))
	if err != nil {
		if errors.Is(err, attachments.ErrNotFound) {
			return apiErr(fiber.StatusNotFound, "not_found", "attachment not found")
		}
		return err
	}
	ct := a.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	c.Set("Content-Type", ct)
	c.Set("X-Content-Type-Options", "nosniff")
	disposition := "attachment"
	if isInlineType(ct) {
		disposition = "inline"
	}
	c.Set("Content-Disposition", disposition+`; filename="`+sanitizeFilename(a.Name)+`"`)
	return c.Send(data)
}

// isInlineType is the allowlist of content types safe to render inline (images
// only — never inline HTML/SVG, which could execute script).
func isInlineType(ct string) bool {
	switch ct {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return true
	}
	return false
}

func sanitizeFilename(name string) string {
	out := make([]rune, 0, len(name))
	for _, r := range name {
		if r == '"' || r == '\\' || r == '\n' || r == '\r' {
			continue
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return "attachment"
	}
	return string(out)
}
