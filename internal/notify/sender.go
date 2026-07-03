package notify

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/wneessen/go-mail"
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
	// UseSSL selects implicit TLS (SMTPS — the connection is wrapped in TLS from
	// the start, typically port 465). When false the sender uses opportunistic
	// STARTTLS: upgrade if the server offers it, else send in plaintext.
	UseSSL bool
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

// smtpSender sends via github.com/wneessen/go-mail, which builds the MIME message
// and speaks SMTP with SSL/TLS or STARTTLS. Auth is auto-negotiated (PLAIN/LOGIN/
// CRAM-MD5 as the server offers) only when a username is set; otherwise it
// connects unauthenticated (e.g. a local mailpit/maildev).
type smtpSender struct{ cfg SMTPConfig }

// buildMsg assembles the go-mail message: plain text always, HTML attached as
// the richer multipart/alternative when present.
func buildMsg(from string, to []string, msg Message) (*mail.Msg, error) {
	m := mail.NewMsg()
	if err := m.From(from); err != nil {
		return nil, fmt.Errorf("smtp: from %q: %w", from, err)
	}
	if err := m.To(to...); err != nil {
		return nil, fmt.Errorf("smtp: recipients: %w", err)
	}
	m.Subject(msg.Subject)
	m.SetBodyString(mail.TypeTextPlain, msg.Text)
	if strings.TrimSpace(msg.HTML) != "" {
		m.AddAlternativeString(mail.TypeTextHTML, msg.HTML)
	}
	return m, nil
}

func (s smtpSender) Send(ctx context.Context, to []string, msg Message) error {
	m, err := buildMsg(s.cfg.From, to, msg)
	if err != nil {
		return err
	}

	opts := []mail.Option{
		mail.WithPort(s.cfg.Port),
		mail.WithTimeout(30 * time.Second),
	}
	if s.cfg.UseSSL {
		opts = append(opts, mail.WithSSL())
	} else {
		// Opportunistic STARTTLS keeps a TLS-less local mailpit working while
		// still upgrading against real servers that advertise STARTTLS. (go-mail
		// defaults to TLSMandatory, which would reject a plaintext-only server.)
		opts = append(opts, mail.WithTLSPolicy(mail.TLSOpportunistic))
	}
	if s.cfg.Username != "" {
		opts = append(opts,
			mail.WithSMTPAuth(mail.SMTPAuthAutoDiscover),
			mail.WithUsername(s.cfg.Username),
			mail.WithPassword(s.cfg.Password),
		)
	}

	c, err := mail.NewClient(s.cfg.Host, opts...)
	if err != nil {
		return fmt.Errorf("smtp: new client: %w", err)
	}
	if err := c.DialAndSendWithContext(ctx, m); err != nil {
		return fmt.Errorf("smtp: send: %w", err)
	}
	return nil
}
