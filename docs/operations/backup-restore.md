# Backup & restore

`go-bug-tracker` keeps **all** durable state in two places under `DATA_DIR`:

| What | Location | Notes |
|------|----------|-------|
| Primary database | `DATA_DIR/bugtracker.db` (+ `-wal`, `-shm`) | SQLite, WAL mode. Holds users, projects, issues, events, sessions, monitors, alerts, dashboards, the audit log, etc. |
| Content-addressed blobs | `DATA_DIR/blobs/` | Source-map artifacts + raw profile payloads (sha256-sharded). Referenced by rows in the DB. |

> The built SPA (`DIST_DIR`) and config (env) are **not** state — they come from
> your deployment, not a backup.

Back up the database **and** the blob store together so they stay consistent.

## Backing up (online, no downtime)

SQLite's online backup API copies a consistent snapshot while the server keeps
running. Prefer it over `cp` (a plain copy of a live WAL database can be torn).

```sh
# 1. Consistent DB snapshot (works while the server is running).
sqlite3 "$DATA_DIR/bugtracker.db" ".backup '/backups/bugtracker-$(date +%F).db'"

# 2. Blobs — content-addressed + immutable, so a plain copy is safe.
rsync -a "$DATA_DIR/blobs/" "/backups/blobs-$(date +%F)/"
```

`VACUUM INTO` is an alternative that also compacts:

```sh
sqlite3 "$DATA_DIR/bugtracker.db" "VACUUM INTO '/backups/bugtracker-$(date +%F).db'"
```

Automate by running the two commands on a schedule (cron / systemd timer) and
shipping `/backups` off-box. Keep backups encrypted if they may contain
customer event data.

## Restoring

1. **Stop the server** (so nothing writes during the swap).
2. Restore the database (a `.backup`/`VACUUM INTO` file is already a single,
   checkpointed file — no `-wal`/`-shm` needed):
   ```sh
   cp /backups/bugtracker-YYYY-MM-DD.db "$DATA_DIR/bugtracker.db"
   rm -f "$DATA_DIR/bugtracker.db-wal" "$DATA_DIR/bugtracker.db-shm"
   ```
3. Restore the blobs:
   ```sh
   rsync -a --delete /backups/blobs-YYYY-MM-DD/ "$DATA_DIR/blobs/"
   ```
4. Start the server. It runs any pending migrations on boot; restoring an older
   schema and upgrading the binary is supported (migrations are forward-only).

## Notes

- **Consistency:** restore the DB and blobs from the *same* backup run. A blob
  referenced by the DB but missing on disk degrades gracefully (a source-map or
  profile won't resolve) but is best avoided.
- **WAL checkpoint:** the `.backup` command checkpoints implicitly; you don't
  need to checkpoint manually. If you ever copy the raw `.db` file, also copy the
  `-wal` and `-shm` siblings.
- **Migrations are forward-only.** There is no automated downgrade; to roll back
  a release, restore the matching DB backup.
- **Verify restores periodically** by pointing a throwaway instance at a copy of
  the backup (`DATABASE_URL=file:/tmp/restore-test.db …`) and confirming login +
  project list work.
