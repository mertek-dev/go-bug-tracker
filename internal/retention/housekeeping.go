package retention

import (
	"context"
	"time"
)

// BlobStore is the subset of the content-addressed blob store the orphan GC
// needs (satisfied by blob.Store).
type BlobStore interface {
	Walk(fn func(key string, modTime time.Time) error) error
	Delete(ctx context.Context, key string) error
}

// deleteBatchSize bounds how many rows a single housekeeping DELETE removes, so
// a large backlog is cleared over several short transactions rather than one
// long write-lock that would stall the digest writer.
const deleteBatchSize = 5000

// blobGCGrace skips blobs written very recently: a blob is Put before its
// referencing row is committed, so a freshly-written blob can momentarily look
// like an orphan. Only reclaim blobs untouched for at least this long.
const blobGCGrace = time.Hour

// SetHousekeeping enables age-based pruning of the unbounded rollup/log/session
// tables (event_buckets, issue_user_buckets, flag_changes, alert_deliveries,
// check_ins, done/failed jobs) on the retention sweep clock. days <= 0 disables.
func (s *Sweeper) SetHousekeeping(days int) { s.housekeepingDays = days }

// SetBlobGC enables periodic reclamation of orphaned blobs (files no table
// references) on its own slower clock. interval <= 0 disables.
func (s *Sweeper) SetBlobGC(store BlobStore, interval time.Duration) {
	s.blob = store
	s.blobInterval = interval
}

// SweepHousekeeping prunes time-unbounded tables past the housekeeping horizon
// and clears already-expired sessions / reset tokens, then reclaims freed pages
// and truncates the WAL. Returns the number of rows deleted.
func (s *Sweeper) SweepHousekeeping(ctx context.Context) (int, error) {
	if s.housekeepingDays <= 0 {
		return 0, nil
	}
	now := s.now()
	ageCut := now.Add(-time.Duration(s.housekeepingDays) * 24 * time.Hour).UnixMilli()
	nowMS := now.UnixMilli()

	// (table, time column, cutoff). audit_log is intentionally excluded — it's a
	// low-volume security log retained indefinitely.
	steps := []struct {
		table, col, extra string
		cutoff            int64
	}{
		{"event_buckets", "bucket_ts", "", ageCut},
		{"issue_user_buckets", "bucket_ts", "", ageCut},
		{"flag_changes", "changed_at", "", ageCut},
		{"alert_deliveries", "created_at", "", ageCut},
		{"check_ins", "created_at", "", ageCut},
		{"jobs", "created_at", "AND status IN ('done','failed')", ageCut},
		{"auth_sessions", "expires_at", "", nowMS},
		{"password_reset_tokens", "expires_at", "", nowMS},
	}

	total := 0
	for _, st := range steps {
		n, err := s.deleteBatched(ctx, st.table, st.col, st.extra, st.cutoff)
		if err != nil {
			s.log.Warn("retention: housekeeping delete failed", "table", st.table, "err", err)
			continue
		}
		total += n
	}

	// Reclaim freed pages (no-op unless auto_vacuum=incremental) and bound the WAL.
	_, _ = s.db.ExecContext(ctx, `PRAGMA incremental_vacuum`)
	_, _ = s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return total, nil
}

// deleteBatched removes rows where col < cutoff (plus an optional extra AND
// clause) in bounded batches, keeping each write transaction short. All target
// tables have an implicit rowid, so batching via rowid is portable.
func (s *Sweeper) deleteBatched(ctx context.Context, table, col, extra string, cutoff int64) (int, error) {
	q := `DELETE FROM ` + table + ` WHERE rowid IN (
		SELECT rowid FROM ` + table + ` WHERE ` + col + ` < ? ` + extra + ` LIMIT ?)`
	total := 0
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		res, err := s.db.ExecContext(ctx, q, cutoff, deleteBatchSize)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += int(n)
		if n < deleteBatchSize {
			return total, nil
		}
	}
}

// SweepBlobs reclaims blobs referenced by no table. It walks the store and, for
// each blob older than the grace window, deletes it when unreferenced. Safe with
// the shared, content-addressed store: a key is kept if any of events, profiles,
// sourcemap_artifacts or event_attachments still points at it.
func (s *Sweeper) SweepBlobs(ctx context.Context) (int, error) {
	if s.blob == nil {
		return 0, nil
	}
	cutoff := s.now().Add(-blobGCGrace)
	deleted := 0
	err := s.blob.Walk(func(key string, modTime time.Time) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if modTime.After(cutoff) {
			return nil // too fresh — a referencing row may not be committed yet
		}
		referenced, err := s.blobReferenced(ctx, key)
		if err != nil {
			return err
		}
		if !referenced {
			if err := s.blob.Delete(ctx, key); err != nil {
				s.log.Warn("retention: blob delete failed", "key", key, "err", err)
				return nil
			}
			deleted++
		}
		return nil
	})
	return deleted, err
}

// blobReferenced reports whether any table sharing the content-addressed store
// still references a blob key.
func (s *Sweeper) blobReferenced(ctx context.Context, key string) (bool, error) {
	var referenced bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM events            WHERE blob_key = ?1)
		     OR EXISTS(SELECT 1 FROM profiles          WHERE blob_key = ?1)
		     OR EXISTS(SELECT 1 FROM sourcemap_artifacts WHERE blob_key = ?1)
		     OR EXISTS(SELECT 1 FROM event_attachments WHERE blob_key = ?1)`,
		key).Scan(&referenced)
	return referenced, err
}

// RunBlobGC reclaims orphaned blobs on its own ticker until ctx is cancelled.
// Intended to run in its own goroutine (separate, slower clock than Run).
func (s *Sweeper) RunBlobGC(ctx context.Context) {
	if s.blob == nil || s.blobInterval <= 0 {
		s.log.Info("retention: blob GC disabled")
		return
	}
	ticker := time.NewTicker(s.blobInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if n, err := s.SweepBlobs(ctx); err != nil {
				s.log.Warn("retention: blob GC failed", "err", err)
			} else if n > 0 {
				s.log.Info("retention: reclaimed orphaned blobs", "deleted", n)
			}
		}
	}
}
