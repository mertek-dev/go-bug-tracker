package sqlite

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"github.com/golang-migrate/migrate/v4"
	migratesqlite "github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "modernc.org/sqlite" // cgo-free SQLite driver, registered as "sqlite"
)

// Open opens the SQLite database at the given DSN (modernc, cgo-free). Pragmas
// such as WAL and busy_timeout are passed via the DSN query string.
//
// SQLite serializes writes, so we cap open connections to keep contention
// predictable; the digest worker is the primary writer.
func Open(dsn string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	// On a brand-new database (no tables yet, before migrations run), enable
	// incremental auto-vacuum so the housekeeping sweep's `PRAGMA
	// incremental_vacuum` can return freed pages to the OS. This must happen while
	// the DB is empty (auto_vacuum only changes on an empty file or via a full
	// VACUUM); the VACUUM here is instant on an empty file. Existing databases are
	// left untouched — adopting incremental mode there needs a one-time offline
	// VACUUM. Best-effort: never block startup.
	var tables int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table'`).Scan(&tables); err == nil && tables == 0 {
		if _, err := db.Exec(`PRAGMA auto_vacuum=INCREMENTAL`); err == nil {
			_, _ = db.Exec(`VACUUM`)
		}
	}
	return db, nil
}

// Migrate applies all up migrations from the embedded filesystem. It is a no-op
// when the schema is already current.
func Migrate(db *sql.DB, migrationsFS fs.FS) error {
	src, err := iofs.New(migrationsFS, ".")
	if err != nil {
		return fmt.Errorf("migration source: %w", err)
	}
	driver, err := migratesqlite.WithInstance(db, &migratesqlite.Config{})
	if err != nil {
		return fmt.Errorf("migration driver: %w", err)
	}
	m, err := migrate.NewWithInstance("iofs", src, "sqlite", driver)
	if err != nil {
		return fmt.Errorf("migrator: %w", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate up: %w", err)
	}
	return nil
}
