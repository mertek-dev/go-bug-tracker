-- Phase 5: single-organization settings (one row). No multi-org by design.
CREATE TABLE org_settings (
    id                           INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
    name                         TEXT    NOT NULL DEFAULT 'My Organization',
    default_retention_max_events INTEGER NOT NULL DEFAULT 10000,
    updated_at                   INTEGER NOT NULL DEFAULT 0
);
INSERT INTO org_settings (id, name, default_retention_max_events, updated_at) VALUES (1, 'My Organization', 10000, 0);
