package notifier

import (
	"context"
	"fmt"

	"github.com/wneessen/go-mail"

	"market-backend/internal/domain"
)

// reportSendFunc abstracts attachment-email transmission (injectable in tests).
type reportSendFunc func(ctx context.Context, cfg domain.SMTPConfig, recipients []string, subject, body, attachmentPath string) error

// ReportMailer sends a report file as an email attachment to explicit recipients,
// using the stored SMTP host/auth/from. Separate from SMTPChannel (notifications).
type ReportMailer struct {
	source SMTPConfigSource
	send   reportSendFunc
}

func NewReportMailer(source SMTPConfigSource) *ReportMailer {
	return &ReportMailer{source: source, send: liveReportSend}
}

// Send emails the attachment. recipients overrides cfg.To (a template's own list).
func (m *ReportMailer) Send(ctx context.Context, recipients []string, subject, body, attachmentPath string) error {
	if len(recipients) == 0 {
		return nil // nothing to do
	}
	cfg, err := m.source.GetSMTPConfig(ctx)
	if err != nil {
		return fmt.Errorf("report mail: load config: %w", err)
	}
	// For reports we require host/from/auth-enabled but use explicit recipients,
	// so we check the transport bits rather than cfg.To.
	if !cfg.Enabled || cfg.Host == "" || cfg.Port == 0 || cfg.From == "" {
		return fmt.Errorf("report mail: smtp not configured")
	}
	return m.send(ctx, cfg, recipients, subject, body, attachmentPath)
}

func liveReportSend(ctx context.Context, cfg domain.SMTPConfig, recipients []string, subject, body, attachmentPath string) error {
	msg := mail.NewMsg()
	if err := msg.From(cfg.From); err != nil {
		return fmt.Errorf("report mail: from: %w", err)
	}
	if err := msg.To(recipients...); err != nil {
		return fmt.Errorf("report mail: to: %w", err)
	}
	msg.Subject(subject)
	msg.SetBodyString(mail.TypeTextPlain, body)
	if attachmentPath != "" {
		msg.AttachFile(attachmentPath)
	}
	opts := []mail.Option{mail.WithPort(cfg.Port), mail.WithTimeout(20_000_000_000)}
	if cfg.Username != "" {
		opts = append(opts, mail.WithSMTPAuth(mail.SMTPAuthPlain), mail.WithUsername(cfg.Username), mail.WithPassword(cfg.Password))
	}
	client, err := mail.NewClient(cfg.Host, opts...)
	if err != nil {
		return fmt.Errorf("report mail: client: %w", err)
	}
	return client.DialAndSendWithContext(ctx, msg)
}
