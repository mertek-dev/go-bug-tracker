-- Phase 6: release registry. A release is registered the first time the digest
-- sees an event carrying that release string; counts are denormalized so they
-- survive event retention eviction.
CREATE TABLE releases (
    id             TEXT    NOT NULL PRIMARY KEY,
    project_id     TEXT    NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    version        TEXT    NOT NULL,
    ref            TEXT,
    url            TEXT,
    first_event_at INTEGER,
    last_event_at  INTEGER,
    event_count    INTEGER NOT NULL DEFAULT 0,
    created_at     INTEGER NOT NULL,
    UNIQUE(project_id, version)
);
CREATE INDEX idx_releases_project ON releases(project_id, last_event_at DESC);
