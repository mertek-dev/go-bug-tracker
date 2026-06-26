// Package scrub redacts sensitive data from event payloads before they are
// grouped and stored. It walks the raw event JSON and replaces values whose key
// looks like a credential/secret (and values matching a credit-card pattern or
// any per-project custom regex) with a fixed marker. It runs in the digest,
// before Persist, so secrets never hit grouping or storage.
package scrub

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

// Marker replaces a redacted value.
const Marker = "[Filtered]"

// defaultKeys are case-insensitive substrings that mark a field as sensitive.
// Kept conservative to avoid over-scrubbing (e.g. bare "auth" would hit
// "author", so only "authorization" is listed).
var defaultKeys = []string{
	"password", "passwd", "passphrase", "secret", "token", "api_key", "apikey",
	"apitoken", "authorization", "access_token", "refresh_token", "client_secret",
	"private_key", "session_id", "sessionid", "csrf", "cookie", "set-cookie",
	"credit_card", "creditcard", "card_number", "cardnumber", "cvv", "ssn",
	"x-api-key", "x-auth-token", "credential",
}

// creditCard loosely matches 13–16 digit card numbers (optionally space/dash
// separated). Applied to string values when defaults are on.
var creditCard = regexp.MustCompile(`\b(?:\d[ -]?){13,16}\b`)

// Config is a project's scrubbing configuration.
type Config struct {
	Defaults bool     // apply the built-in sensitive-key + credit-card scrubbers
	Fields   []string // extra sensitive key substrings (case-insensitive)
	Regexes  []string // extra value regexes
}

// Scrub redacts the event JSON per cfg and returns the rewritten JSON. It is
// pure (no I/O) so it is easy to test. Invalid JSON is returned unchanged.
func Scrub(raw []byte, cfg Config) ([]byte, error) {
	if !cfg.Defaults && len(cfg.Fields) == 0 && len(cfg.Regexes) == 0 {
		return raw, nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return raw, nil // not JSON we understand — leave it
	}
	keys := make([]string, 0, len(defaultKeys)+len(cfg.Fields))
	if cfg.Defaults {
		keys = append(keys, defaultKeys...)
	}
	for _, f := range cfg.Fields {
		if f = strings.ToLower(strings.TrimSpace(f)); f != "" {
			keys = append(keys, f)
		}
	}
	var valRes []*regexp.Regexp
	if cfg.Defaults {
		valRes = append(valRes, creditCard)
	}
	for _, p := range cfg.Regexes {
		if p = strings.TrimSpace(p); p != "" {
			if re, err := regexp.Compile(p); err == nil {
				valRes = append(valRes, re)
			}
		}
	}
	w := walker{keys: keys, valRes: valRes}
	return json.Marshal(w.walk(v, false))
}

type walker struct {
	keys   []string
	valRes []*regexp.Regexp
}

// walk recurses the decoded value. sensitiveKey means an ancestor key already
// marked this subtree sensitive, so every leaf under it is redacted.
func (w walker) walk(v any, sensitiveKey bool) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, child := range t {
			if sensitiveKey || w.matchKey(k) {
				out[k] = redact(child)
			} else {
				out[k] = w.walk(child, false)
			}
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, child := range t {
			out[i] = w.walk(child, sensitiveKey)
		}
		return out
	case string:
		if w.matchVal(t) {
			return Marker
		}
		return t
	default:
		return v
	}
}

func (w walker) matchKey(key string) bool {
	lk := strings.ToLower(key)
	for _, s := range w.keys {
		if strings.Contains(lk, s) {
			return true
		}
	}
	return false
}

func (w walker) matchVal(s string) bool {
	for _, re := range w.valRes {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// redact replaces a sensitive subtree: scalars → Marker; containers are walked
// so their leaves are all redacted (preserving shape, e.g. a headers object).
func redact(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k := range t {
			out[k] = redact(t[k])
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i := range t {
			out[i] = redact(t[i])
		}
		return out
	default:
		return Marker
	}
}

// Service loads per-project config and scrubs. It satisfies the digest's
// Scrubber seam (ScrubEventJSON).
type Service struct{ db *sql.DB }

// NewService builds a scrubbing service.
func NewService(db *sql.DB) *Service { return &Service{db: db} }

// ScrubEventJSON loads the project's config and scrubs the raw event.
func (s *Service) ScrubEventJSON(ctx context.Context, projectID string, raw []byte) ([]byte, error) {
	cfg, err := s.projectConfig(ctx, projectID)
	if err != nil {
		return raw, err
	}
	return Scrub(raw, cfg)
}

func (s *Service) projectConfig(ctx context.Context, projectID string) (Config, error) {
	var defaults int
	var fieldsJSON, regexJSON string
	err := s.db.QueryRowContext(ctx,
		`SELECT scrub_defaults, scrub_fields, scrub_regexes FROM projects WHERE id = ?`, projectID).
		Scan(&defaults, &fieldsJSON, &regexJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return Config{Defaults: true}, nil
	}
	if err != nil {
		return Config{}, err
	}
	cfg := Config{Defaults: defaults == 1}
	_ = json.Unmarshal([]byte(fieldsJSON), &cfg.Fields)
	_ = json.Unmarshal([]byte(regexJSON), &cfg.Regexes)
	return cfg, nil
}
