-- Phase 14: server-side grouping config. Per-project JSON holding fingerprint
-- rules (matcher → fingerprint) and a message-parameterization toggle, applied in
-- the digest when grouping events.
ALTER TABLE projects ADD COLUMN grouping_config TEXT NOT NULL DEFAULT '{}';
