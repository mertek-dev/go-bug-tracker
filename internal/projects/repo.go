package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// ErrProjectNotFound is returned when no project matches the lookup.
var ErrProjectNotFound = errors.New("project not found")

// Repository persists projects and their DSN keys.
type Repository interface {
	// Create allocates the next project_number and inserts the project together
	// with its initial key in one transaction, setting p.ProjectNumber.
	Create(ctx context.Context, p *Project, key *ProjectKey) error
	SetTeam(ctx context.Context, id, teamID string) error
	// SetPlatform sets a project's platform.
	SetPlatform(ctx context.Context, id, platform string) error
	// SetScrubConfig sets a project's data-scrubbing configuration.
	SetScrubConfig(ctx context.Context, id string, defaults bool, fields, regexes []string) error
	// SetInboundFilters sets a project's inbound-filter config (raw JSON).
	SetInboundFilters(ctx context.Context, id, configJSON string) error
	// SetGroupingConfig sets a project's server-side grouping config (raw JSON).
	SetGroupingConfig(ctx context.Context, id, configJSON string) error
	// SetCodeMapping sets a project's code-mapping config (raw JSON).
	SetCodeMapping(ctx context.Context, id, configJSON string) error
	// SetHighlights sets a project's highlight field paths (raw JSON).
	SetHighlights(ctx context.Context, id, configJSON string) error
	// UpdateNameSlug sets a project's display name + slug.
	UpdateNameSlug(ctx context.Context, id, name, slug string) error
	List(ctx context.Context) ([]Project, error)
	GetByID(ctx context.Context, id string) (*Project, error)
	GetByNumber(ctx context.Context, number int64) (*Project, error)
	SlugExists(ctx context.Context, slug string) (bool, error)
	// SlugExistsExcept reports whether another project (id != exceptID) uses slug.
	SlugExistsExcept(ctx context.Context, slug, exceptID string) (bool, error)
	ListKeys(ctx context.Context, projectID string) ([]ProjectKey, error)
	// ResolveForIngest finds an active key by project_number + sentry_key.
	ResolveForIngest(ctx context.Context, number int64, sentryKey string) (*Project, *ProjectKey, error)
}

type repo struct{ db *sql.DB }

// NewRepository returns a SQLite-backed projects repository.
func NewRepository(db *sql.DB) Repository { return &repo{db: db} }

const projectColumns = `id, project_number, slug, name, platform, retention_max_events,
	perf_retention_days, issue_count, stored_event_count, digested_event_count,
	alert_on_new_issue, alert_on_regression, created_at, COALESCE(team_id, ''),
	scrub_defaults, COALESCE(scrub_fields, '[]'), COALESCE(scrub_regexes, '[]'),
	COALESCE(inbound_filters, '{}'), COALESCE(grouping_config, '{}'),
	COALESCE(code_mapping, '{}'), COALESCE(highlights, '{}')`

func (r *repo) Create(ctx context.Context, p *Project, key *ProjectKey) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var next int64
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(project_number), 0) + 1 FROM projects`).Scan(&next); err != nil {
		return err
	}
	p.ProjectNumber = next

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO projects (id, project_number, slug, name, platform, retention_max_events,
			perf_retention_days, issue_count, stored_event_count, digested_event_count,
			alert_on_new_issue, alert_on_regression, created_at, team_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 0, 0, 0, ?, ?, ?, ?)`,
		p.ID, p.ProjectNumber, p.Slug, p.Name, p.Platform, p.RetentionMaxEvents,
		p.PerfRetentionDays, b2i(p.AlertOnNewIssue), b2i(p.AlertOnRegression), p.CreatedAt.UnixMilli(),
		nullStr(p.TeamID)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO project_keys (id, project_id, sentry_key, label, is_active, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		key.ID, key.ProjectID, key.SentryKey, key.Label, b2i(key.IsActive), key.CreatedAt.UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *repo) List(ctx context.Context) ([]Project, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+projectColumns+` FROM projects ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *repo) GetByID(ctx context.Context, id string) (*Project, error) {
	return scanProjectRow(r.db.QueryRowContext(ctx, `SELECT `+projectColumns+` FROM projects WHERE id = ?`, id))
}

func (r *repo) GetByNumber(ctx context.Context, number int64) (*Project, error) {
	return scanProjectRow(r.db.QueryRowContext(ctx, `SELECT `+projectColumns+` FROM projects WHERE project_number = ?`, number))
}

func (r *repo) SetTeam(ctx context.Context, id, teamID string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE projects SET team_id = ? WHERE id = ?`, nullStr(teamID), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrProjectNotFound
	}
	return nil
}

func (r *repo) SetPlatform(ctx context.Context, id, platform string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE projects SET platform = ? WHERE id = ?`, platform, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrProjectNotFound
	}
	return nil
}

func (r *repo) UpdateNameSlug(ctx context.Context, id, name, slug string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE projects SET name = ?, slug = ? WHERE id = ?`, name, slug, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrProjectNotFound
	}
	return nil
}

func (r *repo) SlugExists(ctx context.Context, slug string) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects WHERE slug = ?`, slug).Scan(&n)
	return n > 0, err
}

func (r *repo) SlugExistsExcept(ctx context.Context, slug, exceptID string) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM projects WHERE slug = ? AND id <> ?`, slug, exceptID).Scan(&n)
	return n > 0, err
}

