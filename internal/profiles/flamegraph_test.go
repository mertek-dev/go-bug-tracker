package profiles

import (
	"testing"

	"go-bug-tracker/internal/sentry"
)

// sampleProfile: frames main(0)/handler(1)/db_query(2); stacks stored leaf→root.
// thread 1: stack0 ×2 (main→handler), stack1 ×1 (main→handler→db_query).
// thread 2: stack0 ×1.
const sampleProfile = `{
	"event_id":"prof1","version":"1","platform":"python","release":"1.0","environment":"prod",
	"profile":{
		"frames":[
			{"function":"main","filename":"app.py","lineno":1,"in_app":true},
			{"function":"handler","filename":"app.py","lineno":10,"in_app":true},
			{"function":"db_query","filename":"db.py","lineno":5,"in_app":false}
		],
		"stacks":[[1,0],[2,1,0]],
		"samples":[
			{"stack_id":0,"thread_id":"1","elapsed_since_start_ns":0},
			{"stack_id":0,"thread_id":"1","elapsed_since_start_ns":10000000},
			{"stack_id":1,"thread_id":"1","elapsed_since_start_ns":20000000},
			{"stack_id":0,"thread_id":"2","elapsed_since_start_ns":5000000}
		],
		"thread_metadata":{"1":{"name":"main"},"2":{"name":"worker"}}
	},
	"transaction":{"id":"tx1","name":"GET /","trace_id":"trace1","active_thread_id":"1"}
}`

func child(n *FlameNode, name string) *FlameNode {
	for _, c := range n.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestBuildFlamegraphActiveThread(t *testing.T) {
	pf, err := sentry.ParseProfile([]byte(sampleProfile))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	fg := BuildFlamegraph(pf, "") // empty → active thread (1)

	if fg.ThreadID != "1" {
		t.Fatalf("thread = %q, want 1", fg.ThreadID)
	}
	if fg.SampleCount != 3 {
		t.Fatalf("sample_count = %d, want 3", fg.SampleCount)
	}
	if len(fg.Threads) != 2 || fg.Threads[0].ID != "1" || fg.Threads[0].SampleCount != 3 {
		t.Fatalf("threads = %+v, want busiest-first [1:3, 2:1]", fg.Threads)
	}
	if fg.Threads[0].Name != "main" {
		t.Fatalf("thread name = %q, want main", fg.Threads[0].Name)
	}

	// root → main → handler → db_query (stacks reversed leaf→root to root→leaf).
	if fg.Root.Value != 3 {
		t.Fatalf("root value = %d, want 3", fg.Root.Value)
	}
	main := child(fg.Root, "main")
	if main == nil || main.Value != 3 {
		t.Fatalf("main = %+v, want value 3", main)
	}
	handler := child(main, "handler")
	if handler == nil || handler.Value != 3 || handler.Self != 2 {
		t.Fatalf("handler = %+v, want value 3 self 2", handler)
	}
	db := child(handler, "db_query")
	if db == nil || db.Value != 1 || db.Self != 1 {
		t.Fatalf("db_query = %+v, want value 1 self 1", db)
	}
	if db.InApp {
		t.Fatalf("db_query should be system (in_app false)")
	}
}

func TestBuildFlamegraphSelectedThread(t *testing.T) {
	pf, _ := sentry.ParseProfile([]byte(sampleProfile))
	fg := BuildFlamegraph(pf, "2")
	if fg.SampleCount != 1 {
		t.Fatalf("sample_count = %d, want 1", fg.SampleCount)
	}
	main := child(fg.Root, "main")
	handler := child(main, "handler")
	if handler == nil || handler.Self != 1 {
		t.Fatalf("worker handler = %+v, want self 1", handler)
	}
	if child(handler, "db_query") != nil {
		t.Fatalf("worker thread should not reach db_query")
	}
}

func TestBuildFlamegraphChildrenSortedHeaviestFirst(t *testing.T) {
	raw := `{
		"event_id":"p","profile":{
			"frames":[{"function":"root"},{"function":"light"},{"function":"heavy"}],
			"stacks":[[1,0],[2,0]],
			"samples":[
				{"stack_id":0,"thread_id":"1"},
				{"stack_id":1,"thread_id":"1"},
				{"stack_id":1,"thread_id":"1"}
			]
		}
	}`
	pf, _ := sentry.ParseProfile([]byte(raw))
	fg := BuildFlamegraph(pf, "1")
	r := child(fg.Root, "root")
	if r == nil || len(r.Children) != 2 {
		t.Fatalf("root children = %+v", r)
	}
	if r.Children[0].Name != "heavy" || r.Children[1].Name != "light" {
		t.Fatalf("children order = %q,%q, want heavy,light", r.Children[0].Name, r.Children[1].Name)
	}
}
