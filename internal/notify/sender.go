package notify

import (
	"context"
	"fmt"
	"log/slog"
	"net/smtp"
	"strings"
)

// Sender delivers a plain-text message to recipients.
type Sender interface {
	Send(ctx context.Context, to []string, subject, body string) error
}

// SMTPConfig configures the SMTP sender.
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

// NewSender returns an SMTP sender when a host is configured, otherwise a
// log-only sender (useful in dev/tests where no mail server is running).
func NewSender(cfg SMTPConfig, log *slog.Logger) Sender {
	if log == nil {
		log = slog.Default()
	}
	if strings.TrimSpace(cfg.Host) == "" {
		return logSender{log: log}
	}
	return smtpSender{cfg: cfg}
}

// logSender just logs the message — the no-SMTP fallback.
type logSender struct{ log *slog.Logger }

func (s logSender) Send(_ context.Context, to []string, subject, body string) error {
	s.log.Info("email (no SMTP configured; logging only)",
		"to", strings.Join(to, ","), "subject", subject, "body", body)
	return nil
}

// smtpSender sends via net/smtp. PlainAuth is used only when a username is set;
// otherwise it connects unauthenticated (e.g. a local mailpit/maildev).
type smtpSender struct{ cfg SMTPConfig }

func (s smtpSender) Send(_ context.Context, to []string, subject, body string) error {
	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port)
	var auth smtp.Auth
	if s.cfg.Username != "" {
		auth = smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)
	}
	msg := buildMessage(s.cfg.From, to, subject, body)
	return smtp.SendMail(addr, auth, s.cfg.From, to, msg)
}

func buildMessage(from string, to []string, subject, body string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(to, ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", subject)
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(strings.ReplaceAll(body, "\n", "\r\n"))
	return []byte(b.String())
}
