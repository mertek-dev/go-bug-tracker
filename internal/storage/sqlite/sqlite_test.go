package sqlite

import (
	"path/filepath"
	"testing"

	"go-bug-tracker/migrations"
)

// A fresh database opened + migrated should have incremental auto-vacuum enabled
// (mode 2), so the housekeeping sweep's incremental_vacuum can reclaim pages.
func TestOpenEnablesIncrementalAutoVacuumOnFreshDB(t *testing.T) {
	dsn := "file:" + filepath.Join(t.TempDir(), "fresh.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var mode int
	if err := db.QueryRow(`PRAGMA auto_vacuum`).Scan(&mode); err != nil {
		t.Fatalf("read auto_vacuum: %v", err)
	}
	if mode != 2 {
		t.Errorf("auto_vacuum = %d, want 2 (incremental)", mode)
	}
	// incremental_vacuum must be a valid no-op (proves the mode is usable).
	if _, err := db.Exec(`PRAGMA incremental_vacuum`); err != nil {
		t.Errorf("incremental_vacuum failed: %v", err)
	}
}
