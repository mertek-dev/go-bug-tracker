package alerts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"go-bug-tracker/internal/ids"
)

var (
	// ErrNotFound is returned when a channel/rule/delivery id doesn't exist.
	ErrNotFound = errors.New("not found")
	// ErrInvalid is returned for a malformed channel or rule.
	ErrInvalid = errors.New("invalid")
)

const maxNameLen = 120

// ---- Channels --------------------------------------------------------------

// ChannelInput is the create/update payload for a channel.
type ChannelInput struct {
	Type    string
	Name    string
	Config  json.RawMessage
	Enabled bool
}

func (s *Service) ListChannels(ctx context.Context, projectID string) ([]Channel, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, type, name, config, enabled, created_at, updated_at
		 FROM alert_channels WHERE project_id = ? ORDER BY created_at ASC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Channel{}
	for rows.Next() {
		c, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) GetChannel(ctx context.Context, id string) (Channel, error) {
	return s.getChannel(ctx, id)
}

func (s *Service) getChannel(ctx context.Context, id string) (Channel, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, type, name, config, enabled, created_at, updated_at
		 FROM alert_channels WHERE id = ?`, id)
	c, err := scanChannel(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Channel{}, ErrNotFound
	}
	return c, err
}

func (s *Service) CreateChannel(ctx context.Context, projectID string, in ChannelInput) (Channel, error) {
	if !validChannelType(in.Type) {
		return Channel{}, ErrInvalid
	}
	cfg := normalizeJSON(in.Config)
	now := time.Now()
	id := ids.New()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO alert_channels (id, project_id, type, name, config, enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, projectID, in.Type, clamp(in.Name), cfg, boolInt(in.Enabled), now.UnixMilli(), now.UnixMilli()); err != nil {
		return Channel{}, err
	}
	return s.getChannel(ctx, id)
}

func (s *Service) UpdateChannel(ctx context.Context, id string, in ChannelInput) (Channel, error) {
	if !validChannelType(in.Type) {
		return Channel{}, ErrInvalid
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE alert_channels SET type = ?, name = ?, config = ?, enabled = ?, updated_at = ? WHERE id = ?`,
		in.Type, clamp(in.Name), normalizeJSON(in.Config), boolInt(in.Enabled), time.Now().UnixMilli(), id)
	if err != nil {
		return Channel{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Channel{}, ErrNotFound
	}
	return s.getChannel(ctx, id)
}

func (s *Service) DeleteChannel(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM alert_channels WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- Rules -----------------------------------------------------------------

// RuleInput is the create/update payload for a rule.
type RuleInput struct {
	Name             string
	Trigger          string
	Enabled          bool
	Environment      string
	MinLevel         string
	ThresholdCount   int
	ThresholdWindow  int
	RateLimitMinutes int
	ChannelIDs       []string
}

func (s *Service) ListRules(ctx context.Context, projectID string) ([]Rule, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, name, trigger, enabled, environment, min_level,
			threshold_count, threshold_window, rate_limit_minutes, created_at, updated_at
		 FROM alert_rules WHERE project_id = ? ORDER BY created_at ASC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := []Rule{}
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return s.attachTargets(ctx, rules)
}

// rulesFor returns enabled rules for a project + trigger, with channel ids.
func (s *Service) rulesFor(ctx context.Context, projectID, trigger string) ([]Rule, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, name, trigger, enabled, environment, min_level,
			threshold_count, threshold_window, rate_limit_minutes, created_at, updated_at
		 FROM alert_rules WHERE project_id = ? AND trigger = ? AND enabled = 1`, projectID, trigger)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := []Rule{}
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return s.attachTargets(ctx, rules)
}

func (s *Service) GetRule(ctx context.Context, id string) (Rule, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, name, trigger, enabled, environment, min_level,
			threshold_count, threshold_window, rate_limit_minutes, created_at, updated_at
		 FROM alert_rules WHERE id = ?`, id)
	r, err := scanRule(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Rule{}, ErrNotFound
	}
	if err != nil {
		return Rule{}, err
	}
	withTargets, err := s.attachTargets(ctx, []Rule{r})
	if err != nil {
		return Rule{}, err
	}
	return withTargets[0], nil
}

func (s *Service) CreateRule(ctx context.Context, projectID string, in RuleInput) (Rule, error) {
	if !validTrigger(in.Trigger) {
		return Rule{}, ErrInvalid
	}
	now := time.Now()
	id := ids.New()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Rule{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO alert_rules (id, project_id, name, trigger, enabled, environment, min_level,
			threshold_count, threshold_window, rate_limit_minutes, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, projectID, clamp(in.Name), in.Trigger, boolInt(in.Enabled), strings.TrimSpace(in.Environment),
		strings.TrimSpace(in.MinLevel), in.ThresholdCount, in.ThresholdWindow, in.RateLimitMinutes,
		now.UnixMilli(), now.UnixMilli()); err != nil {
		return Rule{}, err
	}
	if err := replaceTargets(ctx, tx, id, in.ChannelIDs); err != nil {
		return Rule{}, err
	}
	if err := tx.Commit(); err != nil {
		return Rule{}, err
	}
	return s.GetRule(ctx, id)
}

func (s *Service) UpdateRule(ctx context.Context, id string, in RuleInput) (Rule, error) {
	if !validTrigger(in.Trigger) {
		return Rule{}, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Rule{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx,
		`UPDATE alert_rules SET name = ?, trigger = ?, enabled = ?, environment = ?, min_level = ?,
			threshold_count = ?, threshold_window = ?, rate_limit_minutes = ?, updated_at = ? WHERE id = ?`,
		clamp(in.Name), in.Trigger, boolInt(in.Enabled), strings.TrimSpace(in.Environment),
		strings.TrimSpace(in.MinLevel), in.ThresholdCount, in.ThresholdWindow, in.RateLimitMinutes,
		time.Now().UnixMilli(), id)
	if err != nil {
		return Rule{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Rule{}, ErrNotFound
	}
	if err := replaceTargets(ctx, tx, id, in.ChannelIDs); err != nil {
		return Rule{}, err
	}
	if err := tx.Commit(); err != nil {
		return Rule{}, err
	}
	return s.GetRule(ctx, id)
}

func (s *Service) DeleteRule(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM alert_rules WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func replaceTargets(ctx context.Context, tx *sql.Tx, ruleID string, channelIDs []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM alert_rule_targets WHERE rule_id = ?`, ruleID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, ch := range channelIDs {
		if ch == "" || seen[ch] {
			continue
		}
		seen[ch] = true
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO alert_rule_targets (rule_id, channel_id) VALUES (?, ?)`, ruleID, ch); err != nil {
			return err
		}
	}
	return nil
}

// attachTargets fills each rule's ChannelIDs in one query.
func (s *Service) attachTargets(ctx context.Context, rules []Rule) ([]Rule, error) {
	if len(rules) == 0 {
		return rules, nil
	}
	idx := map[string]int{}
	args := make([]any, 0, len(rules))
	ph := make([]string, 0, len(rules))
	for i := range rules {
		idx[rules[i].ID] = i
		args = append(args, rules[i].ID)
		ph = append(ph, "?")
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT rule_id, channel_id FROM alert_rule_targets WHERE rule_id IN (`+strings.Join(ph, ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var rid, cid string
		if err := rows.Scan(&rid, &cid); err != nil {
			return nil, err
		}
		if i, ok := idx[rid]; ok {
			rules[i].ChannelIDs = append(rules[i].ChannelIDs, cid)
		}
	}
	return rules, rows.Err()
}

// ---- Deliveries (the log) --------------------------------------------------

func (s *Service) ListDeliveries(ctx context.Context, projectID string, limit int) ([]Delivery, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, COALESCE(rule_id,''), COALESCE(channel_id,''), channel_type, trigger,
			dedup_key, target, subject, status, attempts, error, created_at, delivered_at
		 FROM alert_deliveries WHERE project_id = ? ORDER BY created_at DESC LIMIT ?`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Delivery{}
	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ---- Defaults --------------------------------------------------------------

// EnsureDefaults seeds a default email channel + new_issue/regression rules for
// a project the first time (tracked by projects.alerts_seeded), preserving the
// project's legacy alert_on_* flags as the rules' enabled state. Idempotent.
func (s *Service) EnsureDefaults(ctx context.Context, projectID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var seeded int
	var alertNew, alertReg int
	err = tx.QueryRowContext(ctx,
		`SELECT alerts_seeded, alert_on_new_issue, alert_on_regression FROM projects WHERE id = ?`, projectID).
		Scan(&seeded, &alertNew, &alertReg)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if seeded == 1 {
		return nil
	}

	now := time.Now().UnixMilli()
	chID := ids.New()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO alert_channels (id, project_id, type, name, config, enabled, created_at, updated_at)
		 VALUES (?, ?, 'email', 'Members (email)', '{"members":true}', 1, ?, ?)`,
		chID, projectID, now, now); err != nil {
		return err
	}
	seed := func(trigger, name string, enabled int) error {
		rid := ids.New()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO alert_rules (id, project_id, name, trigger, enabled, rate_limit_minutes, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, 0, ?, ?)`, rid, projectID, name, trigger, enabled, now, now); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO alert_rule_targets (rule_id, channel_id) VALUES (?, ?)`, rid, chID)
		return err
	}
	if err := seed(TriggerNewIssue, "New issues", alertNew); err != nil {
		return err
	}
	if err := seed(TriggerRegression, "Regressions", alertReg); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET alerts_seeded = 1 WHERE id = ?`, projectID); err != nil {
		return err
	}
	return tx.Commit()
}

// EnsureAllDefaults backfills defaults for every project (called once at boot).
func (s *Service) EnsureAllDefaults(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM projects WHERE alerts_seeded = 0`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.EnsureDefaults(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// ---- scan/util -------------------------------------------------------------

type scannable interface{ Scan(...any) error }

func scanChannel(row scannable) (Channel, error) {
	var c Channel
	var cfg string
	var enabled int
	var created, updated int64
	if err := row.Scan(&c.ID, &c.ProjectID, &c.Type, &c.Name, &cfg, &enabled, &created, &updated); err != nil {
		return c, err
	}
	c.Config = json.RawMessage(cfg)
	c.Enabled = enabled == 1
	c.CreatedAt = time.UnixMilli(created)
	c.UpdatedAt = time.UnixMilli(updated)
	return c, nil
}

func scanRule(row scannable) (Rule, error) {
	var r Rule
	var enabled int
	var created, updated int64
	if err := row.Scan(&r.ID, &r.ProjectID, &r.Name, &r.Trigger, &enabled, &r.Environment, &r.MinLevel,
		&r.ThresholdCount, &r.ThresholdWindow, &r.RateLimitMinutes, &created, &updated); err != nil {
		return r, err
	}
	r.Enabled = enabled == 1
	r.CreatedAt = time.UnixMilli(created)
	r.UpdatedAt = time.UnixMilli(updated)
	return r, nil
}

func scanDelivery(row scannable) (Delivery, error) {
	var d Delivery
	var created int64
	var delivered sql.NullInt64
	if err := row.Scan(&d.ID, &d.ProjectID, &d.RuleID, &d.ChannelID, &d.ChannelType, &d.Trigger,
		&d.DedupKey, &d.Target, &d.Subject, &d.Status, &d.Attempts, &d.Error, &created, &delivered); err != nil {
		return d, err
	}
	d.CreatedAt = time.UnixMilli(created)
	if delivered.Valid {
		t := time.UnixMilli(delivered.Int64)
		d.DeliveredAt = &t
	}
	return d, nil
}

func normalizeJSON(raw json.RawMessage) string {
	if len(raw) == 0 || !json.Valid(raw) {
		return "{}"
	}
	return string(raw)
}

func clamp(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > maxNameLen {
		return s[:maxNameLen]
	}
	return s
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
