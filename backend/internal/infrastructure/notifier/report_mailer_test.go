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
	m.send = func(_ domain.SMTPConfig, recipients []string, _, _, attachmentPath string) error {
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
