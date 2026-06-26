package monitors

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPollAppliesHeadersAndAuth(t *testing.T) {
	var gotAuth, gotKey, gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotKey = r.Header.Get("X-Api-Key")
		gotMethod = r.Method
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// allowPrivate so the guard permits the loopback httptest server.
	p := NewPoller(nil, NewSSRFGuard(true))
	res := p.Poll(context.Background(), Monitor{
		URL: srv.URL, Method: "POST", TimeoutMS: 5000,
		Headers: `{"X-Api-Key":"secret123"}`, AuthType: "bearer", AuthSecret: "tok",
	})
	if res.Status != StatusUp {
		t.Fatalf("status = %q (err %q), want up", res.Status, res.Err)
	}
	if gotMethod != "POST" {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotAuth != "Bearer tok" {
		t.Errorf("Authorization = %q, want 'Bearer tok'", gotAuth)
	}
	if gotKey != "secret123" {
		t.Errorf("X-Api-Key = %q, want secret123", gotKey)
	}
}

func TestPollBasicAuth(t *testing.T) {
	var user, pass string
	var ok bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok = r.BasicAuth()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p := NewPoller(nil, NewSSRFGuard(true))
	res := p.Poll(context.Background(), Monitor{
		URL: srv.URL, Method: "GET", TimeoutMS: 5000,
		AuthType: "basic", AuthUsername: "alice", AuthSecret: "hunter2",
	})
	if res.Status != StatusUp || !ok || user != "alice" || pass != "hunter2" {
		t.Fatalf("basic auth not applied: status=%q ok=%v user=%q pass=%q", res.Status, ok, user, pass)
	}
}
