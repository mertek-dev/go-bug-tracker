package notify

import (
	"context"
	"strings"
	"testing"
)

type fakeSender struct {
	calls int
	to    []string
	subj  string
	body  string
}

func (f *fakeSender) Send(_ context.Context, to []string, subject, body string) error {
	f.calls++
	f.to, f.subj, f.body = to, subject, body
	return nil
}

func recipients(emails ...string) RecipientFunc {
	return func(context.Context) ([]string, error) { return emails, nil }
}

func projectNamed(name string) ProjectNameFunc {
	return func(context.Context, string) (string, error) { return name, nil }
}

func TestIssueAlertNew(t *testing.T) {
	fs := &fakeSender{}
	s := NewService(Config{
		Sender:      fs,
		BaseURL:     "https://bt.example.com/",
		Recipients:  recipients("a@x.com", "b@x.com"),
		ProjectName: projectNamed("Checkout API"),
	})
	s.IssueAlert(context.Background(), Alert{
		Kind: KindNew, ProjectID: "p1", IssueID: "i1", ShortID: 7,
		Title: "TypeError: x is undefined", Culprit: "/checkout", Level: "error",
	})

	if fs.calls != 1 {
		t.Fatalf("calls = %d, want 1", fs.calls)
	}
	if len(fs.to) != 2 {
		t.Fatalf("recipients = %v", fs.to)
	}
	if !strings.Contains(fs.subj, "Checkout API") || !strings.Contains(fs.subj, "New issue") {
		t.Fatalf("subject = %q", fs.subj)
	}
	if !strings.Contains(fs.body, "TypeError: x is undefined") {
		t.Fatalf("body missing title: %q", fs.body)
	}
	if !strings.Contains(fs.body, "https://bt.example.com/projects/p1/issues/i1") {
		t.Fatalf("body missing link: %q", fs.body)
	}
}

func TestIssueAlertRegression(t *testing.T) {
	fs := &fakeSender{}
	s := NewService(Config{Sender: fs, Recipients: recipients("a@x.com"), ProjectName: projectNamed("API")})
	s.IssueAlert(context.Background(), Alert{Kind: KindRegression, Title: "boom"})
	if !strings.Contains(fs.subj, "Regression") {
		t.Fatalf("subject = %q, want Regression", fs.subj)
	}
}

func TestIssueAlertNoRecipientsSkips(t *testing.T) {
	fs := &fakeSender{}
	s := NewService(Config{Sender: fs, Recipients: recipients()})
	s.IssueAlert(context.Background(), Alert{Kind: KindNew, Title: "x"})
	if fs.calls != 0 {
		t.Fatalf("calls = %d, want 0 (no recipients)", fs.calls)
	}
}

func TestIssueAlertNilSenderSkips(t *testing.T) {
	s := NewService(Config{Recipients: recipients("a@x.com")})
	// Must not panic.
	s.IssueAlert(context.Background(), Alert{Kind: KindNew, Title: "x"})
}

func TestBuildMessageHeaders(t *testing.T) {
	msg := string(buildMessage("from@x.com", []string{"a@x.com", "b@x.com"}, "Subj", "line1\nline2"))
	for _, want := range []string{
		"From: from@x.com\r\n",
		"To: a@x.com, b@x.com\r\n",
		"Subject: Subj\r\n",
		"Content-Type: text/plain; charset=utf-8\r\n",
		"line1\r\nline2",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message missing %q:\n%s", want, msg)
		}
	}
}
