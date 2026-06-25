-- Sentry-style issue list: a settable priority + an accurate distinct-user count.
--
-- priority defaults to 'medium' for existing rows; new issues get a level-derived
-- default in the digest (error/fatal->high, warning->medium, info/debug->low).
ALTER TABLE issues ADD COLUMN priority TEXT NOT NULL DEFAULT 'medium';

-- users_seen is a denormalized distinct-user count, bumped in the digest only
-- when an issue sees a user_key it hasn't seen before. It survives event
-- retention eviction (unlike COUNT(DISTINCT) over the events table).
ALTER TABLE issues ADD COLUMN users_seen INTEGER NOT NULL DEFAULT 0;

-- issue_users is the dedup set backing users_seen: one row per (issue, user_key).
CREATE TABLE issue_users (
    issue_id  TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    user_key  TEXT NOT NULL,
    PRIMARY KEY (issue_id, user_key)
);
