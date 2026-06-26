package http

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/alerts"
)

// ---- views -----------------------------------------------------------------

type channelView struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Name      string          `json:"name"`
	Config    json.RawMessage `json:"config"`
	Enabled   bool            `json:"enabled"`
	CreatedAt string          `json:"created_at"`
	UpdatedAt string          `json:"updated_at"`
}

// toChannelView redacts secrets (webhook secret, slack token) and surfaces
// presence booleans instead.
func toChannelView(c alerts.Channel) channelView {
	cfg := map[string]any{}
	_ = json.Unmarshal(c.Config, &cfg)
	switch c.Type {
	case alerts.ChannelWebhook:
		if s, ok := cfg["secret"].(string); ok {
			cfg["has_secret"] = s != ""
			delete(cfg, "secret")
		}
	case alerts.ChannelSlack:
		if t, ok := cfg["access_token"].(string); ok {
			cfg["connected"] = t != ""
			delete(cfg, "access_token")
		}
	}
	raw, _ := json.Marshal(cfg)
	return channelView{
		ID: c.ID, Type: c.Type, Name: c.Name, Config: raw, Enabled: c.Enabled,
		CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: c.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

type ruleView struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Trigger          string   `json:"trigger"`
	Enabled          bool     `json:"enabled"`
	Environment      string   `json:"environment"`
	MinLevel         string   `json:"min_level"`
	ThresholdCount   int      `json:"threshold_count"`
	ThresholdWindow  int      `json:"threshold_window"`
	RateLimitMinutes int      `json:"rate_limit_minutes"`
	ChannelIDs       []string `json:"channel_ids"`
	CreatedAt        string   `json:"created_at"`
}

func toRuleView(r alerts.Rule) ruleView {
	ids := r.ChannelIDs
	if ids == nil {
		ids = []string{}
	}
	return ruleView{
		ID: r.ID, Name: r.Name, Trigger: r.Trigger, Enabled: r.Enabled,
		Environment: r.Environment, MinLevel: r.MinLevel,
		ThresholdCount: r.ThresholdCount, ThresholdWindow: r.ThresholdWindow,
		RateLimitMinutes: r.RateLimitMinutes, ChannelIDs: ids,
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type deliveryView struct {
	ID          string `json:"id"`
	RuleID      string `json:"rule_id,omitempty"`
	ChannelID   string `json:"channel_id,omitempty"`
	ChannelType string `json:"channel_type"`
	Trigger     string `json:"trigger"`
	Target      string `json:"target,omitempty"`
	Subject     string `json:"subject"`
	Status      string `json:"status"`
	Attempts    int    `json:"attempts"`
	Error       string `json:"error,omitempty"`
	CreatedAt   string `json:"created_at"`
	DeliveredAt string `json:"delivered_at,omitempty"`
}

func toDeliveryView(d alerts.Delivery) deliveryView {
	v := deliveryView{
		ID: d.ID, RuleID: d.RuleID, ChannelID: d.ChannelID, ChannelType: d.ChannelType,
		Trigger: d.Trigger, Target: d.Target, Subject: d.Subject, Status: d.Status,
		Attempts: d.Attempts, Error: d.Error,
		CreatedAt: d.CreatedAt.UTC().Format(time.RFC3339),
	}
	if d.DeliveredAt != nil {
		v.DeliveredAt = d.DeliveredAt.UTC().Format(time.RFC3339)
	}
	return v
}

func mapAlertError(err error) error {
	switch {
	case errors.Is(err, alerts.ErrNotFound):
		return apiErr(fiber.StatusNotFound, "not_found", "not found")
	case errors.Is(err, alerts.ErrInvalid):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid", "invalid channel or rule")
	default:
		return err
	}
}

// ---- channels --------------------------------------------------------------

type channelBody struct {
	Type    string          `json:"type"`
	Name    string          `json:"name"`
	Config  json.RawMessage `json:"config"`
	Enabled bool            `json:"enabled"`
}

func (s *Server) handleListAlertChannels(c *fiber.Ctx) error {
	chs, err := s.alerts.ListChannels(c.UserContext(), c.Params("id"))
	if err != nil {
		return err
	}
	out := make([]channelView, 0, len(chs))
	for _, ch := range chs {
		out = append(out, toChannelView(ch))
	}
	return ok(c, out)
}

func (s *Server) handleCreateAlertChannel(c *fiber.Ctx) error {
	var b channelBody
	if err := c.BodyParser(&b); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	ch, err := s.alerts.CreateChannel(c.UserContext(), c.Params("id"), alerts.ChannelInput{
		Type: b.Type, Name: b.Name, Config: b.Config, Enabled: b.Enabled,
	})
	if err != nil {
		return mapAlertError(err)
	}
	s.recordAudit(c, "alert_channel.create", "alert_channel", ch.ID, ch.Type)
	return created(c, toChannelView(ch))
}

func (s *Server) handleUpdateAlertChannel(c *fiber.Ctx) error {
	var b channelBody
	if err := c.BodyParser(&b); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	ctx := c.UserContext()
	id := c.Params("channelId")
	// Preserve a stored webhook secret when the client sends a blank one.
	cfg := s.preserveSecret(ctx, id, b.Type, b.Config)
	ch, err := s.alerts.UpdateChannel(ctx, id, alerts.ChannelInput{
		Type: b.Type, Name: b.Name, Config: cfg, Enabled: b.Enabled,
	})
	if err != nil {
		return mapAlertError(err)
	}
	return ok(c, toChannelView(ch))
}

// preserveSecret keeps a previously stored webhook secret when the incoming
// config omits it (so editing a channel doesn't wipe the secret).
func (s *Server) preserveSecret(ctx context.Context, id, chType string, incoming json.RawMessage) json.RawMessage {
	if chType != alerts.ChannelWebhook {
		return incoming
	}
	var in map[string]any
	if err := json.Unmarshal(incoming, &in); err != nil {
		return incoming
	}
	if sec, _ := in["secret"].(string); sec != "" {
		return incoming
	}
	existing, err := s.alerts.GetChannel(ctx, id)
	if err != nil {
		return incoming
	}
	var prev alerts.WebhookConfig
	_ = json.Unmarshal(existing.Config, &prev)
	if prev.Secret == "" {
		return incoming
	}
	in["secret"] = prev.Secret
	merged, err := json.Marshal(in)
	if err != nil {
		return incoming
	}
	return merged
}

func (s *Server) handleDeleteAlertChannel(c *fiber.Ctx) error {
	if err := s.alerts.DeleteChannel(c.UserContext(), c.Params("channelId")); err != nil {
		return mapAlertError(err)
	}
	s.recordAudit(c, "alert_channel.delete", "alert_channel", c.Params("channelId"), "")
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) handleTestAlertChannel(c *fiber.Ctx) error {
	err := s.alerts.TestChannel(c.UserContext(), c.Params("channelId"))
	if errors.Is(err, alerts.ErrNotFound) {
		return apiErr(fiber.StatusNotFound, "not_found", "channel not found")
	}
	if err != nil {
		return ok(c, fiber.Map{"ok": false, "error": err.Error()})
	}
	return ok(c, fiber.Map{"ok": true})
}

// ---- rules -----------------------------------------------------------------

type ruleBody struct {
	Name             string   `json:"name"`
	Trigger          string   `json:"trigger"`
	Enabled          bool     `json:"enabled"`
	Environment      string   `json:"environment"`
	MinLevel         string   `json:"min_level"`
	ThresholdCount   int      `json:"threshold_count"`
	ThresholdWindow  int      `json:"threshold_window"`
	RateLimitMinutes int      `json:"rate_limit_minutes"`
	ChannelIDs       []string `json:"channel_ids"`
}

func (b ruleBody) input() alerts.RuleInput {
	return alerts.RuleInput{
		Name: b.Name, Trigger: b.Trigger, Enabled: b.Enabled, Environment: b.Environment,
		MinLevel: b.MinLevel, ThresholdCount: b.ThresholdCount, ThresholdWindow: b.ThresholdWindow,
		RateLimitMinutes: b.RateLimitMinutes, ChannelIDs: b.ChannelIDs,
	}
}

func (s *Server) handleListAlertRules(c *fiber.Ctx) error {
	rules, err := s.alerts.ListRules(c.UserContext(), c.Params("id"))
	if err != nil {
		return err
	}
	out := make([]ruleView, 0, len(rules))
	for _, r := range rules {
		out = append(out, toRuleView(r))
	}
	return ok(c, out)
}

func (s *Server) handleCreateAlertRule(c *fiber.Ctx) error {
	var b ruleBody
	if err := c.BodyParser(&b); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	r, err := s.alerts.CreateRule(c.UserContext(), c.Params("id"), b.input())
	if err != nil {
		return mapAlertError(err)
	}
	s.recordAudit(c, "alert_rule.create", "alert_rule", r.ID, r.Trigger)
	return created(c, toRuleView(r))
}

func (s *Server) handleUpdateAlertRule(c *fiber.Ctx) error {
	var b ruleBody
	if err := c.BodyParser(&b); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	r, err := s.alerts.UpdateRule(c.UserContext(), c.Params("ruleId"), b.input())
	if err != nil {
		return mapAlertError(err)
	}
	return ok(c, toRuleView(r))
}

func (s *Server) handleDeleteAlertRule(c *fiber.Ctx) error {
	if err := s.alerts.DeleteRule(c.UserContext(), c.Params("ruleId")); err != nil {
		return mapAlertError(err)
	}
	s.recordAudit(c, "alert_rule.delete", "alert_rule", c.Params("ruleId"), "")
	return c.SendStatus(fiber.StatusNoContent)
}

// ---- deliveries ------------------------------------------------------------

func (s *Server) handleListAlertDeliveries(c *fiber.Ctx) error {
	limit, _ := strconv.Atoi(c.Query("limit"))
	ds, err := s.alerts.ListDeliveries(c.UserContext(), c.Params("id"), limit)
	if err != nil {
		return err
	}
	out := make([]deliveryView, 0, len(ds))
	for _, d := range ds {
		out = append(out, toDeliveryView(d))
	}
	return ok(c, out)
}
