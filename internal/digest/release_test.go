package digest

import (
	"context"
	"testing"
)

func TestPersistRegistersRelease(t *testing.T) {
	s, db, pid := setup(t)
	ctx := context.Background()

	e1 := evt("a1", "E", "v")
	e1.Release = "web@1.0.0"
	persist(t, s, pid, e1)
	e2 := evt("a2", "E", "v")
	e2.Release = "web@1.0.0"
	persist(t, s, pid, e2)
	e3 := evt("a3", "E", "v") // no release → not registered
	persist(t, s, pid, e3)

	var rows, count int
	var version string
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(MAX(version), ''), COALESCE(MAX(event_count), 0) FROM releases`).
		Scan(&rows, &version, &count); err != nil {
		t.Fatalf("query: %v", err)
	}
	if rows != 1 || version != "web@1.0.0" || count != 2 {
		t.Fatalf("releases = %d rows, version %q, count %d; want 1 / web@1.0.0 / 2", rows, version, count)
	}
}
