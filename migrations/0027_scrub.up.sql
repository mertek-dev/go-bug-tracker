-- Phase 12: server-side data scrubbing. Per-project config controlling whether
-- the built-in sensitive-key/value scrubbers run before an event is stored, plus
-- optional extra field names + value regexes (JSON arrays).
ALTER TABLE projects ADD COLUMN scrub_defaults INTEGER NOT NULL DEFAULT 1;
ALTER TABLE projects ADD COLUMN scrub_fields  TEXT NOT NULL DEFAULT '[]';
ALTER TABLE projects ADD COLUMN scrub_regexes TEXT NOT NULL DEFAULT '[]';
