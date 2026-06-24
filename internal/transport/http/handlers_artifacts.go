package http

import (
	"encoding/base64"
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/sourcemaps"
)

type artifactView struct {
	ID        string `json:"id"`
	Release   string `json:"release"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Size      int64  `json:"size"`
	CreatedAt string `json:"created_at"`
}

func toArtifactView(a sourcemaps.Artifact) artifactView {
	return artifactView{
		ID: a.ID, Release: a.Release, Name: a.Name, Type: a.Type, Size: a.Size,
		CreatedAt: a.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func (s *Server) handleListArtifacts(c *fiber.Ctx) error {
	projectID := c.Params("id")
	if _, err := s.projects.Get(c.UserContext(), projectID); err != nil {
		return mapProjectError(err)
	}
	release := c.Query("release")
	if release == "" {
		return apiErr(fiber.StatusUnprocessableEntity, "missing_release", "release query parameter is required")
	}
	arts, err := s.sourcemaps.List(c.UserContext(), projectID, release)
	if err != nil {
		return err
	}
	views := make([]artifactView, 0, len(arts))
	for _, a := range arts {
		views = append(views, toArtifactView(a))
	}
	return ok(c, views)
}

func (s *Server) handleUploadArtifact(c *fiber.Ctx) error {
	projectID := c.Params("id")
	if _, err := s.projects.Get(c.UserContext(), projectID); err != nil {
		return mapProjectError(err)
	}
	var body struct {
		Release       string `json:"release"`
		Name          string `json:"name"`
		Type          string `json:"type"`
		ContentBase64 string `json:"content_base64"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	data, err := base64.StdEncoding.DecodeString(body.ContentBase64)
	if err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_content", "content_base64 is not valid base64")
	}
	a, err := s.sourcemaps.Upload(c.UserContext(), projectID, body.Release, body.Name, body.Type, data)
	if err != nil {
		return mapSourcemapError(err)
	}
	return created(c, toArtifactView(*a))
}

func mapSourcemapError(err error) error {
	switch {
	case errors.Is(err, sourcemaps.ErrEmptyRelease):
		return apiErr(fiber.StatusUnprocessableEntity, "missing_release", "release must not be empty")
	case errors.Is(err, sourcemaps.ErrEmptyName):
		return apiErr(fiber.StatusUnprocessableEntity, "missing_name", "artifact name must not be empty")
	case errors.Is(err, sourcemaps.ErrInvalidType):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_type", "type must be 'minified' or 'sourcemap'")
	case errors.Is(err, sourcemaps.ErrTooLarge):
		return apiErr(fiber.StatusRequestEntityTooLarge, "too_large", "artifact exceeds the size limit")
	default:
		return err
	}
}
