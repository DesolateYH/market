package reportgen

import (
	"strconv"
	"strings"
	"time"

	"market-backend/internal/domain"
)

// ReportData is the renderer input. It uses only domain + plain types (no
// application import) so reportgen never creates an import cycle.
type ReportData struct {
	GeneratedAt time.Time
	Title       string
	Portfolios  []PortfolioSection
	// Notice explains anything the report could not include (e.g. portfolios
	// that were deleted after the template was written).
	Notice string
}

// HoldingCost is one position's recorded cost and the gain against it.
//
// It travels beside the holdings rather than inside them: domain.AnalyzedHolding
// is what an analysis run persists, and it has never carried a cost.
type HoldingCost struct {
	CostAmount  float64
	HoldingGain float64
}

type PortfolioSection struct {
	Name     string
	Holdings []domain.AnalyzedHolding
	// Costs is keyed by holding code, and holds only the positions that recorded
	// one — cost is optional per holding, so a partly-costed book is normal and a
	// missing entry has to render as unknown rather than as 0. Empty means the
	// book records no costs at all, and the columns are then left out entirely.
	Costs               map[string]HoldingCost
	AISummaryMD         string
	CumulativeReturnPct float64
	MaxDrawdownPct      float64
	ValuePoints         []ValuePoint
	RecentEvents        []domain.AlertEvent
	// BenchmarkName is empty when no index comparison was available, in which
	// case the two figures below are meaningless and must not be rendered.
	BenchmarkName      string
	BenchmarkReturnPct float64
	ExcessReturnPct    float64
	MonthlyReturns     []MonthlyReturn
	// AnnualizedReturnPct and AnnualizedVolatilityPct are nil when the observation
	// window could not support them, with AnnualizedNote carrying the reason. A
	// 0.00% in an archived file is a claim nobody can go back and check.
	AnnualizedReturnPct     *float64
	AnnualizedVolatilityPct *float64
	AnnualizedNote          string
	// SuspectSplitNotes are periods the return engine is known to attribute
	// wrongly — a share split reads as a price collapse. They ride into the file
	// because this is the archived copy: months later there is nothing beside a
	// −50% to say it was a 2:1 split rather than a halving.
	SuspectSplitNotes []string
	// Ledger is nil when the portfolio has no trades recorded. A zero-valued
	// struct would render as "已实现盈亏 0.00", telling the reader their selling
	// made them nothing rather than that nothing was recorded.
	Ledger *LedgerSummary
	// LedgerError is set when the ledger could not be read, and leaves Ledger nil.
	// Without it a failed read is indistinguishable from having no trades: the
	// realized P&L and the fee total simply vanish from the file, and a reader
	// whose book is full of trades has nothing telling them why. Same reason the
	// dashboard carries one — 「读不到」和「没有」会导出相反的结论 — and it matters
	// more here, because this copy is read away from the app.
	LedgerError string
	// IndustryMix is nil when the mix could not be computed — the classifier was
	// unreachable, or the book holds nothing. An empty table would read as "0% in
	// every industry" rather than "not known".
	//
	// The domain type is carried through as-is: it already states its own
	// denominator and lists the money it could not classify, and a report-local
	// copy would be a second place for those rules to drift.
	IndustryMix *domain.IndustryMix
	// PositionChanges is what moved over the reporting window. Nil when it could
	// not be worked out at all; a value with an empty FromDate means there were not
	// enough observations to compare, which is not the same as nothing moving.
	PositionChanges *domain.PositionChanges
}

// LedgerSummary is what the 交易流水 adds to a report: money actually banked,
// against the cash actually put in. Both are separate from the return figures
// above, which are about what is still held.
type LedgerSummary struct {
	RealizedPnL float64
	NetInvested float64
	// FeeTotal is every fee in the ledger. Already inside the two figures above, and
	// reported anyway because fees are real money that otherwise only appears one row
	// at a time — and an archived report is read months later with nothing beside it
	// to work that out from.
	FeeTotal   float64
	TradeCount int
	// SkippedCodes are left out of RealizedPnL because their cost could not be
	// amortized. Naming them is what keeps the total from reading as complete.
	SkippedCodes []string
	// ByYear decomposes RealizedPnL by the year the money was banked in, newest
	// first. Empty when nothing has been sold — a single row reading 0.00 would
	// answer "did this book bank anything" with a number rather than "nothing
	// was sold".
	ByYear []YearlyLine
	// ByCode is what each code contributed, biggest banked figure first. Empty
	// leaves the table out: the totals above already say what there is to say
	// about a book with one position.
	ByCode []CodeLine
}

