-- Sentry-style triage substatus + a generalized "archive until ..." model that
-- supersedes the bare mute. An unresolved issue's substatus is one of
-- new | ongoing | regressed | escalating; an archived (status='ignored') issue's
-- is archived_until_escalating | archived_until_condition_met | archived_forever.
ALTER TABLE issues ADD COLUMN substatus TEXT;

-- archived_until_condition_met: auto-unarchive once times_seen reaches this target.
ALTER TABLE issues ADD COLUMN archive_until_count INTEGER;

-- archived_until_escalating: the hourly event count above which the issue
-- escalates (forecast from the issue's recent rate at archive time; the digest
-- falls back to a floor when NULL/0).
ALTER TABLE issues ADD COLUMN escalation_threshold INTEGER;

-- Backfill so existing issues carry a sensible substatus for the triage UI.
UPDATE issues SET substatus = 'ongoing' WHERE status = 'unresolved';
UPDATE issues SET substatus = 'archived_forever' WHERE status = 'ignored';
