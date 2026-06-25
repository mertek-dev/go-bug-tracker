-- Split out of 0015 (added after 0015 had already shipped to dev DBs, so it
-- needs its own version to land everywhere).

-- platform is denormalized onto the issue (from its events) for the list badge.
ALTER TABLE issues ADD COLUMN platform TEXT;

-- Per-event affected-user key (id > email > username > ip_address), for drill-down.
ALTER TABLE events ADD COLUMN user_id TEXT;
