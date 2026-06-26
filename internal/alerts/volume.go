package alerts

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"
)

// Scheduler periodically evaluates volume_spike rules (which can't be driven by
// a single event) and dispatches when a project's event volume over the rule's
// window meets its threshold. One goroutine, like retention.Sweeper. The rule's
// rate_limit_minutes keeps a sustained spike from re-alerting every tick.
type Scheduler struct {
	svc      *Service
	db       *sql.DB
	interval time.Duration
	log      *slog.Logger
}

// NewScheduler builds the volume-spike evaluator.
func NewScheduler(svc *Service, interval time.Duration, log *slog.Logger) *Scheduler {
	if interval <= 0 {
		interval = time.Minute
	}
	if log == nil {
		log = slog.Default()
	}
	return &Scheduler{svc: svc, db: svc.db, interval: interval, log: log}
}

// Run ticks until ctx is cancelled.
func (sc *Scheduler) Run(ctx context.Context) {
	t := time.NewTicker(sc.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := sc.tick(ctx, time.Now()); err != nil {
				sc.log.Warn("alerts: volume tick failed", "err", err)
			}
		}
	}
}

func (sc *Scheduler) tick(ctx context.Context, now time.Time) error {
	rows, err := sc.db.QueryContext(ctx,
		`SELECT id, project_id, threshold_count, threshold_window
		 FROM alert_rules WHERE trigger = ? AND enabled = 1 AND threshold_count > 0 AND threshold_window > 0`,
		TriggerVolumeSpike)
	if err != nil {
		return err
	}
	type vr struct {
		id, project string
		count, win  int
	}
	var rules []vr
	for rows.Next() {
		var r vr
		if err := rows.Scan(&r.id, &r.project, &r.count, &r.win); err != nil {
			_ = rows.Close()
			return err
		}
		rules = append(rules, r)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, r := range rules {
		since := now.Add(-time.Duration(r.win) * time.Minute).UnixMilli()
		var total int64
		if err := sc.db.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(count),0) FROM event_buckets
			 WHERE scope = 'project' AND scope_id = ? AND bucket_ts >= ?`, r.project, since).Scan(&total); err != nil {
			sc.log.Warn("alerts: volume count failed", "err", err, "rule", r.id)
			continue
		}
		if total < int64(r.count) {
			continue
		}
		sc.svc.Dispatch(ctx, Event{
			Trigger:   TriggerVolumeSpike,
			ProjectID: r.project,
			Count:     total,
			Detail: fmt.Sprintf("%d events in the last %d minute(s) (threshold %d)",
				total, r.win, r.count),
			DedupKey:   "volume:" + r.id,
			OccurredAt: now,
		})
	}
	return nil
}
