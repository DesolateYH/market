package notifier

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/wneessen/go-mail"

	"market-backend/internal/domain"
)

// SMTPConfigSource provides the current SMTP settings at send time (so config
// changes take effect without rebuilding the channel).
type SMTPConfigSource interface {
	GetSMTPConfig(ctx context.Context) (domain.SMTPConfig, error)
}

// sendFunc abstracts the actual transmission so tests can inject a fake.
type sendFunc func(ctx context.Context, cfg domain.SMTPConfig, n domain.Notification) error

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
	return c.send(ctx, cfg, n)
}

// notificationTimeout bounds one notification send. It is a ceiling, not a
// budget: the caller's context still wins, and usually cuts in first.
const notificationTimeout = 15 * time.Second

// buildNotificationMessage turns a notification into the message that goes on
// the wire. Split out from the transport so the addressing — the part that has
// actually been wrong before, and the part a live send cannot be asked about in
// a test — is checkable without a server.
func buildNotificationMessage(cfg domain.SMTPConfig, n domain.Notification) (*mail.Msg, error) {
	m := mail.NewMsg()
	if err := m.From(cfg.From); err != nil {
		return nil, fmt.Errorf("smtp: from: %w", err)
	}
	if err := m.To(cfg.To); err != nil {
		return nil, fmt.Errorf("smtp: to: %w", err)
	}
	m.Subject(n.Title)
	m.SetBodyString(mail.TypeTextPlain, n.BodyMD)
	return m, nil
}

// deadlineDialer stamps an absolute deadline on the connection itself.
//
// go-mail applies WithTimeout to the dial only: once the TCP connection is up it
// reads the server's greeting with no deadline set, so a relay that accepts the
// connection and then says nothing — a firewall silently dropping, a hung MTA —
// blocks the send forever. Neither the client timeout nor the caller's context
// ends it, which was verified by test before this existed: the send was still
// running 90 seconds into a 15-second timeout.
//
// That matters here because notifications are sent from the 15-minute alert
// sweep and from report generation; a send that never returns leaks a goroutine
// every quarter of an hour and blocks a graceful shutdown.
//
// The deadline covers the whole conversation rather than each read, which is the
// intent: timeout is a total budget for delivering one message. The caller's own
// deadline wins when it is sooner.
func deadlineDialer(timeout time.Duration) mail.DialContextFunc {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		dialer := &net.Dialer{}
		conn, err := dialer.DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		deadline := time.Now().Add(timeout)
		if callerDeadline, ok := ctx.Deadline(); ok && callerDeadline.Before(deadline) {
			deadline = callerDeadline
		}
		if err := conn.SetDeadline(deadline); err != nil {
			_ = conn.Close()
			return nil, err
		}
		return conn, nil
	}
}

// mailClientOptions builds the transport options. Auth is added only when a
// username is configured: offering SMTPAuthPlain with an empty username makes a
// server that allows unauthenticated relay reject the message outright.
func mailClientOptions(cfg domain.SMTPConfig, timeout time.Duration) []mail.Option {
	opts := []mail.Option{
		mail.WithPort(cfg.Port),
		mail.WithTimeout(timeout),
		mail.WithDialContextFunc(deadlineDialer(timeout)),
	}
	if cfg.Username != "" {
		opts = append(opts, mail.WithSMTPAuth(mail.SMTPAuthPlain), mail.WithUsername(cfg.Username), mail.WithPassword(cfg.Password))
	}
	return opts
}

func liveSend(ctx context.Context, cfg domain.SMTPConfig, n domain.Notification) error {
	m, err := buildNotificationMessage(cfg, n)
	if err != nil {
		return err
	}
	client, err := mail.NewClient(cfg.Host, mailClientOptions(cfg, notificationTimeout)...)
	if err != nil {
		return fmt.Errorf("smtp: client: %w", err)
	}
	// WithContext, not DialAndSend: the dial+send otherwise ignores the caller
	// entirely, so an alert check or a shutdown waits out the full timeout for
	// every notification against an unreachable host.
	return client.DialAndSendWithContext(ctx, m)
}
