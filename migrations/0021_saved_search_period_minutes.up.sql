-- Saved searches now store the relative time window in minutes (so sub-day
-- windows like "Last hour" survive a save). period_days is kept for back-compat;
-- period_minutes is the source of truth when non-zero.
ALTER TABLE saved_searches ADD COLUMN period_minutes INTEGER NOT NULL DEFAULT 0;
