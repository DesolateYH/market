package notifier

import (
	"context"
	"fmt"

	"github.com/wneessen/go-mail"

	"market-backend/internal/domain"
)

// SMTPConfigSource provides the current SMTP settings at send time (so config
// changes take effect without rebuilding the channel).
type SMTPConfigSource interface {
	GetSMTPConfig(ctx context.Context) (domain.SMTPConfig, error)
}

// sendFunc abstracts the actual transmission so tests can inject a fake.
type sendFunc func(cfg domain.SMTPConfig, n domain.Notification) error

type SMTPChannel struct {
	source SMTPConfigSource
	send   sendFunc
}

func NewSMTPChannel(source SMTPConfigSource) *SMTPChannel {
	return &SMTPChannel{source: source, send: liveSend}
}

func (c *SMTPChannel) Name() string { return "smtp" }

func (c *SMTPChannel) Send(ctx context.Context, n domain.Notification) error {
	cfg, err := c.source.GetSMTPConfig(ctx)
	if err != nil {
		return fmt.Errorf("smtp: load config: %w", err)
	}
	if !cfg.Ready() {
		return fmt.Errorf("smtp: not configured")
	}
	return c.send(cfg, n)
}

func liveSend(cfg domain.SMTPConfig, n domain.Notification) error {
	m := mail.NewMsg()
	if err := m.From(cfg.From); err != nil {
		return fmt.Errorf("smtp: from: %w", err)
	}
	if err := m.To(cfg.To); err != nil {
		return fmt.Errorf("smtp: to: %w", err)
	}
	m.Subject(n.Title)
	m.SetBodyString(mail.TypeTextPlain, n.BodyMD)

	opts := []mail.Option{mail.WithPort(cfg.Port), mail.WithTimeout(15_000_000_000)}
	if cfg.Username != "" {
		opts = append(opts, mail.WithSMTPAuth(mail.SMTPAuthPlain), mail.WithUsername(cfg.Username), mail.WithPassword(cfg.Password))
	}
	client, err := mail.NewClient(cfg.Host, opts...)
	if err != nil {
		return fmt.Errorf("smtp: client: %w", err)
	}
	return client.DialAndSend(m)
}
