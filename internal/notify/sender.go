package notify

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/smtp"
	"strings"
)

// Message is one email: a subject, an optional HTML body, and a plain-text body
// (always required as the legacy fallback). When HTML is set the sender ships
// multipart/alternative so modern clients render HTML and everything else falls
// back to text.
type Message struct {
	Subject string
	HTML    string
	Text    string
}

// Sender delivers a message to recipients.
type Sender interface {
	Send(ctx context.Context, to []string, msg Message) error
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

// logSender just logs the message — the no-SMTP fallback. It logs the plain-text
// body (not the HTML) so the console stays readable and links are visible.
type logSender struct{ log *slog.Logger }

func (s logSender) Send(_ context.Context, to []string, msg Message) error {
	s.log.Info("email (no SMTP configured; logging only)",
		"to", strings.Join(to, ","), "subject", msg.Subject, "body", msg.Text)
	return nil
}

// smtpSender sends via net/smtp. PlainAuth is used only when a username is set;
// otherwise it connects unauthenticated (e.g. a local mailpit/maildev).
type smtpSender struct{ cfg SMTPConfig }

func (s smtpSender) Send(_ context.Context, to []string, msg Message) error {
	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port)
	var auth smtp.Auth
	if s.cfg.Username != "" {
		auth = smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)
	}
	return smtp.SendMail(addr, auth, s.cfg.From, to, buildMessage(s.cfg.From, to, msg))
}

func buildMessage(from string, to []string, msg Message) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(to, ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", msg.Subject)
	b.WriteString("MIME-Version: 1.0\r\n")

	text := crlf(msg.Text)
	if strings.TrimSpace(msg.HTML) == "" {
		// Text-only.
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
		b.WriteString(text)
		return []byte(b.String())
	}

	// multipart/alternative: text first (lowest fidelity), then HTML. Clients
	// pick the richest part they understand.
	boundary := randomBoundary()
	fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", boundary)
	fmt.Fprintf(&b, "--%s\r\n", boundary)
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
	b.WriteString(text)
	b.WriteString("\r\n\r\n")
	fmt.Fprintf(&b, "--%s\r\n", boundary)
	b.WriteString("Content-Type: text/html; charset=utf-8\r\n\r\n")
	b.WriteString(crlf(msg.HTML))
	b.WriteString("\r\n\r\n")
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return []byte(b.String())
}

func crlf(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

func randomBoundary() string {
	var buf [16]byte
	_, _ = rand.Read(buf[:])
	return "gobt_" + hex.EncodeToString(buf[:])
}
