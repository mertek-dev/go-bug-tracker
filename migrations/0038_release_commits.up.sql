-- Phase 15: suspect commits. Commits associated with a release (pushed via the
-- commits API), with the files each touched — matched against an issue's stack
-- frames to blame the likely-causing commit + author.
CREATE TABLE release_commits (
    id           TEXT NOT NULL PRIMARY KEY,
    release_id   TEXT NOT NULL REFERENCES releases(id) ON DELETE CASCADE,
    sha          TEXT NOT NULL,
    author_name  TEXT NOT NULL DEFAULT '',
    author_email TEXT NOT NULL DEFAULT '',
    message      TEXT NOT NULL DEFAULT '',
    files        TEXT NOT NULL DEFAULT '[]', -- JSON array of changed file paths
    committed_at INTEGER,
    created_at   INTEGER NOT NULL
);
CREATE INDEX idx_release_commits_release ON release_commits(release_id);
