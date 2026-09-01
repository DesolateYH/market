package application

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/reportgen"
)

var ErrReportNotFound = errors.New("报表不存在或已被删除")

type ReportRepo interface {
	CreateTemplate(ctx context.Context, userID string, t domain.ReportTemplate) (string, error)
	GetTemplate(ctx context.Context, userID, id string) (domain.ReportTemplate, error)
	ListTemplates(ctx context.Context, userID string) ([]domain.ReportTemplate, error)
	UpdateTemplate(ctx context.Context, userID string, t domain.ReportTemplate) error
	DeleteTemplate(ctx context.Context, userID, id string) error
	DeleteRun(ctx context.Context, userID, id string) error
	CreateRun(ctx context.Context, templateID, triggeredBy string) (string, error)
	CompleteRun(ctx context.Context, id, filePath string, format domain.ReportFormat) error
	FailRun(ctx context.Context, id, message string) error
	NoteRunProblem(ctx context.Context, id, message string) error
	GetRun(ctx context.Context, userID, id string) (domain.ReportRun, error)
	ListRunsByTemplate(ctx context.Context, userID, templateID string, limit int) ([]domain.ReportRun, error)
	ListRecentRuns(ctx context.Context, userID string, limit int) ([]domain.ReportRun, error)
}

// LatestRunReader returns a portfolio's latest completed analysis (for ai_summary).
type LatestRunReader interface {
	GetLatestCompleted(ctx context.Context, userID, portfolioID string) (domain.AnalysisRun, bool, error)
}

// PerformanceReader computes a portfolio's performance series.
type PerformanceReader interface {
	Series(ctx context.Context, userID, portfolioID, rng, benchmarkCode string) (Performance, error)
}

// ReportTradeReader lists one portfolio's ledger (repository.TradeRepository).
// Optional: a report template written before the ledger existed still renders.
type ReportTradeReader interface {
	ListByPortfolio(ctx context.Context, userID, portfolioID string) ([]domain.Trade, error)
}

// ReportIndustryReader classifies where a book's money sits by industry
// (application.IndustryMixService). Optional: it reaches a live upstream once per
// distinct code, so a deployment without it — or a template that did not pick the
// section — pays nothing.
type ReportIndustryReader interface {
	IndustryMix(ctx context.Context, userID, portfolioID string) (domain.IndustryMix, error)
}

// ReportChangeReader works out what moved in a book over a window
// (application.PositionChangeService). Optional.
type ReportChangeReader interface {
	Changes(ctx context.Context, userID, portfolioID, rng string) (PositionChangesView, error)
}

// AlertEventReader lists recent alert events.
type AlertEventReader interface {
	ListEventsByPortfolio(ctx context.Context, userID, portfolioID string, limit int) ([]domain.AlertEvent, error)
}

// ReportMailer emails a rendered report file (optional; may be nil).
type ReportMailer interface {
	Send(ctx context.Context, recipients []string, subject, body, attachmentPath string) error
}

type ReportServiceArgs struct {
	Reports    ReportRepo
	Portfolios PortfolioRepo
	LatestRun  LatestRunReader
	Perf       PerformanceReader
	Alerts     AlertEventReader
	Trades     ReportTradeReader    // optional
	Industry   ReportIndustryReader // optional
	Changes    ReportChangeReader   // optional
	Renderers  []reportgen.Renderer
	ReportsDir string
	Mailer     ReportMailer // optional
}

type ReportService struct {
	reports    ReportRepo
	portfolios PortfolioRepo
	latestRun  LatestRunReader
	perf       PerformanceReader
	alerts     AlertEventReader
	trades     ReportTradeReader
	industry   ReportIndustryReader
	changes    ReportChangeReader
	renderers  map[string]reportgen.Renderer
	reportsDir string
	mailer     ReportMailer
}

