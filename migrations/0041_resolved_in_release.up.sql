-- Phase 2 follow-up: "resolve in next release". When an issue is resolved in the
-- next release, we record the release it was resolved as-of. A later event only
-- counts as a regression if it arrives in a release that is strictly newer than
-- this one (ordered by the release's first_event_at); events in the same or an
-- older release are suppressed (the fix hasn't shipped yet).
ALTER TABLE issues ADD COLUMN resolved_in_release TEXT;
