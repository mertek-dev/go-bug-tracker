-- Phase 10 (Stage 2): user-configurable custom dashboards. A dashboard is an
-- ordered set of widgets; widgets render from the same windowed Overview
-- aggregation (no per-widget queries), so this stores layout/config only.
-- project_id NULL = a global (cross-project) dashboard.
CREATE TABLE dashboards (
    id         TEXT    NOT NULL PRIMARY KEY,
    project_id TEXT    REFERENCES projects(id) ON DELETE CASCADE,
    name       TEXT    NOT NULL,
    position   INTEGER NOT NULL DEFAULT 0,
    created_by TEXT,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX idx_dashboards_project ON dashboards(project_id, position);

CREATE TABLE dashboard_widgets (
    id           TEXT    NOT NULL PRIMARY KEY,
    dashboard_id TEXT    NOT NULL REFERENCES dashboards(id) ON DELETE CASCADE,
    type         TEXT    NOT NULL,                 -- kpi | event_volume | crash_free | top_issues | top_txns | projects
    title        TEXT    NOT NULL DEFAULT '',
    width        TEXT    NOT NULL DEFAULT 'half',   -- half | full
    config       TEXT    NOT NULL DEFAULT '{}',     -- JSON: {metric, limit}
    position     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX idx_dashboard_widgets_dash ON dashboard_widgets(dashboard_id, position);