func NewReportService(args ReportServiceArgs) *ReportService {
	renderers := make(map[string]reportgen.Renderer, len(args.Renderers))
	for _, r := range args.Renderers {
		renderers[r.Format()] = r
	}
	dir := args.ReportsDir
	if dir == "" {
		dir = "./data/reports"
	}
	return &ReportService{
		reports: args.Reports, portfolios: args.Portfolios, latestRun: args.LatestRun,
		perf: args.Perf, alerts: args.Alerts, trades: args.Trades, industry: args.Industry, changes: args.Changes,
		renderers: renderers, reportsDir: dir, mailer: args.Mailer,
	}
}

func (s *ReportService) CreateTemplate(ctx context.Context, userID string, t domain.ReportTemplate) (string, error) {
	if err := domain.ValidateReportTemplate(t); err != nil {
		return "", err
	}
	return s.reports.CreateTemplate(ctx, userID, t)
}

func (s *ReportService) GetTemplate(ctx context.Context, userID, id string) (domain.ReportTemplate, error) {
	return s.reports.GetTemplate(ctx, userID, id)
}
func (s *ReportService) ListTemplates(ctx context.Context, userID string) ([]domain.ReportTemplate, error) {
	return s.reports.ListTemplates(ctx, userID)
}
func (s *ReportService) UpdateTemplate(ctx context.Context, userID, id string, t domain.ReportTemplate) error {
	t.ID = id
	if err := domain.ValidateReportTemplate(t); err != nil {
		return err
	}
	return s.reports.UpdateTemplate(ctx, userID, t)
}
func (s *ReportService) DeleteTemplate(ctx context.Context, userID, id string) error {
	return s.reports.DeleteTemplate(ctx, userID, id)
}

// ListRuns lists this user's report runs, optionally filtered to one template.
// No filter means every run — sending an empty templateID to the by-template
// query matches nothing, which is how the 报表运行 page came up empty.
func (s *ReportService) ListRuns(ctx context.Context, userID, templateID string, limit int) ([]domain.ReportRun, error) {
	if strings.TrimSpace(templateID) == "" {
		return s.reports.ListRecentRuns(ctx, userID, limit)
	}
	return s.reports.ListRunsByTemplate(ctx, userID, templateID, limit)
}
func (s *ReportService) GetRun(ctx context.Context, userID, id string) (domain.ReportRun, error) {
	return s.reports.GetRun(ctx, userID, id)
}

// Render builds the report data, renders the file, records the run, and (if the
// template has recipients and a mailer is configured) emails the file. Returns runID.
func (s *ReportService) Render(ctx context.Context, userID, templateID, triggeredBy string) (string, error) {
	tpl, err := s.reports.GetTemplate(ctx, userID, templateID)
	if err != nil {
		return "", err
	}
	renderer, ok := s.renderers[string(tpl.OutputFormat)]
	if !ok {
		return "", fmt.Errorf("%w：不支持的输出格式 %q", domain.ErrInvalidReport, tpl.OutputFormat)
	}

	// Ownership already verified via GetTemplate; report_run has no user_id of its own.
	runID, err := s.reports.CreateRun(ctx, templateID, triggeredBy)
	if err != nil {
		return "", fmt.Errorf("report render: create run: %w", err)
	}

	data, missing := s.buildData(ctx, userID, tpl)
	if len(tpl.PortfolioIDs) > 0 && len(data.Portfolios) == 0 {
		// Every portfolio the template names has been deleted: there is nothing
		// to render, and a schedule pointing at this template should retire
		// itself rather than produce an empty file every week.
		msg := fmt.Sprintf("模板引用的 %d 个组合都已不存在", missing)
		_ = s.reports.FailRun(ctx, runID, msg)
		return runID, fmt.Errorf("%w：%s", ErrJobTargetGone, msg)
	}

	dir := filepath.Join(s.reportsDir, templateID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		_ = s.reports.FailRun(ctx, runID, err.Error())
		return runID, fmt.Errorf("report render: mkdir: %w", err)
	}
	outPath := filepath.Join(dir, runID+"."+tpl.OutputFormat.Ext())
	if err := renderer.Render(data, tpl.Sections, outPath); err != nil {
		_ = s.reports.FailRun(ctx, runID, err.Error())
		return runID, fmt.Errorf("report render: %w", err)
	}
	if err := s.reports.CompleteRun(ctx, runID, outPath, tpl.OutputFormat); err != nil {
		_ = s.reports.FailRun(ctx, runID, err.Error())
		return runID, fmt.Errorf("report render: complete run: %w", err)
	}

	// The file is rendered, so the run stays completed and downloadable even if
	// the mail fails. But a template with recipients is asking for the report to
	// arrive: a run that reads "completed" and nothing else, when nothing was
	// delivered, says the opposite of what happened. Record the problem against
	// the run and log the upstream detail — which is a server fact, not something
	// to hand a user.
	if s.mailer != nil && len(tpl.EmailRecipients) > 0 {
		subject := fmt.Sprintf("报表: %s", tpl.Name)
		body := fmt.Sprintf("附件为报表「%s」，生成于 %s。\n\n%s",
			tpl.Name, data.GeneratedAt.Format("2006-01-02 15:04"), reportgen.Disclaimer)
		if err := s.mailer.Send(ctx, tpl.EmailRecipients, subject, body, outPath); err != nil {
			log.Printf("report render %s: mail to %d recipient(s): %v", runID, len(tpl.EmailRecipients), err)
			_ = s.reports.NoteRunProblem(ctx, runID, "报表已生成，但邮件发送失败，请检查邮件（SMTP）设置")
		}
	}
	return runID, nil
}

