package application

import (
	"context"
	"log"
	"math"
	"sort"
	"time"

	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type DashPortfolioReader interface {
	List(ctx context.Context, userID string) ([]domain.Portfolio, error)
}
type DashRunReader interface {
	CountSince(ctx context.Context, userID string, sinceUnix int64) (int, error)
}
type DashNotificationReader interface {
	UnreadCount(ctx context.Context, userID string) (int, error)
	List(ctx context.Context, userID string, unreadOnly bool, limit int) ([]domain.Notification, error)
}
type DashAlertReader interface {
	ListRules(ctx context.Context, userID string) ([]domain.AlertRule, error)
	ListEvents(ctx context.Context, userID, severity string, limit int) ([]domain.AlertEvent, error)
}
type DashScheduleReader interface {
	ListEnabledByUser(ctx context.Context, userID string) ([]domain.ScheduledJob, error)
}

type DashReportReader interface {
	ListRecentRuns(ctx context.Context, userID string, limit int) ([]domain.ReportRun, error)
}

// DashDailyTotalsReader sums the account's portfolio values per trading day
// (repository.PortfolioSnapshotRepository).
type DashDailyTotalsReader interface {
	DailyTotals(ctx context.Context, userID string, sinceUnix int64) ([]repository.DailyTotal, error)
}

// DashTradeReader reads the account's whole ledger in one go
// (repository.TradeRepository). Oldest-first, which is the order the basis
// derivation needs.
type DashTradeReader interface {
	ListByUser(ctx context.Context, userID string) ([]domain.Trade, error)
}

type DashboardServiceArgs struct {
	Portfolios    DashPortfolioReader
	Runs          DashRunReader
	Notifications DashNotificationReader
	Alerts        DashAlertReader
	Schedules     DashScheduleReader
	Reports       DashReportReader
	DailyTotals   DashDailyTotalsReader
	Trades        DashTradeReader
}

type DashboardService struct {
	// now is injectable so the staleness figure is testable without sleeping.
	now           func() time.Time
	portfolios    DashPortfolioReader
	runs          DashRunReader
	notifications DashNotificationReader
	alerts        DashAlertReader
	schedules     DashScheduleReader
	reports       DashReportReader
	dailyTotals   DashDailyTotalsReader
	trades        DashTradeReader
}

func NewDashboardService(args DashboardServiceArgs) *DashboardService {
	return &DashboardService{
		now:        time.Now,
		portfolios: args.Portfolios, runs: args.Runs, notifications: args.Notifications,
		alerts: args.Alerts, schedules: args.Schedules, reports: args.Reports,
		dailyTotals: args.DailyTotals, trades: args.Trades,
	}
}

// WithClock replaces the clock the staleness figure is measured against.
func (s *DashboardService) WithClock(now func() time.Time) *DashboardService {
	if now != nil {
		s.now = now
	}
	return s
}

// assetTrendDays is how far back the dashboard trend reaches. Long enough to
// read as a trend, short enough that the overview payload stays small.
const assetTrendDays = 90

type Overview struct {
	// PortfolioCount is the live books only, so it matches the list the user sees
	// — the portfolios page hides archived books behind a toggle.
	PortfolioCount int `json:"portfolio_count"`
	// ArchivedCount is how many books were left out of every holdings figure
	// below. A total that quietly shrinks when someone tidies up is worse than
	// one that is too big: this is what lets the page say so.
	ArchivedCount int     `json:"archived_count,omitempty"`
	TotalInvested float64 `json:"total_invested"`
	TotalCash     float64 `json:"total_cash"`
	// HoldingsAgeDays is how long ago the stalest live book with positions in it was
	// last edited.
	//
	// It exists because a holding's 金额 is a market value the user typed in and
	// nothing ever rewrites it from a quote: 总资产 is exactly as fresh as the last
	// edit, and was presented as if it were today's number. Measured against the
	// oldest book rather than the newest — a total is only as fresh as its stalest
	// input, and reporting the freshest would be flattering and wrong.
	//
	// nil when nothing is held, because there is then no total whose freshness could
	// matter and a 0 would read as "updated today". 0 itself is a real answer.
	HoldingsAgeDays *int `json:"holdings_age_days,omitempty"`
	// StalestBookID and StalestBookName are the book HoldingsAgeDays was measured
	// from, so the warning can lead to the one page that fixes it instead of to a
	// list the reader then has to search. Empty when there is no age to report.
	StalestBookID   string `json:"stalest_book_id,omitempty"`
	StalestBookName string `json:"stalest_book_name,omitempty"`
	// TotalCost and TotalGain cover only the holdings that carry a cost basis
	// — cost is optional, so a book can be partly costed. Pairing every gain
	// with its own cost keeps TotalGain/TotalCost an honest return; zero cost
	// means "nothing to compute a return from", not "0%".
	TotalCost           float64               `json:"total_cost"`
	TotalGain           float64               `json:"total_gain"`
	RecentAnalysisCount int                   `json:"recent_analysis_count"`
	UnreadNotifications int                   `json:"unread_notifications"`
	LatestNotifications []domain.Notification `json:"latest_notifications"`
	ActiveAlertCount    int                   `json:"active_alert_count"`
	// DeadAlertCount is enabled rules whose book has been archived, so they cannot
	// fire. Counted separately from ActiveAlertCount, which keeps meaning "rules
	// the user has switched on" — the two are not meant to reconcile against each
	// other, and a stop-loss that quietly stopped watching is the thing worth
	// surfacing without making anyone open the alerts page to find it.
	DeadAlertCount    int                   `json:"dead_alert_count,omitempty"`
	RecentAlertEvents []domain.AlertEvent   `json:"recent_alert_events"`
	UpcomingJobs      []domain.ScheduledJob `json:"upcoming_jobs"`
	RecentReports     []domain.ReportRun    `json:"recent_reports"`
	// AssetTrend is total value per trading day across all the account's
	// portfolios, from the daily snapshots.
	//
	// Archived books are not filtered out of the history: those snapshots were
	// true on the day they were taken, and removing them would redraw the past to
	// match today's bookkeeping. An archived book simply stops producing new
	// points, so the line flattens forward rather than being rewritten backwards.
	AssetTrend []repository.DailyTotal `json:"asset_trend"`
	// RealizedPnL is money actually banked — sales and dividends, net of the cost
	// they carried away. It is derived from the ledger and so is entirely separate
	// from TotalGain, which is the paper gain on what is still held.
	RealizedPnL float64 `json:"realized_pnl"`
	// RealizedSkippedCodes names the codes left out of that total because their
	// cost could not be amortized. A total that silently drops them reads as
	// complete, and it is the one number on this page a user cannot re-derive.
	RealizedSkippedCodes []string `json:"realized_skipped_codes,omitempty"`
	// UnlistedPositions is how many open ledger positions no book actually lists.
	//
	// Recording a trade does not touch the holdings, so a buy logged and never added
	// is a real position counting towards nothing: not the account total, not the
	// industry mix, not a single alert. It needs no prices to detect — only the
	// ledger and the holdings, both of which this overview already has in hand.
	UnlistedPositions int    `json:"unlisted_positions,omitempty"`
	UnlistedBookID    string `json:"unlisted_book_id,omitempty"`
	UnlistedBookName  string `json:"unlisted_book_name,omitempty"`
	// LedgerPortfolios is how many portfolios have any trades at all. Zero means
	// "no ledger yet", which the card shows instead of asserting a confident 0.
	LedgerPortfolios int `json:"ledger_portfolios"`
	// FeeTotal is every fee the account's ledger records, and TradeCount is how
	// many rows paid them.
	//
	// Fees are real money that only ever appeared one row at a time; the total is
	// the answer to "am I trading too much", and it existed only inside reports and
	// the assistant. It is already inside RealizedPnL — a buy's fee raises the cost
	// and a sale's lowers the proceeds — so it is a disclosure, not a further
	// deduction, and the card has to say so or a reader will subtract it twice.
	//
	// Codes whose cost could not be amortized still paid theirs, so they count:
	// dropping them would understate the figure for exactly the book most worth
	// looking at. Both stay at zero when LedgerError is set, which is the same
	// signal every other ledger-derived figure here is guarded by.
	FeeTotal   float64 `json:"fee_total"`
	TradeCount int     `json:"trade_count"`
	// LedgerError is set when the ledger could not be read. Without it a failed
	// read is indistinguishable from having no trades: LedgerPortfolios stays 0,
	// every ledger-derived card hides itself, and someone whose books are full of
	// trades watches their banked P&L vanish with nothing saying why.
	LedgerError string `json:"ledger_error,omitempty"`
	// TotalPnL is RealizedPnL + TotalGain: what the account has made, banked and
	// on paper together. Both halves were already on this page and never added.
	//
	// It is nil rather than 0 whenever either half is unknown — a ledger read that
	// failed (RealizedPnL would be a 0 nobody produced), an account holding
	// positions none of which has a cost recorded, or an account with nothing in
	// it at all. Zero would read as "you are exactly break-even".
	TotalPnL *float64 `json:"total_pnl,omitempty"`
	// UncostedCodes and UncostedAmount are the held positions TotalGain — and so
	// TotalPnL — could not cover, and how much money that is. A caveat without
	// its size cannot be judged.
	UncostedCodes  []string `json:"uncosted_codes,omitempty"`
	UncostedAmount float64  `json:"uncosted_amount,omitempty"`
}

// fillRealized derives the account-wide realized P&L one portfolio at a time.
//
// Pooling every trade by code instead would net a buy in one portfolio against a
// sale in another, and the dashboard total would then disagree with the sum of
// the ledger tabs that feed it — which is the only way a user can check it.
func (s *DashboardService) fillRealized(ov *Overview, trades []domain.Trade) {
	byPortfolio := map[string][]domain.Trade{}
	order := []string{}
	for _, trade := range trades {
		if _, seen := byPortfolio[trade.PortfolioID]; !seen {
			order = append(order, trade.PortfolioID)
		}
		byPortfolio[trade.PortfolioID] = append(byPortfolio[trade.PortfolioID], trade)
	}
	skipped := map[string]bool{}
	fees := 0.0
	for _, portfolioID := range order {
		basis := domain.BuildLedgerBasis(byPortfolio[portfolioID])
		ov.RealizedPnL += basis.RealizedPnL
		fees += basis.FeeTotal
		for _, code := range basis.SkippedCodes {
			skipped[code] = true
		}
	}
	ov.LedgerPortfolios = len(order)
	ov.RealizedPnL = math.Round(ov.RealizedPnL*100) / 100
	ov.FeeTotal = math.Round(fees*100) / 100
	ov.TradeCount = len(trades)
	for code := range skipped {
		ov.RealizedSkippedCodes = append(ov.RealizedSkippedCodes, code)
	}
	sort.Strings(ov.RealizedSkippedCodes)
}

func (s *DashboardService) GetOverview(ctx context.Context, userID string) (Overview, error) {
	var ov Overview

	portfolios, err := s.portfolios.List(ctx, userID)
	if err != nil {
		return ov, err
	}
	// Gathered so the account-wide P&L can be built from the same rules one book
	// uses (domain.BuildBookPnL), rather than a second copy of them here.
	var allHoldings []domain.Holding
	var oldestEdit time.Time
	var oldestBook domain.Portfolio
	for _, p := range portfolios {
		// An archived book is retired, and what it used to hold is not what the
		// account holds now. Counting it here made 总资产 disagree with the 全部持仓
		// card on the same page, which excludes archived books by construction.
		if p.Archived() {
			ov.ArchivedCount++
			continue
		}
		ov.PortfolioCount++
		ov.TotalCash += p.CashAmount
		// A book with no positions has no amounts that could go stale, so an empty
		// scratch book from March is not evidence about the account being maintained.
		if len(p.Holdings) > 0 && (oldestEdit.IsZero() || p.UpdatedAt.Before(oldestEdit)) {
			oldestEdit, oldestBook = p.UpdatedAt, p
		}
		allHoldings = append(allHoldings, p.Holdings...)
		for _, h := range p.Holdings {
			ov.TotalInvested += h.Amount
			if h.CostAmount > 0 {
				ov.TotalCost += h.CostAmount
				ov.TotalGain += h.HoldingGain
			}
		}
	}

	if !oldestEdit.IsZero() {
		days := int(s.now().Sub(oldestEdit).Hours() / 24)
		if days < 0 {
			// A clock skew between writer and reader is not evidence of freshness in
			// the future; clamp rather than report a negative age.
			days = 0
		}
		ov.HoldingsAgeDays = &days
		ov.StalestBookID, ov.StalestBookName = oldestBook.ID, oldestBook.Name
	}

	// Counted user-wide (quick analyses included), not per portfolio, so the
	// overview costs the same whether there is one portfolio or fifty.
	weekAgo := time.Now().Add(-7 * 24 * time.Hour)
	recentRuns, err := s.runs.CountSince(ctx, userID, weekAgo.Unix())
	if err != nil {
		return ov, err
	}
	ov.RecentAnalysisCount = recentRuns

	// Already ordered newest-first and limited by the repository.
	events, err := s.alerts.ListEvents(ctx, userID, "", 5)
	if err != nil {
		return ov, err
	}
	ov.RecentAlertEvents = events

	unread, err := s.notifications.UnreadCount(ctx, userID)
	if err != nil {
		return ov, err
	}
	ov.UnreadNotifications = unread
	latest, err := s.notifications.List(ctx, userID, false, 3)
	if err != nil {
		return ov, err
	}
	ov.LatestNotifications = latest

	rules, err := s.alerts.ListRules(ctx, userID)
	if err != nil {
		return ov, err
	}
	// A rule pointing at a book that is not in the list at all is a different
	// problem, and calling it archived would blame archiving for it.
	archivedBooks := map[string]bool{}
	for _, p := range portfolios {
		if p.Archived() {
			archivedBooks[p.ID] = true
		}
	}
	for _, r := range rules {
		if !r.Enabled {
			// Switched off by hand is not a surprise and not worth flagging.
			continue
		}
		ov.ActiveAlertCount++
		if archivedBooks[r.PortfolioID] {
			ov.DeadAlertCount++
		}
	}

	jobs, err := s.schedules.ListEnabledByUser(ctx, userID)
	if err != nil {
		return ov, err
	}
	// Filled in here rather than added as a new Overview field: the jobs are already
	// in the payload, and a schedule that has failed every night for a month is
	// exactly what 需要关注 exists for — nothing on a page anyone visits routinely
	// would otherwise say so.
	ov.UpcomingJobs = s.markJobRunHealth(ctx, userID, jobs)

	if s.reports != nil {
		reports, err := s.reports.ListRecentRuns(ctx, userID, 5)
		if err != nil {
			return ov, err
		}
		ov.RecentReports = reports
	}
	if ov.RecentReports == nil {
		ov.RecentReports = []domain.ReportRun{}
	}

	// One card among many: a failure here logs and leaves the trend empty rather
	// than taking the whole dashboard down.
	if s.dailyTotals != nil {
		since := time.Now().Add(-assetTrendDays * 24 * time.Hour).Unix()
		trend, err := s.dailyTotals.DailyTotals(ctx, userID, since)
		if err != nil {
			log.Printf("dashboard: asset trend for %s: %v", userID, err)
		} else {
			ov.AssetTrend = trend
		}
	}
	if ov.AssetTrend == nil {
		ov.AssetTrend = []repository.DailyTotal{}
	}

	// Deliberately every book, archived included: money banked in a book you later
	// retired is still money you banked, and a lifetime realized figure that fell
	// the day someone tidied up would be false. The asymmetry with the holdings
	// figures above is the point — those are "what I hold now", this is "what I
	// have made".
	//
	// Like the trend, one card: a ledger read that fails logs and leaves the card
	// empty rather than failing the whole overview.
	ledgerRead := false
	tradeCount := 0
	if s.trades != nil {
		trades, err := s.trades.ListByUser(ctx, userID)
		if err != nil {
			log.Printf("dashboard: realized p&l for %s: %v", userID, err)
			ov.LedgerError = "交易流水这次没读出来，已实现盈亏与总盈亏暂不显示"
		} else {
			s.fillRealized(&ov, trades)
			s.fillUnlisted(&ov, portfolios, trades)
			ledgerRead = true
			tradeCount = len(trades)
		}
	}
	// Both halves are known only now: the banked one needs the ledger, the paper
	// one the cost basis. A read that failed leaves RealizedPnL at a 0 nobody
	// produced, so no total is published at all in that case.
	if ledgerRead && (len(allHoldings) > 0 || tradeCount > 0) {
		combined := domain.BuildBookPnL(allHoldings, domain.LedgerBasis{RealizedPnL: ov.RealizedPnL})
		ov.TotalPnL = combined.Total
		ov.UncostedCodes = combined.UncostedCodes
		ov.UncostedAmount = combined.UncostedAmount
	}

	if ov.LatestNotifications == nil {
		ov.LatestNotifications = []domain.Notification{}
	}
	if ov.RecentAlertEvents == nil {
		ov.RecentAlertEvents = []domain.AlertEvent{}
	}
	if ov.UpcomingJobs == nil {
		ov.UpcomingJobs = []domain.ScheduledJob{}
	}
	return ov, nil
}

// markJobRunHealth fills in how each enabled job has been doing.
//
// Context on one card, so a failed lookup leaves the jobs listed without it rather
// than failing the whole overview. Absent is also the honest answer: a job reported
// with no outcome reads as "never run", which the UI already distinguishes, while a
// fabricated success would be a claim.
func (s *DashboardService) markJobRunHealth(ctx context.Context, userID string, jobs []domain.ScheduledJob) []domain.ScheduledJob {
	reader, ok := s.schedules.(JobRunHealthReader)
	if !ok {
		return jobs
	}
	health, err := reader.RecentRunHealthByJob(ctx, userID)
	if err != nil {
		log.Printf("dashboard: job run health for %s: %v", userID, err)
		return jobs
	}
	for i := range jobs {
		if h, found := health[jobs[i].ID]; found {
			jobs[i].LastRunStatus, jobs[i].LastRunStreak = h.Status, h.Streak
		}
	}
	return jobs
}

// fillUnlisted counts open ledger positions that their own book does not list.
//
// Per book against its own ledger, not pooled: a code held in one book and traded in
// another is missing from the second, and pooling them would hide exactly that. It
// costs nothing extra — the trades were already read for the realized figure, and the
// portfolios for everything above.
func (s *DashboardService) fillUnlisted(ov *Overview, portfolios []domain.Portfolio, trades []domain.Trade) {
	byBook := map[string][]domain.Trade{}
	for _, trade := range trades {
		byBook[trade.PortfolioID] = append(byBook[trade.PortfolioID], trade)
	}

	for _, p := range portfolios {
		// Archived books are out of every other holdings figure; a warning about a
		// book nobody maintains any more would be noise.
		if p.Archived() {
			continue
		}
		rows, ok := byBook[p.ID]
		if !ok {
			continue
		}
		listed := map[string]bool{}
		for _, h := range p.Holdings {
			listed[domain.NormalizeCode(h.Code)] = true
		}
		for _, code := range domain.BuildLedgerBasis(chronological(rows)).ByCode {
			// Nothing left of a closed position, so nothing missing from the book. A
			// code whose amortization failed has no trustworthy share count either.
			if code.Closed || code.RemainingShares == nil || *code.RemainingShares <= 0 {
				continue
			}
			if listed[domain.NormalizeCode(code.Code)] {
				continue
			}
			ov.UnlistedPositions++
			if ov.UnlistedBookID == "" {
				ov.UnlistedBookID, ov.UnlistedBookName = p.ID, p.Name
			}
		}
	}
}
