package sourcemaps

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

// memBlob is an in-memory, content-addressed BlobStore for tests — identical
// content yields the same key (as the real store does), so blob-sharing and GC
// can be exercised.
type memBlob struct{ data map[string][]byte }

func newMemBlob() *memBlob { return &memBlob{data: map[string][]byte{}} }

func (m *memBlob) Put(_ context.Context, b []byte) (string, error) {
	key := fmt.Sprintf("%x", sha256.Sum256(b))
	if _, ok := m.data[key]; !ok {
		m.data[key] = append([]byte(nil), b...)
	}
	return key, nil
}
func (m *memBlob) Get(_ context.Context, key string) ([]byte, error) { return m.data[key], nil }
func (m *memBlob) Delete(_ context.Context, key string) error {
	delete(m.data, key)
	return nil
}

func newSvcFull(t *testing.T) (*Service, *sql.DB, *memBlob, context.Context) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "sm.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(
		`INSERT INTO projects (id, project_number, slug, name, created_at) VALUES ('p1', 1, 'p', 'P', 0)`); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	blob := newMemBlob()
	return NewService(NewRepository(db), blob, 1<<20), db, blob, context.Background()
}

func newSvc(t *testing.T) (*Service, context.Context) {
	s, _, _, ctx := newSvcFull(t)
	return s, ctx
}

