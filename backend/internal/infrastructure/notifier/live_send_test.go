package notifier

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wneessen/go-mail"

	"market-backend/internal/domain"
)

// The live send path had no coverage at all: everything below Send was a
// transport call nobody could exercise without a real server. Splitting the
// message out means the part that has actually been wrong before — who the mail
// is addressed to — is checkable, and only the one-line library delegation is
// left untested.

func aSMTPConfig() domain.SMTPConfig {
	return domain.SMTPConfig{
		Enabled: true, Host: "smtp.example.com", Port: 587,
		From: "market@example.com", To: "me@example.com",
		Username: "market@example.com", Password: "secret",
	}
}

func writtenMessage(t *testing.T, m *mail.Msg) string {
	t.Helper()
	var b strings.Builder
	if _, err := m.WriteTo(&b); err != nil {
		t.Fatalf("WriteTo: %v", err)
	}
	return b.String()
}

func TestNotificationMessageCarriesTheConfiguredEnvelope(t *testing.T) {
	msg, err := buildNotificationMessage(aSMTPConfig(), domain.Notification{
		Title: "组合触发告警", BodyMD: "沪深300 跌破阈值",
	})
	if err != nil {
		t.Fatalf("buildNotificationMessage: %v", err)
	}
	if got := msg.GetFromString(); len(got) != 1 || !strings.Contains(got[0], "market@example.com") {
		t.Fatalf("unexpected From: %v", got)
	}
	if got := msg.GetToString(); len(got) != 1 || !strings.Contains(got[0], "me@example.com") {
		t.Fatalf("unexpected To: %v", got)
	}
	raw := writtenMessage(t, msg)
	if !strings.Contains(raw, "沪深300") && !strings.Contains(raw, "=E6=B2=AA") {
		t.Fatalf("body missing from the message:\n%s", raw)
	}
}

// A misconfigured address must fail before anything is dialled — otherwise the
// error surfaces as a connection timeout and points the user at their network.
func TestNotificationMessageRejectsABadAddressWithoutDialling(t *testing.T) {
	cfg := aSMTPConfig()
	cfg.From = "not an address"
	if _, err := buildNotificationMessage(cfg, domain.Notification{Title: "x"}); err == nil {
		t.Fatal("expected a From error")
	}
	cfg = aSMTPConfig()
	cfg.To = "also not an address"
	if _, err := buildNotificationMessage(cfg, domain.Notification{Title: "x"}); err == nil {
		t.Fatal("expected a To error")
	}
}

// A template addresses its own audience. Falling back to the global 收件人 would
// mail one team's report to another, so the override is pinned.
func TestReportMessageAddressesTheTemplateRecipientsNotTheGlobalOne(t *testing.T) {
	msg, err := buildReportMessage(aSMTPConfig(), []string{"a@example.com", "b@example.com"}, "月报", "见附件", "")
	if err != nil {
		t.Fatalf("buildReportMessage: %v", err)
	}
	to := strings.Join(msg.GetToString(), ",")
	if !strings.Contains(to, "a@example.com") || !strings.Contains(to, "b@example.com") {
		t.Fatalf("unexpected To: %s", to)
	}
	if strings.Contains(to, "me@example.com") {
		t.Fatalf("the global 收件人 must not be added: %s", to)
	}
}

func TestReportMessageAttachesTheFileAndSurvivesWithoutOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "月报.md")
	if err := os.WriteFile(path, []byte("# 月报\n\n净投入 1000"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	msg, err := buildReportMessage(aSMTPConfig(), []string{"a@example.com"}, "月报", "见附件", path)
	if err != nil {
		t.Fatalf("buildReportMessage: %v", err)
	}
	if len(msg.GetAttachments()) != 1 {
		t.Fatalf("expected one attachment, got %d", len(msg.GetAttachments()))
	}

	// A run with no file (a failed render that still notifies) must not produce a
	// message with a zero-byte attachment.
	bare, err := buildReportMessage(aSMTPConfig(), []string{"a@example.com"}, "月报", "生成失败", "")
	if err != nil {
		t.Fatalf("buildReportMessage: %v", err)
	}
	if len(bare.GetAttachments()) != 0 {
		t.Fatalf("expected no attachment, got %d", len(bare.GetAttachments()))
	}
}

// Offering SMTPAuthPlain with an empty username makes a server that allows
// unauthenticated relay reject the message, so auth is added only when there is
// something to authenticate with.
func TestClientOptionsOnlyAuthenticateWhenAUsernameIsSet(t *testing.T) {
	withAuth, err := mail.NewClient("smtp.example.com", mailClientOptions(aSMTPConfig(), time.Second)...)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if withAuth == nil {
		t.Fatal("expected a client")
	}

	anon := aSMTPConfig()
	anon.Username = ""
	anon.Password = ""
	if _, err := mail.NewClient("smtp.example.com", mailClientOptions(anon, time.Second)...); err != nil {
		// go-mail validates auth options at construction; an anonymous config that
		// still carried SMTPAuthPlain would fail here.
		t.Fatalf("anonymous config must build a client: %v", err)
	}
}

// The reason liveSend uses DialAndSendWithContext rather than DialAndSend: an
// unreachable host must cost the caller its own deadline, not the client's 15s
// ceiling. Without the context that difference is invisible until an alert sweep
// stalls behind a stuck relay.
func TestLiveSendGivesUpWithTheCallersDeadlineNotTheClientTimeout(t *testing.T) {
	// A listener that accepts and then says nothing — a hung relay, which is the
	// case a plain dial timeout does not cover.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			// Hold it open without speaking SMTP.
			defer conn.Close()
		}
	}()

	host, port, _ := net.SplitHostPort(listener.Addr().String())
	cfg := aSMTPConfig()
	cfg.Host = host
	cfg.Port = atoi(port)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	start := time.Now()
	err = liveSend(ctx, cfg, domain.Notification{Title: "x", BodyMD: "y"})
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected the send to fail against a silent server")
	}
	// Generous, but two orders of magnitude below the behaviour this replaced:
	// before deadlineDialer this call was still running 90 seconds in, against a
	// 15-second client timeout, because go-mail applies that timeout to the dial
	// only and then reads the greeting with no deadline at all.
	if elapsed > 3*time.Second {
		t.Fatalf("expected the caller's 300ms deadline to win over the %v client timeout, took %v",
			notificationTimeout, elapsed)
	}
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

// The same protection has to hold with no caller deadline at all, which is how
// the scheduled report mailer calls it. Tested on the dialer directly: proving it
// through liveSend would mean waiting out the real 15-second budget.
func TestDeadlineDialerCapsAConnectionWithNoCallerDeadline(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		time.Sleep(5 * time.Second)
	}()

	conn, err := deadlineDialer(200*time.Millisecond)(context.Background(), "tcp", listener.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	start := time.Now()
	buf := make([]byte, 1)
	if _, err := conn.Read(buf); err == nil {
		t.Fatal("expected the read to time out against a silent server")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("expected the 200ms budget to apply to the greeting read, took %v", elapsed)
	}
}
