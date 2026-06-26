package alerts

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"testing"
	"time"
)

func slackSvc() *Service {
	return NewService(Config{
		BaseURL:            "https://bt.example.com",
		SlackClientID:      "cid",
		SlackClientSecret:  "csecret",
		SlackSigningSecret: "signsecret",
	})
}

func TestSlackEnabledAndAuthorizeURL(t *testing.T) {
	s := slackSvc()
	if !s.SlackEnabled() {
		t.Fatal("expected SlackEnabled with id+secret")
	}
	u := s.SlackAuthorizeURL("st8")
	for _, want := range []string{
		"client_id=cid", "scope=chat", "state=st8",
		"redirect_uri=https%3A%2F%2Fbt.example.com%2Fapi%2Fslack%2Foauth%2Fcallback",
	} {
		if !strings.Contains(u, want) {
			t.Errorf("authorize URL missing %q: %s", want, u)
		}
	}
	if NewService(Config{}).SlackEnabled() {
		t.Error("SlackEnabled should be false without credentials")
	}
}

func TestSlackStateRoundTrip(t *testing.T) {
	s := slackSvc()
	st := s.SignState("proj-123")
	pid, ok := s.VerifyState(st)
	if !ok || pid != "proj-123" {
		t.Fatalf("verify state = (%q,%v), want (proj-123,true)", pid, ok)
	}
	if _, ok := s.VerifyState("proj-123.deadbeef"); ok {
		t.Error("tampered state should not verify")
	}
	if _, ok := s.VerifyState("nope"); ok {
		t.Error("malformed state should not verify")
	}
}

func TestVerifySlackRequest(t *testing.T) {
	s := slackSvc()
	body := []byte("payload=%7B%22type%22%3A%22block_actions%22%7D")
	ts := strconv.FormatInt(time.Now().Unix(), 10)

	mac := hmac.New(sha256.New, []byte("signsecret"))
	mac.Write([]byte("v0:" + ts + ":"))
	mac.Write(body)
	sig := "v0=" + hex.EncodeToString(mac.Sum(nil))

	if !s.VerifySlackRequest(ts, sig, body) {
		t.Error("valid signature should verify")
	}
	if s.VerifySlackRequest(ts, "v0=bad", body) {
		t.Error("bad signature should fail")
	}
	// Stale timestamp (>5 min) rejected even with a correct MAC.
	old := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
	mac2 := hmac.New(sha256.New, []byte("signsecret"))
	mac2.Write([]byte("v0:" + old + ":"))
	mac2.Write(body)
	if s.VerifySlackRequest(old, "v0="+hex.EncodeToString(mac2.Sum(nil)), body) {
		t.Error("stale timestamp should fail")
	}
}

func TestBuildSlackBlocks(t *testing.T) {
	s := slackSvc()
	// issue event → actions block with resolve/ignore + value projectID|issueID
	issue := s.buildSlackBlocks(Event{Trigger: TriggerNewIssue, ProjectID: "p1", IssueID: "i1", Title: "boom", Level: "error"})
	var actions map[string]any
	for _, b := range issue {
		if b["type"] == "actions" {
			actions = b
		}
	}
	if actions == nil {
		t.Fatal("issue alert should include an actions block")
	}
	els, _ := actions["elements"].([]map[string]any)
	if len(els) < 2 || els[0]["action_id"] != "resolve" || els[1]["action_id"] != "ignore" {
		t.Fatalf("expected resolve+ignore actions, got %+v", els)
	}
	if els[0]["value"] != "p1|i1" {
		t.Errorf("action value = %v, want p1|i1", els[0]["value"])
	}

	// monitor event → no actions block
	mon := s.buildSlackBlocks(Event{Trigger: TriggerMonitorFail, ProjectID: "p1", MonitorName: "cron", Detail: "missed"})
	for _, b := range mon {
		if b["type"] == "actions" {
			t.Error("monitor alert should not include actions")
		}
	}
}
