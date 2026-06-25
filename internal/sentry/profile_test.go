package sentry

import "testing"

func TestParseProfileFlexFields(t *testing.T) {
	raw := []byte(`{
		"event_id":"prof1","version":"1","platform":"python",
		"profile":{
			"frames":[{"function":"main","filename":"app.py","lineno":1,"in_app":true}],
			"stacks":[[0]],
			"samples":[
				{"stack_id":0,"thread_id":7,"elapsed_since_start_ns":1000},
				{"stack_id":0,"thread_id":"7","elapsed_since_start_ns":2000}
			],
			"thread_metadata":{"7":{"name":"main"}}
		},
		"transaction":{"id":"tx1","name":"GET /","trace_id":"tr1","active_thread_id":7,"relative_start_ns":"0","relative_end_ns":"5000"}
	}`)
	pf, err := ParseProfile(raw)
	if err != nil {
		t.Fatalf("ParseProfile: %v", err)
	}
	if pf.EventID != "prof1" {
		t.Fatalf("event_id = %q", pf.EventID)
	}
	// thread_id as number and string both normalize to "7".
	if pf.Profile.Samples[0].ThreadID.String() != "7" || pf.Profile.Samples[1].ThreadID.String() != "7" {
		t.Fatalf("thread_ids = %q,%q", pf.Profile.Samples[0].ThreadID, pf.Profile.Samples[1].ThreadID)
	}
	tx := pf.Txn()
	if tx == nil || tx.ActiveThreadID.String() != "7" {
		t.Fatalf("active_thread_id = %v", tx)
	}
	if tx.RelativeEndNS != 5000 {
		t.Fatalf("relative_end_ns = %d, want 5000", tx.RelativeEndNS)
	}
}

func TestTxnPrefersSingleThenArray(t *testing.T) {
	single, _ := ParseProfile([]byte(`{"transaction":{"name":"a"},"transactions":[{"name":"b"}]}`))
	if got := single.Txn(); got == nil || got.Name != "a" {
		t.Fatalf("Txn single = %v, want a", got)
	}
	arr, _ := ParseProfile([]byte(`{"transactions":[{"name":"b"}]}`))
	if got := arr.Txn(); got == nil || got.Name != "b" {
		t.Fatalf("Txn array = %v, want b", got)
	}
	none, _ := ParseProfile([]byte(`{}`))
	if got := none.Txn(); got != nil {
		t.Fatalf("Txn none = %v, want nil", got)
	}
}
