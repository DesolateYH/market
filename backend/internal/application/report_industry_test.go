package application

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/reportgen"
)

type fakeReportIndustry struct {
	mix    domain.IndustryMix
	err    error
	called int
}

func (f *fakeReportIndustry) IndustryMix(_ context.Context, _, _ string) (domain.IndustryMix, error) {
	f.called++
	return f.mix, f.err
}

func reportWithIndustry(t *testing.T, industry ReportIndustryReader) (*ReportService, PortfolioRepo, string) {
	t.Helper()
	repo := newFakeReportRepo()
	pRepo := newFakePortfolioRepo()
	dir := t.TempDir()
	svc := NewReportService(ReportServiceArgs{
		Reports:    repo,
		Portfolios: pRepo,
		LatestRun:  fakeLatestRun{ok: false},
		Perf:       fakePerfReader{},
		Alerts:     fakeAlertEventReader{},
		Industry:   industry,
		Renderers:  []reportgen.Renderer{reportgen.NewMarkdownRenderer()},
		ReportsDir: dir,
	})
	return svc, pRepo, dir
}

func renderedBody(t *testing.T, svc *ReportService, repo PortfolioRepo, sections []string) string {
	t.Helper()
	ctx := context.Background()
	pid, err := repo.Create(ctx, testUserID, domain.Portfolio{
		Name: "主组合", Holdings: []domain.Holding{{Code: "110022", Amount: 10000}},
	})
	if err != nil {
		t.Fatalf("create portfolio: %v", err)
	}
	tid, err := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "月报", OutputFormat: domain.ReportFormatMarkdown,
		Sections: sections, PortfolioIDs: []string{pid},
	})
	if err != nil {
		t.Fatalf("create template: %v", err)
	}
	runID, err := svc.Render(ctx, testUserID, tid, "manual")
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	run, err := svc.GetRun(ctx, testUserID, runID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	body, err := os.ReadFile(run.FilePath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	return string(body)
}

// The section is opt-in, and picking it has to actually reach the classifier.
func TestReportRendersTheIndustryMixWhenTheSectionIsPicked(t *testing.T) {
	industry := &fakeReportIndustry{mix: domain.IndustryMix{
		TotalAmount:      10000,
		ClassifiedAmount: 6000,
		Slices:           []domain.IndustrySlice{{Industry: "白酒Ⅱ", Amount: 6000, WeightPct: 60, ViaCodes: []string{"600519"}}},
		Uncategorized:    []domain.UncategorizedAmount{{Code: "110022", Amount: 4000, Reason: "基金未披露的仓位"}},
	}}
	svc, repo, _ := reportWithIndustry(t, industry)

	body := renderedBody(t, svc, repo, []string{string(domain.SectionIndustryMix)})
	if !strings.Contains(body, "白酒Ⅱ") || !strings.Contains(body, "基金未披露的仓位") {
		t.Fatalf("industry section missing:\n%s", body)
	}
	if industry.called != 1 {
		t.Fatalf("classifier called %d times, want 1", industry.called)
	}
}

// Classifying a book means a look-through plus one upstream call per code. A
// template that did not ask for the section must not pay for it.
func TestReportDoesNotClassifyWhenTheSectionIsNotPicked(t *testing.T) {
	industry := &fakeReportIndustry{}
	svc, repo, _ := reportWithIndustry(t, industry)

	renderedBody(t, svc, repo, []string{string(domain.SectionPortfolioOverview)})
	if industry.called != 0 {
		t.Fatalf("classifier called %d times for a template that did not ask", industry.called)
	}
}

// The classifier reaches out to a live upstream. One that is down leaves the
// section out — a table of zeroes would say the book holds nothing anywhere.
func TestReportOmitsTheIndustryMixWhenTheClassifierFails(t *testing.T) {
	svc, repo, _ := reportWithIndustry(t, &fakeReportIndustry{err: errors.New("upstream down")})

	body := renderedBody(t, svc, repo, []string{string(domain.SectionIndustryMix), string(domain.SectionPortfolioOverview)})
	if strings.Contains(body, "行业分布") {
		t.Fatalf("expected no industry section after a failed classification:\n%s", body)
	}
	// The rest of the report still renders.
	if !strings.Contains(body, "110022") {
		t.Fatalf("holdings section should still be there:\n%s", body)
	}
}

// A template written before the mix existed has no Industry reader wired at all
// in some deployments; the report must still render.
func TestReportRendersWithoutAnIndustryReader(t *testing.T) {
	svc, repo, _ := reportWithIndustry(t, nil)

	body := renderedBody(t, svc, repo, []string{string(domain.SectionIndustryMix), string(domain.SectionPortfolioOverview)})
	if !strings.Contains(body, "110022") {
		t.Fatalf("report should still render:\n%s", body)
	}
}

// The holdings table showed amount, weight and price — nothing about whether a
// position is up or down, though the numbers were already in the book.
func TestReportHoldingsCarryTheRecordedCost(t *testing.T) {
	svc, repo, _ := reportWithIndustry(t, nil)
	ctx := context.Background()
	pid, err := repo.Create(ctx, testUserID, domain.Portfolio{
		Name: "主组合", Holdings: []domain.Holding{
			{Code: "110022", Amount: 12000, CostAmount: 10000, HoldingGain: 2000},
			// No cost recorded: the row has to read as unknown, not as free.
			{Code: "159915", Amount: 8000},
		},
	})
	if err != nil {
		t.Fatalf("create portfolio: %v", err)
	}
	tid, err := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "月报", OutputFormat: domain.ReportFormatMarkdown,
		Sections: []string{string(domain.SectionPortfolioOverview)}, PortfolioIDs: []string{pid},
	})
	if err != nil {
		t.Fatalf("create template: %v", err)
	}
	runID, err := svc.Render(ctx, testUserID, tid, "manual")
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	run, _ := svc.GetRun(ctx, testUserID, runID)
	body, err := os.ReadFile(run.FilePath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	text := string(body)
	if !strings.Contains(text, "持有收益") || !strings.Contains(text, "10000.00") {
		t.Fatalf("the recorded cost did not reach the report:\n%s", text)
	}
	if !strings.Contains(text, "—") {
		t.Fatalf("the uncosted holding should read as unknown:\n%s", text)
	}
}

