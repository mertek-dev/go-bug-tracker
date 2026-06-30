-- Phase 15: code mapping. Per-project JSON config mapping stack-frame paths to a
-- source repo (provider + repo URL + branch + path prefix) so the UI can render
-- "open in repo" links on frames.
ALTER TABLE projects ADD COLUMN code_mapping TEXT NOT NULL DEFAULT '{}';
