-- Saved searches: a named, reusable bundle of the issue toolbar's query +
-- filters + sort, scoped to a project.
CREATE TABLE saved_searches (
    id          TEXT    NOT NULL PRIMARY KEY,
    project_id  TEXT    NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name        TEXT    NOT NULL,
    query       TEXT    NOT NULL DEFAULT '',
    status      TEXT    NOT NULL DEFAULT '',
    environment TEXT    NOT NULL DEFAULT '',
    period_days INTEGER NOT NULL DEFAULT 0,
    sort        TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL
);
CREATE INDEX idx_saved_searches_project ON saved_searches(project_id, created_at DESC);
