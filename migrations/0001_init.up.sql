-- Phase 0: auth + projects (single-tenant). See docs/steering/domain-model.md.

CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    display_name  TEXT NOT NULL DEFAULT '',
    role          TEXT NOT NULL DEFAULT 'member',
    totp_secret   TEXT,
    is_active     INTEGER NOT NULL DEFAULT 1,
    created_at    INTEGER NOT NULL
);

CREATE TABLE auth_sessions (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    user_agent TEXT,
    ip         TEXT
);
CREATE INDEX idx_auth_sessions_user ON auth_sessions(user_id);
CREATE INDEX idx_auth_sessions_expires ON auth_sessions(expires_at);

CREATE TABLE api_tokens (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    scopes       TEXT NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER
);
CREATE INDEX idx_api_tokens_user ON api_tokens(user_id);

CREATE TABLE projects (
    id                   TEXT PRIMARY KEY,
    project_number       INTEGER NOT NULL UNIQUE,
    slug                 TEXT NOT NULL UNIQUE,
    name                 TEXT NOT NULL,
    platform             TEXT NOT NULL DEFAULT '',
    max_events_5min      INTEGER,
    max_events_hour      INTEGER,
    max_events_month     INTEGER,
    quota_exceeded_until INTEGER,
    retention_max_events INTEGER NOT NULL DEFAULT 10000,
    perf_retention_days  INTEGER NOT NULL DEFAULT 7,
    next_short_id        INTEGER NOT NULL DEFAULT 1,
    issue_count          INTEGER NOT NULL DEFAULT 0,
    stored_event_count   INTEGER NOT NULL DEFAULT 0,
    digested_event_count INTEGER NOT NULL DEFAULT 0,
    alert_on_new_issue   INTEGER NOT NULL DEFAULT 1,
    alert_on_regression  INTEGER NOT NULL DEFAULT 1,
    created_at           INTEGER NOT NULL
);

CREATE TABLE project_keys (
    id         TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    sentry_key TEXT NOT NULL UNIQUE,
    label      TEXT NOT NULL DEFAULT 'default',
    is_active  INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL
);
CREATE INDEX idx_project_keys_project ON project_keys(project_id);
CREATE INDEX idx_project_keys_lookup ON project_keys(sentry_key, is_active);
