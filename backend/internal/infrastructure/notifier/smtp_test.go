package notifier

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

type fakeSMTPSource struct{ cfg domain.SMTPConfig }

func (f fakeSMTPSource) GetSMTPConfig(_ context.Context) (domain.SMTPConfig, error) {
	return f.cfg, nil
}

func TestSMTPChannel_NotConfigured(t *testing.T) {
	ch := NewSMTPChannel(fakeSMTPSource{cfg: domain.SMTPConfig{Enabled: false}})
	if err := ch.Send(context.Background(), domain.Notification{Title: "x"}); err == nil {
		t.Fatal("expected error when SMTP not configured")
	}
	if ch.Name() != "smtp" {
		t.Fatalf("expected channel name smtp, got %q", ch.Name())
	}
}

func TestSMTPChannel_SendsWhenReady(t *testing.T) {
	ch := NewSMTPChannel(fakeSMTPSource{cfg: domain.SMTPConfig{
		Host: "smtp.example.com", Port: 587, From: "a@x.com", To: "me@x.com", Enabled: true,
	}})
	var gotTitle, gotTo string
	ch.send = func(_ context.Context, cfg domain.SMTPConfig, n domain.Notification) error {
		gotTitle = n.Title
		gotTo = cfg.To
		return nil
	}
	if err := ch.Send(context.Background(), domain.Notification{Title: "AAPL alert", BodyMD: "body"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotTitle != "AAPL alert" || gotTo != "me@x.com" {
		t.Fatalf("send got title=%q to=%q", gotTitle, gotTo)
	}
}

// DialAndSend takes no context, so the caller's cancellation never reached the
// transport: an alert check against an unreachable host sat through the full
// dial timeout per notification, and shutdown could not interrupt it.
func TestSMTPChannelHandsTheCallersContextToTheTransport(t *testing.T) {
	ch := NewSMTPChannel(fakeSMTPSource{cfg: domain.SMTPConfig{
		Host: "smtp.example.com", Port: 587, From: "a@x.com", To: "me@x.com", Enabled: true,
	}})
	var got context.Context
	ch.send = func(ctx context.Context, _ domain.SMTPConfig, _ domain.Notification) error {
		got = ctx
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	if err := ch.Send(ctx, domain.Notification{Title: "x"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	cancel()
	select {
	case <-got.Done():
	default:
		t.Fatal("the transport got a context that does not follow the caller")
	}
}
