package issues

import (
	"context"
	"database/sql"
	"testing"
)

const hourMS = int64(3_600_000)

func seedEventBucket(t *testing.T, db *sql.DB, issueID string, ts, count int64) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO event_buckets (scope, scope_id, bucket_ts, count) VALUES ('issue', ?, ?, ?)`,
		issueID, ts, count); err != nil {
		t.Fatalf("seed event bucket: %v", err)
	}
}

func seedUserBucket(t *testing.T, db *sql.DB, issueID string, ts int64, userKey string) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO issue_user_buckets (issue_id, bucket_ts, user_key) VALUES (?, ?, ?)`,
		issueID, ts, userKey); err != nil {
		t.Fatalf("seed user bucket: %v", err)
	}
}

func TestSeries(t *testing.T) {
	r, db := newRepo(t)
	ctx := context.Background()
	h := int64(1_700_000_000_000)
	h -= h % hourMS // align to hour
	// hour H: 5 events, users u1+u2 ; hour H+1: 3 events, users u2+u3
	seedEventBucket(t, db, "i1", h, 5)
	seedEventBucket(t, db, "i1", h+hourMS, 3)
	seedUserBucket(t, db, "i1", h, "u1")
	seedUserBucket(t, db, "i1", h, "u2")
	seedUserBucket(t, db, "i1", h+hourMS, "u2")
	seedUserBucket(t, db, "i1", h+hourMS, "u3")
	// noise on another issue
	seedEventBucket(t, db, "i2", h, 99)
	seedUserBucket(t, db, "i2", h, "z")

	// hourly: two points
	hourly, err := r.Series(ctx, "i1", h, h+2*hourMS, hourMS)
	if err != nil {
		t.Fatalf("series: %v", err)
	}
	if len(hourly) != 2 {
		t.Fatalf("hourly points = %d, want 2", len(hourly))
	}
	if hourly[0].Events != 5 || hourly[0].Users != 2 {
		t.Errorf("bucket 0 = %+v, want events 5 / users 2", hourly[0])
	}
	if hourly[1].Events != 3 || hourly[1].Users != 2 {
		t.Errorf("bucket 1 = %+v, want events 3 / users 2", hourly[1])
	}

	// daily: both hours collapse → events 8, distinct users 3 (u1,u2,u3)
	day := int64(86_400_000)
	daily, err := r.Series(ctx, "i1", h, h+2*hourMS, day)
	if err != nil {
		t.Fatalf("series daily: %v", err)
	}
	var totE, totU int64
	for _, p := range daily {
		totE += p.Events
		totU += p.Users
	}
	if totE != 8 || totU != 3 {
		t.Errorf("daily totals = events %d / users %d, want 8 / 3", totE, totU)
	}
}
