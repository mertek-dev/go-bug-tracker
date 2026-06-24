-- Phase 4: per-release JS source-map artifacts. Content lives in the blob store;
-- this table is the metadata index keyed by (project, release, name).
CREATE TABLE sourcemap_artifacts (
    id            TEXT    NOT NULL PRIMARY KEY,
    project_id    TEXT    NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    release       TEXT    NOT NULL,
    name          TEXT    NOT NULL,           -- logical name / URL, e.g. "~/static/app.min.js" or "app.min.js.map"
    artifact_type TEXT    NOT NULL,           -- 'minified' | 'sourcemap'
    blob_key      TEXT    NOT NULL,           -- content hash in the blob store
    size          INTEGER NOT NULL DEFAULT 0,
    created_at    INTEGER NOT NULL,
    UNIQUE(project_id, release, name)
);
CREATE INDEX idx_artifacts_lookup ON sourcemap_artifacts(project_id, release, artifact_type);
