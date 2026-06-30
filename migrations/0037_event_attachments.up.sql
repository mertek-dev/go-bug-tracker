-- Phase 15: event attachments & screenshots. Attachment envelope items are stored
-- in the content-addressed blob store; this table holds the per-event metadata.
CREATE TABLE event_attachments (
    id              TEXT PRIMARY KEY,
    project_id      TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    event_id        TEXT NOT NULL, -- Sentry event_id (hex) the attachment belongs to
    name            TEXT NOT NULL,
    content_type    TEXT NOT NULL DEFAULT '',
    attachment_type TEXT NOT NULL DEFAULT '',
    size            INTEGER NOT NULL,
    blob_key        TEXT NOT NULL,
    created_at      INTEGER NOT NULL
);
CREATE INDEX idx_event_attachments_event ON event_attachments(project_id, event_id);
