-- Phase 16: user feedback. Crash-report / widget feedback tied to an event (and
-- thus, via the event, to an issue). Submitted through the DSN-authenticated
-- user-feedback endpoint; shown in a per-project inbox + on the issue detail.
CREATE TABLE user_feedback (
    id         TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    event_id   TEXT NOT NULL DEFAULT '', -- Sentry event_id (hex) this feedback is about
    name       TEXT NOT NULL DEFAULT '',
    email      TEXT NOT NULL DEFAULT '',
    comments   TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);
CREATE INDEX idx_user_feedback_project ON user_feedback(project_id, created_at);
CREATE INDEX idx_user_feedback_event ON user_feedback(event_id);
