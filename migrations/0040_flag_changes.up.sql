-- Phase 16: feature-flag change tracking, derived from per-event flag
-- evaluations (contexts.flags.values). flag_state holds the latest-observed value
-- per (project, flag); flag_changes records each observed transition, used to
-- surface a recent flag change as a suspect signal on issues.
CREATE TABLE flag_state (
    project_id TEXT    NOT NULL,
    flag       TEXT    NOT NULL,
    result     TEXT    NOT NULL,
    updated_at INTEGER NOT NULL, -- event time (ms) of the latest observation
    PRIMARY KEY (project_id, flag)
);
CREATE TABLE flag_changes (
    id         TEXT    NOT NULL PRIMARY KEY,
    project_id TEXT    NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    flag       TEXT    NOT NULL,
    old_result TEXT    NOT NULL,
    new_result TEXT    NOT NULL,
    changed_at INTEGER NOT NULL -- event time (ms) of the observation that changed it
);
CREATE INDEX idx_flag_changes_project ON flag_changes(project_id, changed_at);
