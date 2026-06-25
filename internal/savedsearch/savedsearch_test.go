package savedsearch

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func TestCreateListDelete(t *testing.T) {
	dsn := "file:" + filepath.Join(t.TempDir(), "ss.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO projects (id, project_number, slug, name, created_at) VALUES ('p1', 1, 'p', 'P', 0)`); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	svc := NewService(db)
	ctx := context.Background()

	a, err := svc.Create(ctx, "p1", Input{
		Name: "High prio prod errors", Query: "is:unresolved", Status: "unresolved",
		Environment: "production", PeriodDays: 14, PeriodMinutes: 60, Sort: "events",
	})
	if err != nil || a.ID == "" {
		t.Fatalf("Create = (%+v, %v)", a, err)
	}
	if _, err := svc.Create(ctx, "p1", Input{Name: "All"}); err != nil {
		t.Fatalf("Create 2: %v", err)
	}

	list, err := svc.List(ctx, "p1")
	if err != nil || len(list) != 2 {
		t.Fatalf("List = (%d, %v), want 2", len(list), err)
	}
	names := map[string]bool{list[0].Name: true, list[1].Name: true}
	if !names["All"] || !names["High prio prod errors"] {
		t.Fatalf("names = %v", names)
	}
	// round-trips the fields
	var saved *SavedSearch
	for i := range list {
		if list[i].ID == a.ID {
			saved = &list[i]
		}
	}
	if saved == nil || saved.Environment != "production" || saved.PeriodDays != 14 ||
		saved.PeriodMinutes != 60 || saved.Sort != "events" {
		t.Fatalf("saved fields = %+v", saved)
	}

	if err := svc.Delete(ctx, a.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if list, _ := svc.List(ctx, "p1"); len(list) != 1 {
		t.Fatalf("after delete = %d, want 1", len(list))
	}
	if err := svc.Delete(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete missing = %v, want ErrNotFound", err)
	}
}
