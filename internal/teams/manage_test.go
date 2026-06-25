package teams

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newServiceDB(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "teams.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewService(NewRepository(db)), db
}

func TestUpdateTeam(t *testing.T) {
	ctx := context.Background()
	s, _ := newServiceDB(t)
	a, _ := s.Create(ctx, "Alpha", "alpha")
	b, _ := s.Create(ctx, "Beta", "beta")

	got, err := s.Update(ctx, a.ID, "Alpha Renamed", "")
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got.Name != "Alpha Renamed" || got.Slug != "alpha" {
		t.Fatalf("team = %+v, want renamed + kept slug", got)
	}
	// Taking another team's slug is rejected.
	if _, err := s.Update(ctx, a.ID, "Alpha", "beta"); !errors.Is(err, ErrSlugTaken) {
		t.Fatalf("slug clash err = %v, want ErrSlugTaken", err)
	}
	// Empty name rejected.
	if _, err := s.Update(ctx, a.ID, "  ", ""); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("empty name err = %v, want ErrInvalidName", err)
	}
	_ = b
}

func TestDeleteTeamGuards(t *testing.T) {
	ctx := context.Background()
	s, db := newServiceDB(t)
	a, _ := s.Create(ctx, "Alpha", "alpha")

	// Only one team → cannot delete.
	if err := s.Delete(ctx, a.ID); !errors.Is(err, ErrLastTeam) {
		t.Fatalf("last team err = %v, want ErrLastTeam", err)
	}

	b, _ := s.Create(ctx, "Beta", "beta")
	// Give team A a project → cannot delete until reassigned.
	if _, err := db.Exec(
		`INSERT INTO projects (id, project_number, slug, name, team_id, created_at) VALUES ('p1', 1, 'p', 'P', ?, 0)`,
		a.ID); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	if err := s.Delete(ctx, a.ID); !errors.Is(err, ErrTeamHasProjects) {
		t.Fatalf("has-projects err = %v, want ErrTeamHasProjects", err)
	}
	// Team B has no projects and isn't the last → deletable.
	if err := s.Delete(ctx, b.ID); err != nil {
		t.Fatalf("Delete empty team: %v", err)
	}
}

func TestListWithCounts(t *testing.T) {
	ctx := context.Background()
	s, db := newServiceDB(t)
	a, _ := s.Create(ctx, "Alpha", "alpha")
	_, _ = s.Create(ctx, "Beta", "beta")
	for i, n := range []int{1, 2} {
		if _, err := db.Exec(
			`INSERT INTO projects (id, project_number, slug, name, team_id, created_at) VALUES (?, ?, ?, 'P', ?, 0)`,
			"p"+string(rune('0'+i)), n, "s"+string(rune('0'+i)), a.ID); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	list, err := s.ListWithCounts(ctx)
	if err != nil {
		t.Fatalf("ListWithCounts: %v", err)
	}
	counts := map[string]int{}
	for _, tw := range list {
		counts[tw.Slug] = tw.ProjectCount
	}
	if counts["alpha"] != 2 || counts["beta"] != 0 {
		t.Fatalf("counts = %+v, want alpha=2 beta=0", counts)
	}
}
