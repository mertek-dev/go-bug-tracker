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
	text  string
	html  string
}

func (f *fakeSender) Send(_ context.Context, to []string, msg Message) error {
	f.calls++
	f.to, f.subj, f.text, f.html = to, msg.Subject, msg.Text, msg.HTML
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
	if !strings.Contains(fs.text, "TypeError: x is undefined") {
		t.Fatalf("text body missing title: %q", fs.text)
	}
	if !strings.Contains(fs.text, "https://bt.example.com/projects/p1/issues/i1") {
		t.Fatalf("text body missing link: %q", fs.text)
	}
	// The HTML alternative carries the same content in the shared template.
	if !strings.Contains(fs.html, "TypeError: x is undefined") ||
		!strings.Contains(fs.html, "https://bt.example.com/projects/p1/issues/i1") {
		t.Fatalf("html body missing content:\n%s", fs.html)
	}
	if !strings.Contains(fs.html, "<!DOCTYPE html>") {
		t.Fatalf("html body not a full document:\n%s", fs.html)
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
	// Text-only message → single text/plain part.
	txt := string(buildMessage("from@x.com", []string{"a@x.com", "b@x.com"},
		Message{Subject: "Subj", Text: "line1\nline2"}))
	for _, want := range []string{
		"From: from@x.com\r\n",
		"To: a@x.com, b@x.com\r\n",
		"Subject: Subj\r\n",
		"Content-Type: text/plain; charset=utf-8\r\n",
		"line1\r\nline2",
	} {
		if !strings.Contains(txt, want) {
			t.Fatalf("text message missing %q:\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "multipart") {
		t.Fatalf("text-only message should not be multipart:\n%s", txt)
	}

	// With HTML → multipart/alternative carrying both parts.
	mp := string(buildMessage("from@x.com", []string{"a@x.com"},
		Message{Subject: "S", Text: "hello", HTML: "<p>hi</p>"}))
	for _, want := range []string{
		"Content-Type: multipart/alternative; boundary=",
		"Content-Type: text/plain; charset=utf-8",
		"Content-Type: text/html; charset=utf-8",
		"<p>hi</p>",
		"hello",
	} {
		if !strings.Contains(mp, want) {
			t.Fatalf("multipart message missing %q:\n%s", want, mp)
		}
	}
}
