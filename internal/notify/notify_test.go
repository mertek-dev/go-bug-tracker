package notify

import (
	"context"
	"strings"
	"testing"

	"github.com/wneessen/go-mail"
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

// render writes a built message's MIME to a string for assertions.
func render(t *testing.T, m *mail.Msg) string {
	t.Helper()
	var b strings.Builder
	if _, err := m.WriteTo(&b); err != nil {
		t.Fatalf("WriteTo: %v", err)
	}
	return b.String()
}

func TestBuildMsgHeaders(t *testing.T) {
	// Text-only message → single text/plain part, no multipart.
	m, err := buildMsg("from@x.com", []string{"a@x.com", "b@x.com"},
		Message{Subject: "Subj", Text: "line1\nline2"})
	if err != nil {
		t.Fatalf("buildMsg: %v", err)
	}
	txt := render(t, m)
	for _, want := range []string{
		"from@x.com",
		"a@x.com",
		"b@x.com",
		"Subject: Subj",
		"text/plain",
	} {
		if !strings.Contains(txt, want) {
			t.Fatalf("text message missing %q:\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "multipart") {
		t.Fatalf("text-only message should not be multipart:\n%s", txt)
	}

	// With HTML → multipart/alternative carrying both parts.
	m, err = buildMsg("from@x.com", []string{"a@x.com"},
		Message{Subject: "S", Text: "hello", HTML: "<p>hi</p>"})
	if err != nil {
		t.Fatalf("buildMsg: %v", err)
	}
	mp := render(t, m)
	for _, want := range []string{
		"multipart/alternative",
		"text/plain",
		"text/html",
	} {
		if !strings.Contains(mp, want) {
			t.Fatalf("multipart message missing %q:\n%s", want, mp)
		}
	}
}

func TestNewSenderSelectsImplementation(t *testing.T) {
	if _, ok := NewSender(SMTPConfig{}, nil).(logSender); !ok {
		t.Fatal("empty host should yield the log-only sender")
	}
	if _, ok := NewSender(SMTPConfig{Host: "smtp.example.com"}, nil).(smtpSender); !ok {
		t.Fatal("configured host should yield the smtp sender")
	}
}
