// Package inboundfilter drops known-noise events in the digest before they are
// grouped and stored: web crawlers, legacy browsers, localhost, and denylisted
// releases / error messages. Per-project config lives in projects.inbound_filters
// (JSON). It runs alongside the scrubber (a digest seam), complementing it.
package inboundfilter

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"go-bug-tracker/internal/sentry"
)

// Config is a project's inbound-filter configuration.
type Config struct {
	Crawlers       bool     `json:"crawlers"`        // drop known web-crawler user-agents
	LegacyBrowsers bool     `json:"legacy_browsers"` // drop IE / Opera Mini / old Android browser
	Localhost      bool     `json:"localhost"`       // drop events whose request URL host is localhost
	Releases       []string `json:"releases"`        // drop these exact release strings
	Messages       []string `json:"messages"`        // drop when a regex matches the error type/value/message
}

// crawlerRe matches common bot/crawler user-agents (case-insensitive).
var crawlerRe = regexp.MustCompile(`(?i)\b(bot|crawler|spider|slurp|mediapartners|facebookexternalhit|bingpreview|googlebot|baiduspider|yandex|duckduckbot|ahrefsbot|semrushbot|pingdom|uptimerobot|headlesschrome|phantomjs)\b`)

// legacyRe matches browsers we consider legacy (IE, Opera Mini, old stock Android).
var legacyRe = regexp.MustCompile(`(?i)(MSIE |Trident/|Opera Mini|; wv\)|Android 4)`)

var localhostHosts = map[string]bool{
	"localhost": true, "127.0.0.1": true, "0.0.0.0": true,
	"::1": true, "[::1]": true,
}

// Match reports whether the event should be dropped per cfg, with a short reason
// (for stats/logging). Pure (no I/O).
func Match(e *sentry.Event, cfg Config) (drop bool, reason string) {
	if e == nil {
		return false, ""
	}
	ua := e.Request.Header("User-Agent")
	if cfg.Crawlers && ua != "" && crawlerRe.MatchString(ua) {
		return true, "crawler"
	}
	if cfg.LegacyBrowsers && ua != "" && legacyRe.MatchString(ua) {
		return true, "legacy_browser"
	}
	if cfg.Localhost && e.Request != nil && isLocalhost(e.Request.URL) {
		return true, "localhost"
	}
	if rel := strings.TrimSpace(e.Release); rel != "" {
		for _, d := range cfg.Releases {
			if strings.TrimSpace(d) == rel {
				return true, "release"
			}
		}
	}
	if len(cfg.Messages) > 0 {
		hay := messageHaystack(e)
		for _, p := range cfg.Messages {
			if p = strings.TrimSpace(p); p == "" {
				continue
			}
			if re, err := regexp.Compile("(?i)" + p); err == nil && re.MatchString(hay) {
				return true, "message"
			}
		}
	}
	return false, ""
}

func isLocalhost(rawURL string) bool {
	if rawURL == "" {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return localhostHosts[strings.ToLower(u.Hostname())]
}

// messageHaystack is the text a message-denylist regex is tested against: the
// error type + value, plus any top-level/log message.
func messageHaystack(e *sentry.Event) string {
	var parts []string
	if ex := e.MainException(); ex != nil {
		parts = append(parts, ex.Type, ex.Value)
	}
	if e.Logentry != nil {
		parts = append(parts, e.Logentry.Formatted, e.Logentry.Message)
	}
	parts = append(parts, e.Message)
	return strings.Join(parts, " ")
}

// Service loads per-project config and decides. It satisfies the digest's
// EventFilter seam (ShouldDrop).
type Service struct{ db *sql.DB }

// NewService builds an inbound-filter service.
func NewService(db *sql.DB) *Service { return &Service{db: db} }

// ShouldDrop loads the project's config and evaluates the event.
func (s *Service) ShouldDrop(ctx context.Context, projectID string, e *sentry.Event) (bool, string, error) {
	cfg, err := s.projectConfig(ctx, projectID)
	if err != nil {
		return false, "", err
	}
	drop, reason := Match(e, cfg)
	return drop, reason, nil
}

func (s *Service) projectConfig(ctx context.Context, projectID string) (Config, error) {
	var raw string
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(inbound_filters, '{}') FROM projects WHERE id = ?`, projectID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	_ = json.Unmarshal([]byte(raw), &cfg)
	return cfg, nil
}
