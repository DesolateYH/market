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
	ch.send = func(cfg domain.SMTPConfig, n domain.Notification) error {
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
