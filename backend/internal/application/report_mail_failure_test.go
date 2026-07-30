package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/reportgen"
)

func reportSvcWithMailer(t *testing.T, mailer *recordingMailer) (*ReportService, *fakeReportRepo, string, string) {
	t.Helper()
	repo := newFakeReportRepo()
	pRepo := newFakePortfolioRepo()
	svc := NewReportService(ReportServiceArgs{
		Reports: repo, Portfolios: pRepo, LatestRun: fakeLatestRun{ok: false},
		Perf: fakePerfReader{}, Alerts: fakeAlertEventReader{},
		Renderers:  []reportgen.Renderer{reportgen.NewMarkdownRenderer()},
		ReportsDir: t.TempDir(), Mailer: mailer,
	})
	ctx := context.Background()
	pid, _ := pRepo.Create(ctx, testUserID, domain.Portfolio{
		Name: "Growth", Holdings: []domain.Holding{{Code: "AAPL", Amount: 100}},
	})
	tid, _ := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "周报", OutputFormat: domain.ReportFormatMarkdown, Sections: []string{"portfolio_overview"},
		PortfolioIDs: []string{pid}, EmailRecipients: []string{"me@example.com"},
	})
	return svc, repo, tid, pid
}

// A template configured to email is asking for the report to arrive. When the
// send fails, a run that reads "completed" with nothing else on it says the
// opposite of what happened.
func TestReportRunSaysSoWhenTheEmailFailed(t *testing.T) {
	mailer := &recordingMailer{err: errors.New("dial tcp: connection refused")}
	svc, repo, tid, _ := reportSvcWithMailer(t, mailer)
	ctx := context.Background()

	runID, err := svc.Render(ctx, testUserID, tid, "scheduled")
	if err != nil {
		t.Fatalf("a mail failure must not fail the render: %v", err)
	}
	run, err := repo.GetRun(ctx, testUserID, runID)
	if err != nil {
		t.Fatalf("GetRun: %v", err)
	}
	// The file was produced, so the run is still usable and downloadable.
	if run.Status != domain.ReportRunCompleted {
		t.Fatalf("status = %q, want completed", run.Status)
	}
	if run.FilePath == "" {
		t.Fatal("the rendered file should still be attached to the run")
	}
	if run.ErrorMessage == "" {
		t.Fatal("expected the run to record that the email did not go out")
	}
	if !strings.Contains(run.ErrorMessage, "邮件") {
		t.Fatalf("the message should name what failed: %q", run.ErrorMessage)
	}
	// The upstream SMTP text is a server detail; it must not be handed to a user.
	if strings.Contains(run.ErrorMessage, "connection refused") {
		t.Fatalf("upstream error text leaked to the user: %q", run.ErrorMessage)
	}
}

func TestReportRunStaysCleanWhenTheEmailSucceeds(t *testing.T) {
	svc, repo, tid, _ := reportSvcWithMailer(t, &recordingMailer{})
	ctx := context.Background()

	runID, err := svc.Render(ctx, testUserID, tid, "scheduled")
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	run, _ := repo.GetRun(ctx, testUserID, runID)
	if run.ErrorMessage != "" {
		t.Fatalf("a successful run should carry no message, got %q", run.ErrorMessage)
	}
}
