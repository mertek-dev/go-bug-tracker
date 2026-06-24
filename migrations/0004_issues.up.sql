-- Phase 1: error grouping + storage. See docs/steering/domain-model.md.
-- Note: the column for the SDK "transaction" field is named `txn` to avoid the
-- SQL keyword.

CREATE TABLE issues (
    id                 TEXT PRIMARY KEY,
    project_id         TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    short_id           INTEGER NOT NULL,
    calculated_type    TEXT NOT NULL DEFAULT '',
    calculated_value   TEXT NOT NULL DEFAULT '',
    culprit            TEXT NOT NULL DEFAULT '',
    level              TEXT NOT NULL DEFAULT 'error',
    status             TEXT NOT NULL DEFAULT 'unresolved', -- unresolved | resolved | ignored
    status_detail      TEXT,
    is_muted           INTEGER NOT NULL DEFAULT 0,
    mute_until         INTEGER,
    assignee_id        TEXT REFERENCES users(id),
    times_seen         INTEGER NOT NULL DEFAULT 0,
    stored_event_count INTEGER NOT NULL DEFAULT 0,
    first_seen         INTEGER NOT NULL,
    last_seen          INTEGER NOT NULL,
    first_release      TEXT,
    last_release       TEXT,
    created_at         INTEGER NOT NULL,
    UNIQUE(project_id, short_id)
);
CREATE INDEX idx_issues_project_status ON issues(project_id, status, last_seen);

CREATE TABLE groupings (
    id                TEXT PRIMARY KEY,
    project_id        TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    issue_id          TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    grouping_key      TEXT NOT NULL,
    grouping_key_hash TEXT NOT NULL,
    created_at        INTEGER NOT NULL,
    UNIQUE(project_id, grouping_key_hash)
);
CREATE INDEX idx_groupings_issue ON groupings(issue_id);

CREATE TABLE events (
    id                  TEXT PRIMARY KEY,
    event_id            TEXT NOT NULL,
    project_id          TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    issue_id            TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    grouping_id         TEXT NOT NULL REFERENCES groupings(id) ON DELETE CASCADE,
    received_at         INTEGER NOT NULL,
    timestamp           INTEGER NOT NULL,
    level               TEXT,
    platform            TEXT,
    environment         TEXT,
    release             TEXT,
    dist                TEXT,
    txn                 TEXT,
    server_name         TEXT,
    logger              TEXT,
    sdk_name            TEXT,
    sdk_version         TEXT,
    calculated_type     TEXT,
    calculated_value    TEXT,
    last_frame_filename TEXT,
    last_frame_module   TEXT,
    last_frame_function TEXT,
    data                TEXT,
    blob_key            TEXT,
    irrelevance         INTEGER NOT NULL DEFAULT 0,
    never_evict         INTEGER NOT NULL DEFAULT 0,
    UNIQUE(project_id, event_id)
);
CREATE INDEX idx_events_issue ON events(issue_id, received_at);

CREATE TABLE turning_points (
    id       TEXT PRIMARY KEY,
    issue_id TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    event_id TEXT,
    kind     TEXT NOT NULL, -- first_seen | regressed | resolved | muted | unmuted
    release  TEXT,
    user_id  TEXT,
    at       INTEGER NOT NULL
);
CREATE INDEX idx_turning_points_issue ON turning_points(issue_id);
