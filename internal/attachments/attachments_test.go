package attachments

import (
	"context"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/blob"
	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	db, err := sqlite.Open("file:" + filepath.Join(dir, "a.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	b, err := blob.NewStore(filepath.Join(dir, "blobs"))
	if err != nil {
		t.Fatalf("blob: %v", err)
	}
	return NewStore(db, b)
}

func TestAttachmentRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)

	png := []byte("\x89PNG fake bytes")
	if err := s.Save(ctx, "proj", "evt1", "screenshot.png", "image/png", "event.attachment", png); err != nil {
		t.Fatalf("save: %v", err)
	}
	// Empty payload + missing event id are no-ops.
	if err := s.Save(ctx, "proj", "evt1", "empty", "text/plain", "", nil); err != nil {
		t.Fatalf("save empty: %v", err)
	}
	if err := s.Save(ctx, "proj", "", "noevent", "text/plain", "", []byte("x")); err != nil {
		t.Fatalf("save no-event: %v", err)
	}

	list, err := s.ListForEvent(ctx, "proj", "evt1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("list = %d, want 1 (empty + no-event skipped)", len(list))
	}
	got := list[0]
	if got.Name != "screenshot.png" || got.ContentType != "image/png" || got.Size != int64(len(png)) {
		t.Fatalf("metadata = %+v", got)
	}

	meta, data, err := s.Get(ctx, "proj", got.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if string(data) != string(png) {
		t.Fatalf("bytes = %q, want %q", data, png)
	}
	if meta.EventID != "evt1" {
		t.Fatalf("event_id = %q", meta.EventID)
	}

	// Wrong project → not found.
	if _, _, err := s.Get(ctx, "other", got.ID); err == nil {
		t.Fatal("expected not-found for wrong project")
	}
}
