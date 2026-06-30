-- Phase 2 follow-up: per-project "highlights" — a curated, editable list of event
-- field paths surfaced prominently at the top of an issue's event detail (Sentry's
-- Highlights panel). Stored as raw JSON: {"paths": ["release", "contexts.browser.name", ...]}.
-- Empty/NULL means "use the built-in defaults" (resolved client-side).
ALTER TABLE projects ADD COLUMN highlights TEXT;