// makeZip builds an in-memory zip with the given name→content entries.
func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestUploadZipDownloadAndBundle(t *testing.T) {
	s, ctx := newSvc(t)
	zipData := makeZip(t, map[string]string{
		"dist/app.min.js":     "console.log(1)",
		"dist/app.min.js.map": `{"version":3}`,
		"dist/logo.png":       "PNGDATA", // skipped (not code)
		"dist/":               "",        // directory entry, skipped
	})

	created, skipped, err := s.UploadZip(ctx, "p1", "3.0.0", zipData)
	if err != nil {
		t.Fatalf("upload zip: %v", err)
	}
	if len(created) != 2 {
		t.Fatalf("created %d, want 2 (js + map)", len(created))
	}
	if skipped < 1 {
		t.Errorf("skipped = %d, want >=1 (the png)", skipped)
	}

	// Types were inferred from extensions.
	byType := map[string]int{}
	for _, a := range created {
		byType[a.Type]++
	}
	if byType[TypeMinified] != 1 || byType[TypeSourceMap] != 1 {
		t.Errorf("types = %v, want one of each", byType)
	}

	// Content round-trips for download.
	arts, _ := s.List(ctx, "p1", "3.0.0")
	var jsID string
	for _, a := range arts {
		if a.Type == TypeMinified {
			jsID = a.ID
		}
	}
	_, data, err := s.Content(ctx, "p1", jsID)
	if err != nil || string(data) != "console.log(1)" {
		t.Fatalf("content = %q (err %v), want the js bytes", data, err)
	}

	// Bundle re-zips the release; reading it back yields the two code files.
	bundle, err := s.Bundle(ctx, "p1", "3.0.0")
	if err != nil {
		t.Fatalf("bundle: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(bundle), int64(len(bundle)))
	if err != nil {
		t.Fatalf("read bundle: %v", err)
	}
	if len(zr.File) != 2 {
		t.Errorf("bundle has %d files, want 2", len(zr.File))
	}

	if _, err := s.Bundle(ctx, "p1", "no-such-release"); err != ErrArtifactNotFound {
		t.Errorf("bundle of empty release = %v, want ErrArtifactNotFound", err)
	}
}

func TestDeleteReclaimsUnreferencedBlobOnly(t *testing.T) {
	s, db, blob, ctx := newSvcFull(t)

	// Two artifacts with identical content share one content-addressed blob.
	a, _ := s.Upload(ctx, "p1", "1.0.0", "a.js", TypeMinified, []byte("SHARED"))
	b, _ := s.Upload(ctx, "p1", "2.0.0", "b.js", TypeMinified, []byte("SHARED"))
	if a.BlobKey != b.BlobKey {
		t.Fatalf("identical content should share a blob key")
	}
	if len(blob.data) != 1 {
		t.Fatalf("blobs = %d, want 1 (deduped)", len(blob.data))
	}

	// Deleting one leaves the blob (still referenced by the other).
	if err := s.Delete(ctx, "p1", a.ID); err != nil {
		t.Fatalf("delete a: %v", err)
	}
	if _, ok := blob.data[a.BlobKey]; !ok {
		t.Errorf("blob was deleted while still referenced by another artifact")
	}

	// A blob also referenced by another subsystem (an attachment) is retained
	// even after its last sourcemap artifact is deleted.
	c, _ := s.Upload(ctx, "p1", "3.0.0", "c.js", TypeMinified, []byte("ATTACHED"))
	if _, err := db.Exec(
		`INSERT INTO event_attachments (id, project_id, event_id, name, size, blob_key, created_at)
		 VALUES ('att1', 'p1', 'ev1', 'log.txt', 8, ?, 0)`, c.BlobKey); err != nil {
		t.Fatalf("seed attachment: %v", err)
	}
	if err := s.Delete(ctx, "p1", c.ID); err != nil {
		t.Fatalf("delete c: %v", err)
	}
	if _, ok := blob.data[c.BlobKey]; !ok {
		t.Errorf("blob deleted despite an attachment referencing it")
	}

	// Deleting the last reference reclaims the blob.
	if err := s.Delete(ctx, "p1", b.ID); err != nil {
		t.Fatalf("delete b: %v", err)
	}
	if _, ok := blob.data[b.BlobKey]; ok {
		t.Errorf("orphaned blob was not reclaimed")
	}
}

func TestUploadZipRejectsOversizeEntry(t *testing.T) {
	s, ctx := newSvc(t) // maxBytes = 1<<20
	big := make([]byte, (1<<20)+10)
	zipData := makeZip(t, map[string]string{"huge.js": string(big)})
	if _, _, err := s.UploadZip(ctx, "p1", "1.0.0", zipData); err != ErrTooLarge {
		t.Errorf("oversize entry = %v, want ErrTooLarge", err)
	}
}

func TestUploadZipBadArchive(t *testing.T) {
	s, ctx := newSvc(t)
	if _, _, err := s.UploadZip(ctx, "p1", "1.0.0", []byte("not a zip")); err != ErrBadZip {
		t.Errorf("bad zip = %v, want ErrBadZip", err)
	}
}

func TestListReleasesAndDelete(t *testing.T) {
	s, ctx := newSvc(t)

	// Upload two files to 1.0.0 and one to 2.0.0.
	if _, err := s.Upload(ctx, "p1", "1.0.0", "app.min.js", TypeMinified, []byte("aaa")); err != nil {
		t.Fatalf("upload: %v", err)
	}
	if _, err := s.Upload(ctx, "p1", "1.0.0", "app.min.js.map", TypeSourceMap, []byte("bbbbb")); err != nil {
		t.Fatalf("upload: %v", err)
	}
	if _, err := s.Upload(ctx, "p1", "2.0.0", "vendor.js", TypeMinified, []byte("cc")); err != nil {
		t.Fatalf("upload: %v", err)
	}

	rels, err := s.ListReleases(ctx, "p1")
	if err != nil {
		t.Fatalf("list releases: %v", err)
	}
	if len(rels) != 2 {
		t.Fatalf("releases = %d, want 2", len(rels))
	}
	byRel := map[string]ReleaseArtifacts{}
	for _, r := range rels {
		byRel[r.Release] = r
	}
	if got := byRel["1.0.0"]; got.Count != 2 || got.TotalSize != 8 {
		t.Errorf("1.0.0 = %+v, want count 2 size 8", got)
	}
	if got := byRel["2.0.0"]; got.Count != 1 || got.TotalSize != 2 {
		t.Errorf("2.0.0 = %+v, want count 1 size 2", got)
	}

	// Delete one file from 1.0.0.
	arts, _ := s.List(ctx, "p1", "1.0.0")
	if err := s.Delete(ctx, "p1", arts[0].ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if left, _ := s.List(ctx, "p1", "1.0.0"); len(left) != 1 {
		t.Errorf("after delete 1.0.0 has %d files, want 1", len(left))
	}

	// Deleting a missing id (or wrong project) yields ErrArtifactNotFound.
	if err := s.Delete(ctx, "p1", "does-not-exist"); err != ErrArtifactNotFound {
		t.Errorf("delete missing = %v, want ErrArtifactNotFound", err)
	}
	if err := s.Delete(ctx, "other-project", arts[1].ID); err != ErrArtifactNotFound {
		t.Errorf("cross-project delete = %v, want ErrArtifactNotFound", err)
	}
}