// One banked figure for the whole book cannot answer "which holding made the
// money", and the per-code walk that produced the total was already in hand.
func TestReportLedgerBreaksDownByCode(t *testing.T) {
	repo := newFakeReportRepo()
	pRepo := newFakePortfolioRepo()
	ctx := context.Background()
	pid, err := pRepo.Create(ctx, testUserID, domain.Portfolio{
		Name: "主组合", Holdings: []domain.Holding{{Code: "110022", Amount: 6000}},
	})
	if err != nil {
		t.Fatalf("create portfolio: %v", err)
	}
	at := time.Unix(1700000000, 0).UTC()
	svc := NewReportService(ReportServiceArgs{
		Reports:    repo,
		Portfolios: pRepo,
		LatestRun:  fakeLatestRun{ok: false},
		Perf:       fakePerfReader{},
		Alerts:     fakeAlertEventReader{},
		Trades: fakeReportTrades{trades: []domain.Trade{
			{ID: "t1", PortfolioID: pid, Code: "110022", Name: "易方达消费", Side: domain.TradeSideBuy, TradeDate: "2025-01-01", Amount: 12000, Shares: shares(6000), CreatedAt: at},
			{ID: "t2", PortfolioID: pid, Code: "110022", Side: domain.TradeSideSell, TradeDate: "2026-01-01", Amount: 9500, Shares: shares(3000), CreatedAt: at.Add(time.Second)},
			// Sold with no share count: unknown, and the row has to say so.
			{ID: "t3", PortfolioID: pid, Code: "005827", Side: domain.TradeSideBuy, TradeDate: "2025-02-01", Amount: 8000, CreatedAt: at.Add(2 * time.Second)},
			{ID: "t4", PortfolioID: pid, Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-02-01", Amount: 3000, CreatedAt: at.Add(3 * time.Second)},
		}},
		Renderers:  []reportgen.Renderer{reportgen.NewMarkdownRenderer()},
		ReportsDir: t.TempDir(),
	})
	tid, err := svc.CreateTemplate(ctx, testUserID, domain.ReportTemplate{
		Name: "月报", OutputFormat: domain.ReportFormatMarkdown,
		Sections: []string{string(domain.SectionPerformance)}, PortfolioIDs: []string{pid},
	})
	if err != nil {
		t.Fatalf("create template: %v", err)
	}
	runID, err := svc.Render(ctx, testUserID, tid, "manual")
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	run, _ := svc.GetRun(ctx, testUserID, runID)
	body, err := os.ReadFile(run.FilePath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	text := string(body)
	if !strings.Contains(text, "已实现盈亏按标的") || !strings.Contains(text, "易方达消费") {
		t.Fatalf("per-code table missing:\n%s", text)
	}
	// The unamortizable code carries its reason instead of a 0.
	if !strings.Contains(text, "005827") || !strings.Contains(text, "无法摊销成本") {
		t.Fatalf("the unamortizable code has no explanation:\n%s", text)
	}
}

type fakeReportChanges struct {
	view   PositionChangesView
	err    error
	called int
	gotRng string
}

func (f *fakeReportChanges) Changes(_ context.Context, _, _, rng string) (PositionChangesView, error) {
	f.called++
	f.gotRng = rng
	return f.view, f.err
}

func reportWithChanges(t *testing.T, changes ReportChangeReader) (*ReportService, PortfolioRepo) {
	t.Helper()
	svc := NewReportService(ReportServiceArgs{
		Reports:    newFakeReportRepo(),
		Portfolios: newFakePortfolioRepo(),
		LatestRun:  fakeLatestRun{ok: false},
		Perf:       fakePerfReader{},
		Alerts:     fakeAlertEventReader{},
		Changes:    changes,
		Renderers:  []reportgen.Renderer{reportgen.NewMarkdownRenderer()},
		ReportsDir: t.TempDir(),
	})
	return svc, nil
}

// A monthly report that cannot say what changed during the month is a snapshot.
func TestReportRendersThePositionChangesWhenAsked(t *testing.T) {
	changes := &fakeReportChanges{view: PositionChangesView{
		PositionChanges: domain.PositionChanges{
			FromDate: "2026-07-01", ToDate: "2026-08-01", Unchanged: 3,
			Changes: []domain.PositionChange{
				{Code: "110022", Kind: domain.PositionAdded, AfterAmount: 5000, Attributed: true},
			},
		},
	}}
	svc, _ := reportWithChanges(t, changes)
	repo := newFakePortfolioRepo()
	svc.portfolios = repo

	body := renderedBody(t, svc, repo, []string{string(domain.SectionPositionChanges)})
	if !strings.Contains(body, "持仓变动") || !strings.Contains(body, "110022") {
		t.Fatalf("changes section missing:\n%s", body)
	}
	// A report covers a period; the whole history is a different question.
	if changes.gotRng != "30d" {
		t.Fatalf("window = %q, want 30d", changes.gotRng)
	}
}

// A snapshot read plus a diff is cheap next to a classification, but it is still
// work nobody asked for.
func TestReportSkipsTheChangesWhenTheSectionIsNotPicked(t *testing.T) {
	changes := &fakeReportChanges{}
	svc, _ := reportWithChanges(t, changes)
	repo := newFakePortfolioRepo()
	svc.portfolios = repo

	renderedBody(t, svc, repo, []string{string(domain.SectionPortfolioOverview)})
	if changes.called != 0 {
		t.Fatalf("called %d times for a template that did not ask", changes.called)
	}
}

func TestReportStillRendersWhenTheChangesLookupFails(t *testing.T) {
	svc, _ := reportWithChanges(t, &fakeReportChanges{err: errors.New("db down")})
	repo := newFakePortfolioRepo()
	svc.portfolios = repo

	body := renderedBody(t, svc, repo, []string{string(domain.SectionPositionChanges), string(domain.SectionPortfolioOverview)})
	if !strings.Contains(body, "110022") {
		t.Fatalf("the rest of the report should still render:\n%s", body)
	}
	if strings.Contains(body, "持仓变动") {
		t.Fatalf("a failed lookup must not render an empty section:\n%s", body)
	}
}
