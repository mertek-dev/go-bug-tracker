package http

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/savedsearch"
)

type savedSearchView struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Query         string `json:"query,omitempty"`
	Status        string `json:"status,omitempty"`
	Environment   string `json:"environment,omitempty"`
	PeriodDays    int    `json:"period_days"`
	PeriodMinutes int    `json:"period_minutes"`
	Sort          string `json:"sort,omitempty"`
	CreatedAt     string `json:"created_at"`
}

func toSavedSearchView(s savedsearch.SavedSearch) savedSearchView {
	return savedSearchView{
		ID: s.ID, Name: s.Name, Query: s.Query, Status: s.Status,
		Environment: s.Environment, PeriodDays: s.PeriodDays, PeriodMinutes: s.PeriodMinutes,
		Sort: s.Sort, CreatedAt: s.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func (s *Server) handleListSavedSearches(c *fiber.Ctx) error {
	list, err := s.saved.List(c.UserContext(), c.Params("id"))
	if err != nil {
		return err
	}
	views := make([]savedSearchView, 0, len(list))
	for _, ss := range list {
		views = append(views, toSavedSearchView(ss))
	}
	return ok(c, views)
}

func (s *Server) handleCreateSavedSearch(c *fiber.Ctx) error {
	var body struct {
		Name          string `json:"name"`
		Query         string `json:"query"`
		Status        string `json:"status"`
		Environment   string `json:"environment"`
		PeriodDays    int    `json:"period_days"`
		PeriodMinutes int    `json:"period_minutes"`
		Sort          string `json:"sort"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	if body.Name == "" {
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_saved_search", "name is required")
	}
	ss, err := s.saved.Create(c.UserContext(), c.Params("id"), savedsearch.Input{
		Name: body.Name, Query: body.Query, Status: body.Status,
		Environment: body.Environment, PeriodDays: body.PeriodDays,
		PeriodMinutes: body.PeriodMinutes, Sort: body.Sort,
	})
	if err != nil {
		return err
	}
	return ok(c, toSavedSearchView(*ss))
}

func (s *Server) handleDeleteSavedSearch(c *fiber.Ctx) error {
	if err := s.saved.Delete(c.UserContext(), c.Params("id")); err != nil {
		if errors.Is(err, savedsearch.ErrNotFound) {
			return apiErr(fiber.StatusNotFound, "saved_search_not_found", "saved search not found")
		}
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}