// buildData assembles the renderer input and reports how many of the
// template's portfolios could not be loaded (deleted, or no longer owned).
func (s *ReportService) buildData(ctx context.Context, userID string, tpl domain.ReportTemplate) (reportgen.ReportData, int) {
	missing := 0
	data := reportgen.ReportData{
		GeneratedAt: time.Now().UTC(),
		Title:       tpl.Name,
		Portfolios:  make([]reportgen.PortfolioSection, 0, len(tpl.PortfolioIDs)),
	}
	for _, pid := range tpl.PortfolioIDs {
		portfolio, err := s.portfolios.Get(ctx, userID, pid)
		if err != nil {
			missing++
			continue // skip portfolios that no longer exist or aren't owned by this user
		}
		sec := reportgen.PortfolioSection{Name: portfolio.Name}
		// Only the positions that recorded a cost. The holdings the report renders
		// may come from an analysis run, which never carried one — a missing entry
		// renders as unknown, and an empty map drops the columns entirely.
		for _, holding := range portfolio.Holdings {
			if holding.CostAmount <= 0 {
				continue
			}
			if sec.Costs == nil {
				sec.Costs = map[string]reportgen.HoldingCost{}
			}
			sec.Costs[holding.Code] = reportgen.HoldingCost{
				CostAmount: holding.CostAmount, HoldingGain: holding.HoldingGain,
			}
		}

		// holdings: prefer the latest completed run's analyzed holdings (have quotes);
		// fall back to the portfolio's plain holdings.
		latest, ok, _ := s.latestRun.GetLatestCompleted(ctx, userID, pid)
		if ok {
			sec.Holdings = latest.Holdings
			sec.AISummaryMD = latest.Report
		}
		if len(sec.Holdings) == 0 {
			// An analysis run carries the weights it computed; without one they
			// have to be worked out here, or every 占比 in the report reads 0.0%.
			var total float64
			for _, h := range portfolio.Holdings {
				total += h.Amount
			}
			for _, h := range portfolio.Holdings {
				allocation := 0.0
				if total > 0 {
					allocation = h.Amount / total
				}
				sec.Holdings = append(sec.Holdings, domain.AnalyzedHolding{
					Code:       h.Code,
					Amount:     h.Amount,
					Allocation: allocation,
				})
			}
		}

		// A mailed report is read away from the app, so it carries the index
		// comparison too. The benchmark is not configurable per template: the
		// broad-market default is what a report reader wants, and the performance
		// page is where a different index gets picked.
		if perf, err := s.perf.Series(ctx, userID, pid, "all", domain.DefaultBenchmarkCode); err == nil {
			sec.CumulativeReturnPct = perf.CumulativeReturnPct
			sec.MaxDrawdownPct = perf.MaxDrawdownPct
			for _, suspect := range perf.SuspectSplits {
				sec.SuspectSplitNotes = append(sec.SuspectSplitNotes, suspect.Note)
			}
			for _, p := range perf.Points {
				sec.ValuePoints = append(sec.ValuePoints, reportgen.ValuePoint{T: p.T, Value: p.Value})
			}
			if perf.Benchmark != nil {
				sec.BenchmarkName = perf.Benchmark.Name
				sec.BenchmarkReturnPct = perf.Benchmark.CumulativeReturnPct
				sec.ExcessReturnPct = perf.Benchmark.ExcessReturnPct
			}
			for _, m := range perf.MonthlyReturns {
				sec.MonthlyReturns = append(sec.MonthlyReturns, reportgen.MonthlyReturn{Month: m.Month, ReturnPct: m.ReturnPct})
			}
			// Carried through as pointers: the service withholds either figure when
			// the window cannot support it, and an archived 0.00% is a claim nobody
			// can go back and check. The two notes are joined because the report has
			// one line for the pair.
			sec.AnnualizedReturnPct = perf.AnnualizedReturnPct
			sec.AnnualizedVolatilityPct = perf.AnnualizedVolatilityPct
			sec.AnnualizedNote = joinNotes(perf.AnnualizedReturnNote, perf.VolatilityNote)
		}
		if events, err := s.alerts.ListEventsByPortfolio(ctx, userID, pid, 10); err == nil {
			sec.RecentEvents = events
		}
		// Left nil when there are no trades: the renderers read nil as "no ledger"
		// and omit the lines entirely, rather than printing a realized P&L of 0.
		//
		// A read that failed leaves it nil too, but says so: omitting the lines
		// silently makes a database blip look like a book that never sold
		// anything, and the report is mailed and archived with nothing beside it
		// to correct that. The upstream detail is a server fact and only logged.
		if s.trades != nil {
			trades, err := s.trades.ListByPortfolio(ctx, userID, pid)
			if err != nil {
				log.Printf("report: ledger for %s: %v", pid, err)
				sec.LedgerError = "交易流水这次没读出来，已实现盈亏、净投入与累计费用暂不显示（不代表这本账没有流水）"
			}
			if err == nil && len(trades) > 0 {
				basis := domain.BuildLedgerBasis(chronological(trades))
				sec.Ledger = &reportgen.LedgerSummary{
					RealizedPnL:  basis.RealizedPnL,
					NetInvested:  basis.NetInvested,
					FeeTotal:     basis.FeeTotal,
					TradeCount:   len(trades),
					SkippedCodes: basis.SkippedCodes,
				}
				for _, year := range basis.ByYear {
					sec.Ledger.ByYear = append(sec.Ledger.ByYear, reportgen.YearlyLine{
						Year:           year.Year,
						RealizedPnL:    year.RealizedPnL,
						RealizingCount: year.RealizingCount,
						SkippedCodes:   year.SkippedCodes,
					})
				}
				// Which holding made the money — the question the single total
				// cannot answer, off the same walk that produced it. Biggest banked
				// first; the pointers stay pointers, because a code whose cost could
				// not be amortized is unknown rather than break-even.
				byCode := append([]domain.CodeBasis{}, basis.ByCode...)
				sort.SliceStable(byCode, func(i, j int) bool {
					return realizedOrZero(byCode[i]) > realizedOrZero(byCode[j])
				})
				for _, code := range byCode {
					sec.Ledger.ByCode = append(sec.Ledger.ByCode, reportgen.CodeLine{
						Code:          code.Code,
						Name:          code.Name,
						BuyAmount:     code.BuyAmount,
						SellAmount:    code.SellAmount,
						RealizedPnL:   code.RealizedPnL,
						RemainingCost: code.RemainingCost,
						Unknown:       code.Unknown,
						TradeCount:    code.TradeCount,
					})
				}
			}
		}
		// Only when the template asked for it: classifying a book is a look-through
		// plus one upstream call per distinct code, which is the most expensive
		// thing a report can do. A failure leaves the section out — a table of
		// zeroes would say the book holds nothing in any industry.
		if s.industry != nil && hasReportSection(tpl.Sections, domain.SectionIndustryMix) {
			if mix, err := s.industry.IndustryMix(ctx, userID, pid); err == nil {
				sec.IndustryMix = &mix
			} else {
				log.Printf("report: industry mix for %s: %v", pid, err)
			}
		}
		// Only when asked for, like the industry mix: it is a snapshot read plus a
		// diff, cheap next to a classification but still work nobody requested.
		// A window of 30 days rather than the whole history — a report covers a
		// period, and "what changed since you opened the account" is a different
		// question with a different answer every month.
		if s.changes != nil && hasReportSection(tpl.Sections, domain.SectionPositionChanges) {
			if view, err := s.changes.Changes(ctx, userID, pid, "30d"); err == nil {
				changes := view.PositionChanges
				sec.PositionChanges = &changes
			} else {
				log.Printf("report: position changes for %s: %v", pid, err)
			}
		}
		data.Portfolios = append(data.Portfolios, sec)
	}
	if missing > 0 {
		data.Notice = fmt.Sprintf("%d 个组合已不存在，未包含在本报表中。", missing)
	}
	return data, missing
}

