package releases

import (
	"context"
	"encoding/json"
	"path"
	"sort"
	"strings"
	"time"

	"go-bug-tracker/internal/ids"
)

// CommitInput is a commit pushed to a release (e.g. by CI).
type CommitInput struct {
	SHA         string
	AuthorName  string
	AuthorEmail string
	Message     string
	Files       []string // changed file paths
	CommittedAt *time.Time
}

// Commit is a stored release commit.
type Commit struct {
	ID          string
	ReleaseID   string
	SHA         string
	AuthorName  string
	AuthorEmail string
	Message     string
	Files       []string
	CommittedAt *time.Time
	CreatedAt   time.Time
}

// SuspectCommit is a commit implicated in an issue, with the frame files it
// touched (why it's suspected).
type SuspectCommit struct {
	Commit
	MatchedFiles []string
}

// ByVersion resolves a release by (project, version).
func (s *Service) ByVersion(ctx context.Context, projectID, version string) (*Release, error) {
	var r Release
	err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, version FROM releases WHERE project_id = ? AND version = ?`,
		projectID, version).Scan(&r.ID, &r.ProjectID, &r.Version)
	if err != nil {
		return nil, ErrNotFound
	}
	return &r, nil
}

// SetCommits replaces a release's commit list in one transaction.
func (s *Service) SetCommits(ctx context.Context, releaseID string, commits []CommitInput) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM release_commits WHERE release_id = ?`, releaseID); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	for _, c := range commits {
		if strings.TrimSpace(c.SHA) == "" {
			continue
		}
		filesJSON, _ := json.Marshal(c.Files)
		var committedMS *int64
		if c.CommittedAt != nil {
			ms := c.CommittedAt.UnixMilli()
			committedMS = &ms
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO release_commits (id, release_id, sha, author_name, author_email, message, files, committed_at, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			ids.New(), releaseID, c.SHA, c.AuthorName, c.AuthorEmail, c.Message,
			string(filesJSON), committedMS, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListCommits returns a release's commits (newest first).
func (s *Service) ListCommits(ctx context.Context, releaseID string) ([]Commit, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, release_id, sha, author_name, author_email, message, files, committed_at, created_at
		 FROM release_commits WHERE release_id = ? ORDER BY committed_at DESC, created_at DESC`, releaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Commit
	for rows.Next() {
		var c Commit
		var filesJSON string
		var committedMS *int64
		var createdMS int64
		if err := rows.Scan(&c.ID, &c.ReleaseID, &c.SHA, &c.AuthorName, &c.AuthorEmail,
			&c.Message, &filesJSON, &committedMS, &createdMS); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(filesJSON), &c.Files)
		if committedMS != nil {
			t := time.UnixMilli(*committedMS)
			c.CommittedAt = &t
		}
		c.CreatedAt = time.UnixMilli(createdMS)
		out = append(out, c)
	}
	return out, rows.Err()
}

// SuspectCommits ranks a release's commits by how many of frameFiles they
// touched (matched by basename), returning only those with at least one match,
// most-relevant first.
func (s *Service) SuspectCommits(ctx context.Context, releaseID string, frameFiles []string) ([]SuspectCommit, error) {
	commits, err := s.ListCommits(ctx, releaseID)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, f := range frameFiles {
		if b := path.Base(strings.TrimSpace(f)); b != "" && b != "." && b != "/" {
			want[strings.ToLower(b)] = true
		}
	}
	if len(want) == 0 {
		return nil, nil
	}
	var out []SuspectCommit
	for _, c := range commits {
		var matched []string
		seen := map[string]bool{}
		for _, cf := range c.Files {
			if want[strings.ToLower(path.Base(cf))] && !seen[cf] {
				seen[cf] = true
				matched = append(matched, cf)
			}
		}
		if len(matched) > 0 {
			out = append(out, SuspectCommit{Commit: c, MatchedFiles: matched})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return len(out[i].MatchedFiles) > len(out[j].MatchedFiles)
	})
	return out, nil
}
