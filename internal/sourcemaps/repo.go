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

// ReleaseArtifacts summarizes the artifacts uploaded for one release, for the
// project-level source-maps management view.
type ReleaseArtifacts struct {
	Release   string
	Count     int
	TotalSize int64
	UpdatedAt time.Time // most-recent upload in the release
}

// Repository persists artifact metadata (content lives in the blob store).
type Repository interface {
	Upsert(ctx context.Context, a Artifact) error
	List(ctx context.Context, projectID, release string) ([]Artifact, error)
	// ListReleases summarizes, per release, the artifacts a project has uploaded.
	ListReleases(ctx context.Context, projectID string) ([]ReleaseArtifacts, error)
	// Get returns one artifact (including its blob key) by id within a project.
	Get(ctx context.Context, projectID, id string) (*Artifact, error)
	// Delete removes one artifact's metadata by id, reporting whether it existed.
	Delete(ctx context.Context, projectID, id string) (bool, error)
	// BlobReferenced reports whether any row (in any subsystem sharing the
	// content-addressed blob store) still references a blob key — used to decide
	// whether the blob file can be reclaimed.
	BlobReferenced(ctx context.Context, blobKey string) (bool, error)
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

func (r *repo) ListReleases(ctx context.Context, projectID string) ([]ReleaseArtifacts, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT release, COUNT(*), COALESCE(SUM(size), 0), MAX(created_at)
		 FROM sourcemap_artifacts WHERE project_id = ?
		 GROUP BY release ORDER BY MAX(created_at) DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReleaseArtifacts
	for rows.Next() {
		var ra ReleaseArtifacts
		var updatedMS int64
		if err := rows.Scan(&ra.Release, &ra.Count, &ra.TotalSize, &updatedMS); err != nil {
			return nil, err
		}
		ra.UpdatedAt = time.UnixMilli(updatedMS)
		out = append(out, ra)
	}
	return out, rows.Err()
}

func (r *repo) Get(ctx context.Context, projectID, id string) (*Artifact, error) {
	var a Artifact
	var createdMS int64
	err := r.db.QueryRowContext(ctx,
		`SELECT id, project_id, release, name, artifact_type, blob_key, size, created_at
		 FROM sourcemap_artifacts WHERE project_id = ? AND id = ?`, projectID, id).
		Scan(&a.ID, &a.ProjectID, &a.Release, &a.Name, &a.Type, &a.BlobKey, &a.Size, &createdMS)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrArtifactNotFound
	}
	if err != nil {
		return nil, err
	}
	a.CreatedAt = time.UnixMilli(createdMS)
	return &a, nil
}

func (r *repo) Delete(ctx context.Context, projectID, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM sourcemap_artifacts WHERE project_id = ? AND id = ?`, projectID, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// BlobReferenced checks every table that stores a blob_key into the shared,
// content-addressed blob store. A blob is safe to delete only when none remain.
func (r *repo) BlobReferenced(ctx context.Context, blobKey string) (bool, error) {
	var referenced bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM sourcemap_artifacts WHERE blob_key = ?1)
		     OR EXISTS(SELECT 1 FROM events            WHERE blob_key = ?1)
		     OR EXISTS(SELECT 1 FROM profiles          WHERE blob_key = ?1)
		     OR EXISTS(SELECT 1 FROM event_attachments WHERE blob_key = ?1)`,
		blobKey).Scan(&referenced)
	return referenced, err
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
