package sourcemaps

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/blob"
	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	dsn := "file:" + filepath.Join(dir, "sm.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	bs, err := blob.NewStore(filepath.Join(dir, "blobs"))
	if err != nil {
		t.Fatalf("blob: %v", err)
	}
	return NewService(NewRepository(db), bs, 50<<20)
}

func mapJSON(t *testing.T) []byte {
	t.Helper()
	doc := map[string]any{
		"version":        3,
		"sources":        []string{"app.ts"},
		"names":          []string{"foo", "crash"},
		"sourcesContent": []string{"line0\nline1\nline2\nline3\nline4\nthrow new Error('boom')\nline6\nline7"},
		"mappings":       buildMappings([][5]int{{0, 0, 0, 0, 0}, {10, 0, 5, 2, 1}}),
	}
	data, _ := json.Marshal(doc)
	return data
}

func TestUploadAndResolveEvent(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	const pid, release = "proj-1", "web@1.0.0"

	if _, err := s.Upload(ctx, pid, release, "app.min.js", TypeMinified, []byte("minified")); err != nil {
		t.Fatalf("upload minified: %v", err)
	}
	if _, err := s.Upload(ctx, pid, release, "app.min.js.map", TypeSourceMap, mapJSON(t)); err != nil {
		t.Fatalf("upload sourcemap: %v", err)
	}

	// colno 11 → generated column 10 → second segment → app.ts:6:3, name "crash".
	raw := []byte(`{"platform":"javascript","release":"web@1.0.0","exception":{"values":[{"type":"Error","value":"boom","stacktrace":{"frames":[{"abs_path":"https://cdn.example.com/static/app.min.js?v=9","filename":"app.min.js","function":"n","lineno":1,"colno":11}]}}]}}`)

	out, changed, err := s.ResolveEventJSON(ctx, pid, raw)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !changed {
		t.Fatal("expected the frame to be resolved")
	}

	var ev map[string]any
	if err := json.Unmarshal(out, &ev); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	frame := ev["exception"].(map[string]any)["values"].([]any)[0].(map[string]any)["stacktrace"].(map[string]any)["frames"].([]any)[0].(map[string]any)

	if frame["filename"] != "app.ts" {
		t.Errorf("filename = %v, want app.ts", frame["filename"])
	}
	if got, _ := toInt(frame["lineno"]); got != 6 {
		t.Errorf("lineno = %v, want 6", frame["lineno"])
	}
	if frame["function"] != "crash" {
		t.Errorf("function = %v, want crash", frame["function"])
	}
	if frame["context_line"] != "throw new Error('boom')" {
		t.Errorf("context_line = %v", frame["context_line"])
	}
	if frame["resolved"] != true {
		t.Errorf("resolved flag missing")
	}
}

func TestResolveNoReleaseNoop(t *testing.T) {
	s := newService(t)
	raw := []byte(`{"platform":"javascript","exception":{"values":[{"stacktrace":{"frames":[{"abs_path":"app.min.js","lineno":1,"colno":1}]}}]}}`)
	_, changed, err := s.ResolveEventJSON(context.Background(), "p1", raw)
	if err != nil || changed {
		t.Fatalf("no release → no change; got changed=%v err=%v", changed, err)
	}
}

func TestResolveNoArtifactsNoop(t *testing.T) {
	s := newService(t)
	raw := []byte(`{"platform":"javascript","release":"r1","exception":{"values":[{"stacktrace":{"frames":[{"abs_path":"app.min.js","lineno":1,"colno":1}]}}]}}`)
	_, changed, err := s.ResolveEventJSON(context.Background(), "p1", raw)
	if err != nil || changed {
		t.Fatalf("no artifacts → no change; got changed=%v err=%v", changed, err)
	}
}
