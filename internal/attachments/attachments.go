// Package attachments stores event attachments (incl. screenshots) sent as
// Sentry "attachment" envelope items: the bytes go to the content-addressed blob
// store, the per-event metadata to event_attachments. Retrieved on the issue
// detail to view screenshots / download files.
package attachments

import (
	"context"
	"database/sql"
	"time"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/storage/blob"
)

// Attachment is the stored metadata for one event attachment.
type Attachment struct {
	ID             string
	ProjectID      string
	EventID        string
	Name           string
	ContentType    string
	AttachmentType string
	Size           int64
	BlobKey        string
	CreatedAt      time.Time
}

// Store persists attachment bytes + metadata.
type Store struct {
	db   *sql.DB
	blob *blob.Store
}

// NewStore builds an attachment store over a DB + blob store.
func NewStore(db *sql.DB, b *blob.Store) *Store { return &Store{db: db, blob: b} }

// Save stores the bytes in the blob store and records the attachment for an
// event. Empty payloads are skipped. Satisfies ingest.AttachmentSaver.
func (s *Store) Save(ctx context.Context, projectID, eventID, name, contentType, attachmentType string, data []byte) error {
	if len(data) == 0 || eventID == "" {
		return nil
	}
	key, err := s.blob.Put(ctx, data)
	if err != nil {
		return err
	}
	if name == "" {
		name = "attachment"
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO event_attachments
		   (id, project_id, event_id, name, content_type, attachment_type, size, blob_key, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ids.New(), projectID, eventID, name, contentType, attachmentType,
		int64(len(data)), key, time.Now().UnixMilli())
	return err
}

// ListForEvent returns the attachments of an event (oldest first).
func (s *Store) ListForEvent(ctx context.Context, projectID, eventID string) ([]Attachment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, event_id, name, content_type, attachment_type, size, blob_key, created_at
		 FROM event_attachments WHERE project_id = ? AND event_id = ? ORDER BY created_at`,
		projectID, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Attachment
	for rows.Next() {
		a, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ErrNotFound is returned when an attachment id doesn't match the project.
var ErrNotFound = sql.ErrNoRows

// Get returns one attachment's metadata + bytes (scoped to a project).
func (s *Store) Get(ctx context.Context, projectID, id string) (*Attachment, []byte, error) {
	a, err := scan(s.db.QueryRowContext(ctx,
		`SELECT id, project_id, event_id, name, content_type, attachment_type, size, blob_key, created_at
		 FROM event_attachments WHERE project_id = ? AND id = ?`, projectID, id))
	if err != nil {
		return nil, nil, err
	}
	data, err := s.blob.Get(ctx, a.BlobKey)
	if err != nil {
		return nil, nil, err
	}
	return &a, data, nil
}

type scanner interface{ Scan(dest ...any) error }

func scan(s scanner) (Attachment, error) {
	var a Attachment
	var createdMS int64
	if err := s.Scan(&a.ID, &a.ProjectID, &a.EventID, &a.Name, &a.ContentType,
		&a.AttachmentType, &a.Size, &a.BlobKey, &createdMS); err != nil {
		return Attachment{}, err
	}
	a.CreatedAt = time.UnixMilli(createdMS)
	return a, nil
}