// CodeLine is one code's share of the banked P&L.
//
// RealizedPnL and RemainingCost are nil — never 0 — when the cost could not be
// amortized, with Unknown carrying the reason. A 0 there reads as break-even on a
// position that was actually sold.
type CodeLine struct {
	Code          string
	Name          string
	BuyAmount     float64
	SellAmount    float64
	RealizedPnL   *float64
	RemainingCost *float64
	Unknown       string
	TradeCount    int
}

// YearlyLine is one calendar year's share of the banked P&L.
type YearlyLine struct {
	Year           string
	RealizedPnL    float64
	RealizingCount int
	SkippedCodes   []string
}

type ValuePoint struct {
	T     time.Time
	Value float64
}

// MonthlyReturn is one calendar month's return, so a mailed report says which
// months made money instead of only a single cumulative figure.
type MonthlyReturn struct {
	Month     string
	ReturnPct float64
}

// Renderer writes a report file for the given data + selected sections to outPath.
type Renderer interface {
	Format() string
	Render(data ReportData, sections []string, outPath string) error
}

func hasSection(sections []string, name domain.ReportSection) bool {
	for _, s := range sections {
		if s == string(name) {
			return true
		}
	}
	return false
}

// hasCurve says whether the return figures describe anything.
//
// A book with fewer than two market-value observations has an unknown return, not
// a zero one: "累计收益率 0.00% / 最大回撤 0.00%" reads as a flat book that never
// drew down, and the report is the archived copy where nothing else contradicts
// it. Two points is the minimum for the curve to have moved at all.
func hasCurve(p PortfolioSection) bool { return len(p.ValuePoints) >= 2 }

// noCurveNote replaces the figures when there is no curve.
const noCurveNote = "还没有市值观测点（或只有一个），累计收益率与回撤无法计算——每个交易日会自动记录一次市值，攒够两天才有曲线"

// changeLabel names a position move for a reader.
//
// An unattributed row gets 金额变多/金额变少 rather than 加仓/减仓: an amount-based
// holding's value moves with the market every day, and this file is read months
// later with nothing beside it to correct the claim.
func changeLabel(change domain.PositionChange) string {
	switch change.Kind {
	case domain.PositionAdded:
		return "新增"
	case domain.PositionRemoved:
		return "清空"
	case domain.PositionIncreased:
		if change.Attributed {
			return "加仓"
		}
		return "金额变多"
	case domain.PositionReduced:
		if change.Attributed {
			return "减仓"
		}
		return "金额变少"
	}
	return string(change.Kind)
}

// changeShares is the share delta, or an em dash when no price was available to
// derive one from.
func changeShares(change domain.PositionChange) string {
	if change.SharesDelta == nil {
		return "—"
	}
	return strconv.FormatFloat(*change.SharesDelta, 'f', -1, 64)
}

// noChangeWindowNote covers the case that would otherwise render as "nothing
// moved", which is the one thing it does not mean.
const noChangeWindowNote = "这段时间内没有足够的市值记录（不足两天），无法比较持仓变动。"

// orDash keeps an empty cell from collapsing a table row. An unnamed holding is
// normal — a code straight off a screenshot often has no name — and an empty cell
// in the middle of a Markdown table reads as a broken table.
func orDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "—"
	}
	return value
}

// priceCell formats a holding's price for a text/HTML table. An unpriced
// holding gets an em dash: "0" in a price column reads as a worthless
// position rather than "no quote was available".
func priceCell(q domain.AssetQuote) string {
	price, ok := domain.QuotePrice(q)
	if !ok {
		return "—"
	}
	return strconv.FormatFloat(price, 'g', 4, 64)
}

// Disclaimer is appended to every generated report. These files get mailed
// out and archived away from the app, where nothing else says what they are.
const Disclaimer = "本报表由 AI 依据公开行情与资讯生成，仅供参考，不构成投资建议；数据可能延迟或有误，请自行核实。"

// moneyOrReason formats a figure that may not exist. The reason takes the cell
// when there is one, because "—" alone leaves the reader to guess whether the
// number is zero, missing or broken.
func moneyOrReason(value *float64, reason string) string {
	if value != nil {
		return strconv.FormatFloat(*value, 'f', 2, 64)
	}
	if strings.TrimSpace(reason) != "" {
		return reason
	}
	return "—"
}
