package issues

import (
	"context"
	"errors"
	"testing"
)

func TestMerge(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}

	// Target T and source S, both in proj-1.
	mustExec(`INSERT INTO issues (id,project_id,short_id,calculated_type,status,times_seen,stored_event_count,users_seen,first_seen,last_seen,created_at)
	          VALUES ('T','proj-1',1,'Err','unresolved',2,2,1,100,200,100)`)
	mustExec(`INSERT INTO issues (id,project_id,short_id,calculated_type,status,times_seen,stored_event_count,users_seen,first_seen,last_seen,created_at)
	          VALUES ('S','proj-1',2,'Err','unresolved',3,3,1,50,300,50)`)

	// Tags: overlapping (browser=chrome) + unique (os=linux on S).
	mustExec(`INSERT INTO issue_tags (issue_id,key,value,times_seen,last_seen) VALUES ('T','browser','chrome',2,200)`)
	mustExec(`INSERT INTO issue_tags (issue_id,key,value,times_seen,last_seen) VALUES ('S','browser','chrome',3,300)`)
	mustExec(`INSERT INTO issue_tags (issue_id,key,value,times_seen,last_seen) VALUES ('S','os','linux',1,300)`)

	// Users: u1 shared, u2 only on S → union of 2.
	mustExec(`INSERT INTO issue_users (issue_id,user_key) VALUES ('T','u1')`)
	mustExec(`INSERT INTO issue_users (issue_id,user_key) VALUES ('S','u1')`)
	mustExec(`INSERT INTO issue_users (issue_id,user_key) VALUES ('S','u2')`)

	// Event volume buckets (scope=issue): overlapping bucket 1000 + unique 2000.
	mustExec(`INSERT INTO event_buckets (scope,scope_id,bucket_ts,count) VALUES ('issue','T',1000,2)`)
	mustExec(`INSERT INTO event_buckets (scope,scope_id,bucket_ts,count) VALUES ('issue','S',1000,3)`)
	mustExec(`INSERT INTO event_buckets (scope,scope_id,bucket_ts,count) VALUES ('issue','S',2000,1)`)

	// A grouping + event under S → must repoint to T.
	mustExec(`INSERT INTO groupings (id,project_id,issue_id,grouping_key,grouping_key_hash,created_at) VALUES ('g-s','proj-1','S','k','h-s',50)`)
	mustExec(`INSERT INTO events (id,event_id,project_id,issue_id,grouping_id,received_at,timestamp) VALUES ('e-s','ev-s','proj-1','S','g-s',60,60)`)

	if err := repo.Merge(ctx, "T", []string{"S"}); err != nil {
		t.Fatalf("merge: %v", err)
	}

	// Source is gone.
	if _, err := repo.Get(ctx, "S"); !errors.Is(err, ErrIssueNotFound) {
		t.Fatalf("source Get err = %v, want ErrIssueNotFound", err)
	}

	// Target counters recomputed.
	tgt, err := repo.Get(ctx, "T")
	if err != nil {
		t.Fatalf("target Get: %v", err)
	}
	if tgt.TimesSeen != 5 || tgt.StoredEventCount != 5 {
		t.Fatalf("times_seen=%d stored=%d, want 5/5", tgt.TimesSeen, tgt.StoredEventCount)
	}
	if tgt.UsersSeen != 2 {
		t.Fatalf("users_seen=%d, want 2 (deduped u1,u2)", tgt.UsersSeen)
	}
	if tgt.FirstSeen.UnixMilli() != 50 || tgt.LastSeen.UnixMilli() != 300 {
		t.Fatalf("first=%d last=%d, want 50/300", tgt.FirstSeen.UnixMilli(), tgt.LastSeen.UnixMilli())
	}

	// Grouping + event repointed.
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM events WHERE issue_id='T'`).Scan(&n)
	if n != 1 {
		t.Fatalf("events on T = %d, want 1 (repointed from S)", n)
	}
	_ = db.QueryRow(`SELECT COUNT(*) FROM groupings WHERE issue_id='T'`).Scan(&n)
	if n != 1 {
		t.Fatalf("groupings on T = %d, want 1", n)
	}

	// Tags merged (browser=chrome 2+3=5; os=linux 1).
	var chrome int
	_ = db.QueryRow(`SELECT times_seen FROM issue_tags WHERE issue_id='T' AND key='browser' AND value='chrome'`).Scan(&chrome)
	if chrome != 5 {
		t.Fatalf("browser=chrome times_seen=%d, want 5", chrome)
	}
	_ = db.QueryRow(`SELECT COUNT(*) FROM issue_tags WHERE issue_id='T'`).Scan(&n)
	if n != 2 {
		t.Fatalf("tag rows on T = %d, want 2", n)
	}

	// Buckets merged (1000: 2+3=5; 2000: 1).
	var c1000 int
	_ = db.QueryRow(`SELECT count FROM event_buckets WHERE scope='issue' AND scope_id='T' AND bucket_ts=1000`).Scan(&c1000)
	if c1000 != 5 {
		t.Fatalf("bucket 1000 count=%d, want 5", c1000)
	}
}
