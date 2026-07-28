package notifier

import (
	"context"
	"testing"

	"market-backend/internal/domain"
)

func TestReportMailer_NoRecipientsNoop(t *testing.T) {
	m := NewReportMailer(fakeSMTPSource{cfg: domain.SMTPConfig{Enabled: true, Host: "h", Port: 25, From: "a@x"}})
	if err := m.Send(context.Background(), nil, "s", "b", "/tmp/x"); err != nil {
		t.Fatalf("expected no-op for empty recipients, got %v", err)
	}
}

func TestReportMailer_NotConfigured(t *testing.T) {
	m := NewReportMailer(fakeSMTPSource{cfg: domain.SMTPConfig{Enabled: false}})
	if err := m.Send(context.Background(), []string{"me@x"}, "s", "b", "/tmp/x"); err == nil {
		t.Fatal("expected error when smtp not configured")
	}
}

func TestReportMailer_SendsWhenReady(t *testing.T) {
	m := NewReportMailer(fakeSMTPSource{cfg: domain.SMTPConfig{Enabled: true, Host: "h", Port: 587, From: "a@x"}})
	var gotRecipients []string
	var gotAttach string
	m.send = func(_ context.Context, _ domain.SMTPConfig, recipients []string, _, _, attachmentPath string) error {
		gotRecipients = recipients
		gotAttach = attachmentPath
		return nil
	}
	if err := m.Send(context.Background(), []string{"a@x", "b@x"}, "Report", "see attached", "/data/reports/r.xlsx"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(gotRecipients) != 2 || gotAttach != "/data/reports/r.xlsx" {
		t.Fatalf("send got recipients=%v attach=%q", gotRecipients, gotAttach)
	}
}

// Same for the attachment mailer: a report emailed to a hung SMTP host held
// the scheduled-report job for the full dial timeout regardless of shutdown.
func TestReportMailerHandsTheCallersContextToTheTransport(t *testing.T) {
	m := NewReportMailer(fakeSMTPSource{cfg: domain.SMTPConfig{Enabled: true, Host: "h", Port: 587, From: "a@x"}})
	var got context.Context
	m.send = func(ctx context.Context, _ domain.SMTPConfig, _ []string, _, _, _ string) error {
		got = ctx
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	if err := m.Send(ctx, []string{"me@x"}, "s", "b", ""); err != nil {
		t.Fatalf("Send: %v", err)
	}
	cancel()
	select {
	case <-got.Done():
	default:
		t.Fatal("the transport got a context that does not follow the caller")
	}
}