func (r *repo) ListKeys(ctx context.Context, projectID string) ([]ProjectKey, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, project_id, sentry_key, label, is_active, created_at
		 FROM project_keys WHERE project_id = ? ORDER BY created_at`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProjectKey
	for rows.Next() {
		var k ProjectKey
		var active int
		var createdMS int64
		if err := rows.Scan(&k.ID, &k.ProjectID, &k.SentryKey, &k.Label, &active, &createdMS); err != nil {
			return nil, err
		}
		k.IsActive = active != 0
		k.CreatedAt = time.UnixMilli(createdMS)
		out = append(out, k)
	}
	return out, rows.Err()
}

func (r *repo) ResolveForIngest(ctx context.Context, number int64, sentryKey string) (*Project, *ProjectKey, error) {
	var k ProjectKey
	var active int
	var createdMS int64
	err := r.db.QueryRowContext(ctx,
		`SELECT k.id, k.project_id, k.sentry_key, k.label, k.is_active, k.created_at
		 FROM project_keys k JOIN projects p ON p.id = k.project_id
		 WHERE p.project_number = ? AND k.sentry_key = ? AND k.is_active = 1`, number, sentryKey).
		Scan(&k.ID, &k.ProjectID, &k.SentryKey, &k.Label, &active, &createdMS)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrProjectNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	k.IsActive = active != 0
	k.CreatedAt = time.UnixMilli(createdMS)
	p, err := r.GetByID(ctx, k.ProjectID)
	if err != nil {
		return nil, nil, err
	}
	return p, &k, nil
}

type scanner interface{ Scan(dest ...any) error }

func scanProject(s scanner) (*Project, error) {
	var p Project
	var alertNew, alertReg, scrubDefaults int
	var createdMS int64
	var scrubFields, scrubRegexes, inboundFilters, groupingConfig, codeMapping, highlights string
	if err := s.Scan(&p.ID, &p.ProjectNumber, &p.Slug, &p.Name, &p.Platform, &p.RetentionMaxEvents,
		&p.PerfRetentionDays, &p.IssueCount, &p.StoredEventCount, &p.DigestedEventCount,
		&alertNew, &alertReg, &createdMS, &p.TeamID, &scrubDefaults, &scrubFields, &scrubRegexes,
		&inboundFilters, &groupingConfig, &codeMapping, &highlights); err != nil {
		return nil, err
	}
	p.AlertOnNewIssue = alertNew != 0
	p.AlertOnRegression = alertReg != 0
	p.ScrubDefaults = scrubDefaults != 0
	_ = json.Unmarshal([]byte(scrubFields), &p.ScrubFields)
	_ = json.Unmarshal([]byte(scrubRegexes), &p.ScrubRegexes)
	p.InboundFilters = inboundFilters
	if p.InboundFilters == "" {
		p.InboundFilters = "{}"
	}
	p.GroupingConfig = groupingConfig
	if p.GroupingConfig == "" {
		p.GroupingConfig = "{}"
	}
	p.CodeMapping = codeMapping
	if p.CodeMapping == "" {
		p.CodeMapping = "{}"
	}
	p.Highlights = highlights
	if p.Highlights == "" {
		p.Highlights = "{}"
	}
	p.CreatedAt = time.UnixMilli(createdMS)
	return &p, nil
}

// SetInboundFilters updates a project's inbound-filter config (raw JSON).
func (r *repo) SetInboundFilters(ctx context.Context, id, configJSON string) error {
	if strings.TrimSpace(configJSON) == "" {
		configJSON = "{}"
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE projects SET inbound_filters = ? WHERE id = ?`, configJSON, id)
	return err
}

// SetGroupingConfig updates a project's server-side grouping config (raw JSON).
func (r *repo) SetGroupingConfig(ctx context.Context, id, configJSON string) error {
	if strings.TrimSpace(configJSON) == "" {
		configJSON = "{}"
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE projects SET grouping_config = ? WHERE id = ?`, configJSON, id)
	return err
}

// SetCodeMapping updates a project's code-mapping config (raw JSON).
func (r *repo) SetCodeMapping(ctx context.Context, id, configJSON string) error {
	if strings.TrimSpace(configJSON) == "" {
		configJSON = "{}"
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE projects SET code_mapping = ? WHERE id = ?`, configJSON, id)
	return err
}

// SetHighlights updates a project's highlight field paths (raw JSON).
func (r *repo) SetHighlights(ctx context.Context, id, configJSON string) error {
	if strings.TrimSpace(configJSON) == "" {
		configJSON = "{}"
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE projects SET highlights = ? WHERE id = ?`, configJSON, id)
	return err
}

// SetScrubConfig updates a project's data-scrubbing configuration.
func (r *repo) SetScrubConfig(ctx context.Context, id string, defaults bool, fields, regexes []string) error {
	if fields == nil {
		fields = []string{}
	}
	if regexes == nil {
		regexes = []string{}
	}
	fj, _ := json.Marshal(fields)
	rj, _ := json.Marshal(regexes)
	d := 0
	if defaults {
		d = 1
	}
	_, err := r.db.ExecContext(ctx,
		`UPDATE projects SET scrub_defaults = ?, scrub_fields = ?, scrub_regexes = ? WHERE id = ?`,
		d, string(fj), string(rj), id)
	return err
}

func scanProjectRow(row *sql.Row) (*Project, error) {
	p, err := scanProject(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrProjectNotFound
	}
	return p, err
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// nullStr stores "" as SQL NULL (so team_id stays a clean nullable FK).
func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
