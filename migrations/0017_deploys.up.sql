-- Phase 6: deploys. A deploy records that a release went out to an environment
-- (optionally with a name/url and a start/finish time). Keyed by the release
-- version string, like the rest of release health.
CREATE TABLE deploys (
    id            TEXT    NOT NULL PRIMARY KEY,
    project_id    TEXT    NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    release       TEXT    NOT NULL,
    environment   TEXT    NOT NULL DEFAULT '',
    name          TEXT    NOT NULL DEFAULT '',
    url           TEXT    NOT NULL DEFAULT '',
    date_started  INTEGER,
    date_finished INTEGER,
    created_at    INTEGER NOT NULL
);
CREATE INDEX idx_deploys_release ON deploys(project_id, release, created_at DESC);
