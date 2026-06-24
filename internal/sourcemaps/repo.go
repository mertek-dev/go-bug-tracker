package sourcemaps

import (
	"context"
	"database/sql"
	"errors"
	"path"
	"strings"
	"time"
)

// Artifact types.
const (
	TypeMinified  = "minified"
	TypeSourceMap = "sourcemap"
)

// ErrArtifactNotFound is returned when no artifact matches a lookup.
var ErrArtifactNotFound = errors.New("artifact not found")

// Artifact is one uploaded file (minified bundle or source map) for a release.
type Artifact struct {
	ID        string
	ProjectID string
	Release   string
	Name      string
	Type      string
	BlobKey   string
	Size      int64
	CreatedAt time.Time
}

// Repository persists artifact metadata (content lives in the blob store).
type Repository interface {
	Upsert(ctx context.Context, a Artifact) error
	List(ctx context.Context, projectID, release string) ([]Artifact, error)
	// FindSourceMap returns the source map whose name best matches a minified
	// file's base name (convention: "<base>.map"), within (project, release).
	FindSourceMap(ctx context.Context, projectID, release, minifiedBase string) (*Artifact, error)
}

type repo struct{ db *sql.DB }

// NewRepository returns a SQLite-backed artifact repository.
func NewRepository(db *sql.DB) Repository { return &repo{db: db} }

func (r *repo) Upsert(ctx context.Context, a Artifact) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sourcemap_artifacts (id, project_id, release, name, artifact_type, blob_key, size, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(project_id, release, name)
		 DO UPDATE SET artifact_type = excluded.artifact_type, blob_key = excluded.blob_key,
		   size = excluded.size, created_at = excluded.created_at`,
		a.ID, a.ProjectID, a.Release, a.Name, a.Type, a.BlobKey, a.Size, a.CreatedAt.UnixMilli())
	return err
}

func (r *repo) List(ctx context.Context, projectID, release string) ([]Artifact, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, project_id, release, name, artifact_type, blob_key, size, created_at
		 FROM sourcemap_artifacts WHERE project_id = ? AND release = ? ORDER BY name`,
		projectID, release)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanArtifacts(rows)
}

func (r *repo) FindSourceMap(ctx context.Context, projectID, release, minifiedBase string) (*Artifact, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, project_id, release, name, artifact_type, blob_key, size, created_at
		 FROM sourcemap_artifacts WHERE project_id = ? AND release = ? AND artifact_type = ?`,
		projectID, release, TypeSourceMap)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all, err := scanArtifacts(rows)
	if err != nil {
		return nil, err
	}
	want := minifiedBase + ".map"
	for i := range all {
		if path.Base(all[i].Name) == want {
			return &all[i], nil
		}
	}
	// Fallback: a single sourcemap whose base name contains the minified base.
	for i := range all {
		if strings.Contains(path.Base(all[i].Name), minifiedBase) {
			return &all[i], nil
		}
	}
	return nil, ErrArtifactNotFound
}

func scanArtifacts(rows *sql.Rows) ([]Artifact, error) {
	var out []Artifact
	for rows.Next() {
		var a Artifact
		var createdMS int64
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.Release, &a.Name, &a.Type, &a.BlobKey, &a.Size, &createdMS); err != nil {
			return nil, err
		}
		a.CreatedAt = time.UnixMilli(createdMS)
		out = append(out, a)
	}
	return out, rows.Err()
}
