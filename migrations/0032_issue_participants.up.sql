-- Seen-by ("viewers"): which users have opened an issue, and when. One row per
-- (issue, user), last_seen updated on each view.
CREATE TABLE issue_seen (
    issue_id  TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    user_id   TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    last_seen INTEGER NOT NULL,
    PRIMARY KEY (issue_id, user_id)
);
CREATE INDEX idx_issue_seen_issue ON issue_seen(issue_id, last_seen DESC);

-- Issue subscriptions / participants. A user is a participant when subscribed=1.
-- They are auto-subscribed on comment/assign/@mention; reason records why.
-- subscribed=0 is an explicit unsubscribe (mute) that survives implicit reasons.
CREATE TABLE issue_subscriptions (
    issue_id   TEXT NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subscribed INTEGER NOT NULL DEFAULT 1,
    reason     TEXT NOT NULL, -- assigned | commented | mentioned | manual
    created_at INTEGER NOT NULL,
    PRIMARY KEY (issue_id, user_id)
);
CREATE INDEX idx_issue_subs_issue ON issue_subscriptions(issue_id);