// DeleteRun removes a run and the file it generated. Reports accumulate on disk
// forever otherwise, and only the person looking at the list knows which ones
// are still worth keeping.
//
// The file is only unlinked when it sits under the reports directory: the path
// comes from a database column, and this is the one place that turns a stored
// string into an rm.
func (s *ReportService) DeleteRun(ctx context.Context, userID, id string) error {
	run, err := s.reports.GetRun(ctx, userID, id)
	if err != nil {
		return err
	}
	if err := s.reports.DeleteRun(ctx, userID, id); err != nil {
		return err
	}
	if run.FilePath == "" {
		return nil
	}
	if !withinDir(s.reportsDir, run.FilePath) {
		log.Printf("report run %s: refusing to delete %q outside the reports dir", id, run.FilePath)
		return nil
	}
	if err := os.Remove(run.FilePath); err != nil && !os.IsNotExist(err) {
		// The row is already gone; a leftover file is not worth failing on.
		log.Printf("report run %s: file not removed: %v", id, err)
	}
	return nil
}

// withinDir reports whether path resolves to somewhere under root.
func withinDir(root, path string) bool {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(path) == "" {
		return false
	}
	resolve := func(p string) string {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return real
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return ""
		}
		return abs
	}
	absRoot, absPath := resolve(root), resolve(path)
	if absRoot == "" || absPath == "" {
		return false
	}
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// hasReportSection answers whether a template selected a section. The renderers
// ask the same question of their own copy of the list; this one gates the work
// that has to happen before rendering starts.
func hasReportSection(sections []string, name domain.ReportSection) bool {
	for _, s := range sections {
		if s == string(name) {
			return true
		}
	}
	return false
}

// joinNotes puts the withheld-figure explanations on one line, dropping the
// empty ones. Two separate bullets for "no yearly rate" and "no volatility" read
// as two problems when they are usually the same short window.
func joinNotes(notes ...string) string {
	kept := make([]string, 0, len(notes))
	for _, note := range notes {
		if strings.TrimSpace(note) != "" {
			kept = append(kept, note)
		}
	}
	return strings.Join(kept, "；")
}

// realizedOrZero orders the per-code table. A code with no figure sorts as 0
// rather than to one end: it is neither the best nor the worst contributor, and
// its own row says the number is unknown.
func realizedOrZero(code domain.CodeBasis) float64 {
	if code.RealizedPnL == nil {
		return 0
	}
	return *code.RealizedPnL
}
