package http

import (
	"encoding/base64"
	"errors"
	"path"
	"strings"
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

type releaseArtifactsView struct {
	Release   string `json:"release"`
	Count     int    `json:"count"`
	TotalSize int64  `json:"total_size"`
	UpdatedAt string `json:"updated_at"`
}

// handleListArtifactReleases summarizes, per release, the source-map artifacts a
// project has uploaded — the top level of the project Source Maps page.
func (s *Server) handleListArtifactReleases(c *fiber.Ctx) error {
	projectID := c.Params("id")
	if _, err := s.projects.Get(c.UserContext(), projectID); err != nil {
		return mapProjectError(err)
	}
	rels, err := s.sourcemaps.ListReleases(c.UserContext(), projectID)
	if err != nil {
		return err
	}
	views := make([]releaseArtifactsView, 0, len(rels))
	for _, r := range rels {
		views = append(views, releaseArtifactsView{
			Release: r.Release, Count: r.Count, TotalSize: r.TotalSize,
			UpdatedAt: r.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	return ok(c, views)
}

func (s *Server) handleDeleteArtifact(c *fiber.Ctx) error {
	projectID := c.Params("id")
	if _, err := s.projects.Get(c.UserContext(), projectID); err != nil {
		return mapProjectError(err)
	}
	if err := s.sourcemaps.Delete(c.UserContext(), projectID, c.Params("artifactId")); err != nil {
		if errors.Is(err, sourcemaps.ErrArtifactNotFound) {
			return apiErr(fiber.StatusNotFound, "artifact_not_found", "artifact not found")
		}
		return err
	}
	s.recordAudit(c, "artifact.delete", "artifact", c.Params("artifactId"), "")
	return c.SendStatus(fiber.StatusNoContent)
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

// handleUploadArtifactBundle accepts a zip archive (base64) and extracts every
// JavaScript bundle / source map inside it as an artifact for the release.
func (s *Server) handleUploadArtifactBundle(c *fiber.Ctx) error {
	projectID := c.Params("id")
	if _, err := s.projects.Get(c.UserContext(), projectID); err != nil {
		return mapProjectError(err)
	}
	var body struct {
		Release       string `json:"release"`
		ContentBase64 string `json:"content_base64"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	data, err := base64.StdEncoding.DecodeString(body.ContentBase64)
	if err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_content", "content_base64 is not valid base64")
	}
	created, skipped, err := s.sourcemaps.UploadZip(c.UserContext(), projectID, body.Release, data)
	if err != nil {
		return mapSourcemapError(err)
	}
	views := make([]artifactView, 0, len(created))
	for _, a := range created {
		views = append(views, toArtifactView(a))
	}
	s.recordAudit(c, "artifact.upload_zip", "artifact", projectID, body.Release)
	return ok(c, fiber.Map{
		"uploaded": len(views), "skipped": skipped, "artifacts": views,
	})
}

// handleDownloadArtifact streams one artifact's raw bytes as an attachment.
func (s *Server) handleDownloadArtifact(c *fiber.Ctx) error {
	projectID := c.Params("id")
	if _, err := s.projects.Get(c.UserContext(), projectID); err != nil {
		return mapProjectError(err)
	}
	a, data, err := s.sourcemaps.Content(c.UserContext(), projectID, c.Params("artifactId"))
	if err != nil {
		if errors.Is(err, sourcemaps.ErrArtifactNotFound) {
			return apiErr(fiber.StatusNotFound, "artifact_not_found", "artifact not found")
		}
		return err
	}
	sendDownload(c, path.Base(a.Name), data)
	return nil
}

// handleDownloadArtifactBundle streams every artifact in a release as one zip.
func (s *Server) handleDownloadArtifactBundle(c *fiber.Ctx) error {
	projectID := c.Params("id")
	if _, err := s.projects.Get(c.UserContext(), projectID); err != nil {
		return mapProjectError(err)
	}
	release := c.Query("release")
	if release == "" {
		return apiErr(fiber.StatusUnprocessableEntity, "missing_release", "release query parameter is required")
	}
	data, err := s.sourcemaps.Bundle(c.UserContext(), projectID, release)
	if err != nil {
		if errors.Is(err, sourcemaps.ErrArtifactNotFound) {
			return apiErr(fiber.StatusNotFound, "artifact_not_found", "no artifacts for this release")
		}
		return err
	}
	c.Set("Content-Type", "application/zip")
	c.Set("Content-Disposition", `attachment; filename="`+safeFilename(release)+`.zip"`)
	return c.Send(data)
}

// sendDownload writes bytes as a file attachment, guessing a content type from
// the extension (JS/JSON render inline-safely; otherwise octet-stream).
func sendDownload(c *fiber.Ctx, filename string, data []byte) {
	ct := "application/octet-stream"
	switch {
	case strings.HasSuffix(filename, ".map"), strings.HasSuffix(filename, ".json"):
		ct = "application/json"
	case strings.HasSuffix(filename, ".js"), strings.HasSuffix(filename, ".mjs"),
		strings.HasSuffix(filename, ".cjs"):
		ct = "application/javascript"
	}
	c.Set("Content-Type", ct)
	c.Set("Content-Disposition", `attachment; filename="`+safeFilename(filename)+`"`)
	_ = c.Send(data)
}

// safeFilename strips characters that would break a Content-Disposition header.
func safeFilename(name string) string {
	name = strings.NewReplacer(`"`, "", "\r", "", "\n", "", "/", "_", `\`, "_").Replace(name)
	if name == "" {
		return "download"
	}
	return name
}

func mapSourcemapError(err error) error {
	switch {
	case errors.Is(err, sourcemaps.ErrBadZip):
		return apiErr(fiber.StatusUnprocessableEntity, "bad_zip", "could not read the zip archive")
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
