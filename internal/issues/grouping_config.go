package issues

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"go-bug-tracker/internal/sentry"
)

// GroupingConfig is a project's server-side grouping configuration: fingerprint
// rules (matcher → fingerprint) plus a message-parameterization toggle.
type GroupingConfig struct {
	Rules               []FingerprintRule `json:"rules"`
	ParameterizeMessage bool              `json:"parameterize_message"`
}

// FingerprintRule overrides grouping when its (case-insensitive, glob) matchers
// all match. An empty matcher field matches anything. Fingerprint supports the
// "{{ default }}" token like an SDK fingerprint.
type FingerprintRule struct {
	Type        string   `json:"type"`
	Value       string   `json:"value"`
	Transaction string   `json:"transaction"`
	Fingerprint []string `json:"fingerprint"`
}

func (r FingerprintRule) matches(typ, value, transaction string) bool {
	return len(r.Fingerprint) > 0 &&
		globMatch(r.Type, typ) &&
		globMatch(r.Value, value) &&
		globMatch(r.Transaction, transaction)
}

// globMatch reports whether s matches a case-insensitive glob ("*" wildcard).
// Empty or "*" matches anything.
func globMatch(pattern, s string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || pattern == "*" {
		return true
	}
	parts := strings.Split(pattern, "*")
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	re, err := regexp.Compile("(?i)^" + strings.Join(parts, ".*") + "$")
	if err != nil {
		return false
	}
	return re.MatchString(s)
}

// Volatile-token matchers for message parameterization (order matters: UUID/email
// /IP before the generic hex/int catch-alls).
var (
	reUUID  = regexp.MustCompile(`\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`)
	reEmail = regexp.MustCompile(`\b[\w.+-]+@[\w-]+\.[\w.-]+\b`)
	reIP    = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	reHex   = regexp.MustCompile(`\b(?:0x[0-9a-fA-F]+|[0-9a-fA-F]{16,})\b`)
	reInt   = regexp.MustCompile(`\b\d+\b`)
)

// parameterize replaces volatile tokens (uuids, emails, ips, long hex, integers)
// with placeholders so messages differing only in those values group together.
func parameterize(s string) string {
	s = reUUID.ReplaceAllString(s, "{uuid}")
	s = reEmail.ReplaceAllString(s, "{email}")
	s = reIP.ReplaceAllString(s, "{ip}")
	s = reHex.ReplaceAllString(s, "{hex}")
	s = reInt.ReplaceAllString(s, "{int}")
	return s
}

// Grouper computes grouping with a project's server-side GroupingConfig, loaded
// from projects.grouping_config. Used by the digest (Result) and the issue-detail
// "why grouped" panel (Describe) so both reflect the same rules.
type Grouper struct{ db *sql.DB }

// NewGrouper builds a config-aware grouper.
func NewGrouper(db *sql.DB) *Grouper { return &Grouper{db: db} }

func (g *Grouper) config(ctx context.Context, projectID string) GroupingConfig {
	var raw string
	err := g.db.QueryRowContext(ctx,
		`SELECT COALESCE(grouping_config, '{}') FROM projects WHERE id = ?`, projectID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		return GroupingConfig{}
	}
	var cfg GroupingConfig
	_ = json.Unmarshal([]byte(raw), &cfg)
	return cfg
}

// Result computes the grouping for an event under the project's config.
func (g *Grouper) Result(ctx context.Context, projectID string, e *sentry.Event) GroupingResult {
	return ComputeGroupingCfg(e, g.config(ctx, projectID))
}

// Describe computes the grouping breakdown for an event under the project's config.
func (g *Grouper) Describe(ctx context.Context, projectID string, e *sentry.Event) GroupingInfo {
	return DescribeGroupingCfg(e, g.config(ctx, projectID))
}
