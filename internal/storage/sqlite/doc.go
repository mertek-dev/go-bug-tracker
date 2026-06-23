// Package sqlite owns the SQLite connection (modernc.org/sqlite, cgo-free, WAL mode)
// and runs golang-migrate migrations from the migrations/ directory at startup.
// SQLite-specific SQL is isolated here and in per-domain repositories so a future
// Postgres adapter stays feasible.
package sqlite
