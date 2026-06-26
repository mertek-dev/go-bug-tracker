-- Phase 12: audit log. Records security/admin-relevant actions (who did what,
-- from where). actor_email is denormalized so entries stay readable after a
-- user is removed.
CREATE TABLE audit_log (
    id          TEXT    NOT NULL PRIMARY KEY,
    actor_id    TEXT,
    actor_email TEXT    NOT NULL DEFAULT '',
    action      TEXT    NOT NULL,          -- e.g. member.invite, project.create
    target_type TEXT    NOT NULL DEFAULT '',
    target_id   TEXT    NOT NULL DEFAULT '',
    detail      TEXT    NOT NULL DEFAULT '',
    ip          TEXT    NOT NULL DEFAULT '',
    request_id  TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL
);
CREATE INDEX idx_audit_log_created ON audit_log(created_at DESC);
CREATE INDEX idx_audit_log_action ON audit_log(action, created_at DESC);
