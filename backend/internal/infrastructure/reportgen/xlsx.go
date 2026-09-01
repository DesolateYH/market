package reportgen

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"

	"market-backend/internal/domain"
)

type XLSXRenderer struct{}

func NewXLSXRenderer() *XLSXRenderer { return &XLSXRenderer{} }

func (XLSXRenderer) Format() string { return "xlsx" }

func (XLSXRenderer) Render(data ReportData, sections []string, outPath string) error {
	f := excelize.NewFile()
	defer f.Close()
	// excelize starts with a default "Sheet1"; we build named sheets then delete it if unused.
	used := false

	if hasSection(sections, domain.SectionPortfolioOverview) {
		sheet := "Holdings"
		_, _ = f.NewSheet(sheet)
		used = true
		f.SetSheetRow(sheet, "A1", &[]any{"组合", "代码", "金额", "占比%", "现价", "成本", "持有收益"})
		row := 2
		for _, p := range data.Portfolios {
			for _, h := range p.Holdings {
				// Leave the cell empty rather than writing 0, which a spreadsheet
				// will happily average into a nonsense number. Cost is optional per
				// holding, so the same rule covers an uncosted position.
				var price, cost, gain any
				if v, ok := domain.QuotePrice(h.Quote); ok {
					price = v
				}
				if recorded, ok := p.Costs[h.Code]; ok {
					cost, gain = recorded.CostAmount, recorded.HoldingGain
				}
				f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{p.Name, h.Code, h.Amount, h.Allocation * 100, price, cost, gain})
				row++
			}
		}
	}

	if hasSection(sections, domain.SectionPerformance) {
		sheet := "Performance"
		_, _ = f.NewSheet(sheet)
		used = true
		f.SetSheetRow(sheet, "A1", &[]any{"组合", "累计收益率%", "年化收益%", "年化波动%", "最大回撤%", "观测点", "对比基准", "基准同期%", "超额收益%", "口径提醒"})
		row := 2
		for _, p := range data.Portfolios {
			// Blank rather than 0 when there is no benchmark: a 0 in a return
			// column reads as "the index went nowhere".
			var benchReturn, excess any
			if p.BenchmarkName != "" {
				benchReturn, excess = p.BenchmarkReturnPct, p.ExcessReturnPct
			}
			// Empty cells, not zeroes, for anything the observations could not
			// support — a spreadsheet will happily average a 0 into a nonsense
			// number. With no curve at all that covers the return and the drawdown
			// too: a 0 there reads as a flat book that never drew down.
			var annualized, volatility, cumulative, drawdown any
			if p.AnnualizedReturnPct != nil {
				annualized = *p.AnnualizedReturnPct
			}
			if p.AnnualizedVolatilityPct != nil {
				volatility = *p.AnnualizedVolatilityPct
			}
			if hasCurve(p) {
				cumulative, drawdown = p.CumulativeReturnPct, p.MaxDrawdownPct
			}
			// The caveat sits in the same row as the number it qualifies: a
			// spreadsheet reader sorts by 累计收益率% and never sees a note kept
			// somewhere else.
			var caveat any
			if len(p.SuspectSplitNotes) > 0 {
				caveat = strings.Join(p.SuspectSplitNotes, "；")
			}
			f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{
				p.Name, cumulative, annualized, volatility, drawdown, len(p.ValuePoints),
				p.BenchmarkName, benchReturn, excess, caveat,
			})
			row++
		}
		// value series sheet
		vsheet := "ValueSeries"
		_, _ = f.NewSheet(vsheet)
		f.SetSheetRow(vsheet, "A1", &[]any{"组合", "时间", "持仓市值"})
		vrow := 2
		for _, p := range data.Portfolios {
			for _, vp := range p.ValuePoints {
				f.SetSheetRow(vsheet, fmt.Sprintf("A%d", vrow), &[]any{p.Name, vp.T.Format("2006-01-02 15:04"), vp.Value})
				vrow++
			}
		}
		// monthly returns sheet
		msheet := "MonthlyReturns"
		_, _ = f.NewSheet(msheet)
		f.SetSheetRow(msheet, "A1", &[]any{"组合", "月份", "收益率%"})
		mrow := 2
		for _, p := range data.Portfolios {
			for _, m := range p.MonthlyReturns {
				f.SetSheetRow(msheet, fmt.Sprintf("A%d", mrow), &[]any{p.Name, m.Month, m.ReturnPct})
				mrow++
			}
		}
		writeLedgerSheets(f, data)
		writeLedgerByCodeSheet(f, data)
	}

	if hasSection(sections, domain.SectionIndustryMix) && writeIndustrySheets(f, data) {
		used = true
	}

	if hasSection(sections, domain.SectionPositionChanges) && writeChangeSheet(f, data) {
		used = true
	}

	if hasSection(sections, domain.SectionAlerts) {
		sheet := "Alerts"
		_, _ = f.NewSheet(sheet)
		used = true
		f.SetSheetRow(sheet, "A1", &[]any{"组合", "级别", "消息"})
		row := 2
		for _, p := range data.Portfolios {
			for _, e := range p.RecentEvents {
				f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{p.Name, string(e.Severity), e.Message})
				row++
			}
		}
	}

	if hasSection(sections, domain.SectionAISummary) {
		sheet := "AISummary"
		_, _ = f.NewSheet(sheet)
		used = true
		f.SetSheetRow(sheet, "A1", &[]any{"组合", "AI 分析摘要"})
		row := 2
		for _, p := range data.Portfolios {
			f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{p.Name, p.AISummaryMD})
			row++
		}
	}

	if used {
		f.DeleteSheet("Sheet1")
		// A spreadsheet gets forwarded and quoted from; say what it is inside
		// the file, not just in the email that carried it.
		notes := "说明"
		_, _ = f.NewSheet(notes)
		f.SetSheetRow(notes, "A1", &[]any{Disclaimer})
	}
	if err := f.SaveAs(outPath); err != nil {
		return fmt.Errorf("xlsx save: %w", err)
	}
	return nil
}

// writeLedgerSheets adds what was actually banked, alongside the return figures
// that only describe what is still held. The sheets appear only for books that
// have a ledger: a header row over no data reads as "nothing was banked", which
// is the same wrong claim a 0.00 would make.
//
// A book whose ledger could not be read gets a row too, with empty figures and
// the reason in 备注. Dropping it would put a failed read and a book with no
// trades in the same place — nowhere — and this sheet is where the numbers are
// read, so a note kept anywhere else is a note nobody sees.
func writeLedgerSheets(f *excelize.File, data ReportData) {
	var withLedger, withYears []PortfolioSection
	for _, p := range data.Portfolios {
		if p.Ledger == nil && p.LedgerError == "" {
			continue
		}
		withLedger = append(withLedger, p)
		if p.Ledger != nil && len(p.Ledger.ByYear) > 0 {
			withYears = append(withYears, p)
		}
	}
	if len(withLedger) == 0 {
		return
	}

	sheet := "Ledger"
	_, _ = f.NewSheet(sheet)
	f.SetSheetRow(sheet, "A1", &[]any{"组合", "已实现盈亏", "净投入", "累计费用", "流水笔数", "未摊销成本的标的", "备注"})
	row := 2
	for _, p := range withLedger {
		if p.Ledger == nil {
			f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{p.Name, nil, nil, nil, nil, nil, p.LedgerError})
			row++
			continue
		}
		f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{
			p.Name, p.Ledger.RealizedPnL, p.Ledger.NetInvested, p.Ledger.FeeTotal, p.Ledger.TradeCount,
			strings.Join(p.Ledger.SkippedCodes, "、"), nil,
		})
		row++
	}

	if len(withYears) == 0 {
		return
	}
	ysheet := "LedgerByYear"
	_, _ = f.NewSheet(ysheet)
	f.SetSheetRow(ysheet, "A1", &[]any{"组合", "年份", "已实现盈亏", "卖出/分红笔数", "未摊销成本的标的"})
	yrow := 2
	for _, p := range withYears {
		for _, y := range p.Ledger.ByYear {
			f.SetSheetRow(ysheet, fmt.Sprintf("A%d", yrow), &[]any{
				p.Name, y.Year, y.RealizedPnL, y.RealizingCount, strings.Join(y.SkippedCodes, "、"),
			})
			yrow++
		}
	}
}

// writeIndustrySheets adds where the money sits by industry, and the money that
// could not be placed. Reports true when it wrote anything.
//
// The sheets appear only for books whose mix was computed. An empty table would
// read as "0% in every industry" rather than "not known", and a spreadsheet
// invites exactly that kind of arithmetic on an empty column.
func writeIndustrySheets(f *excelize.File, data ReportData) bool {
	var withMix []PortfolioSection
	for _, p := range data.Portfolios {
		if p.IndustryMix != nil {
			withMix = append(withMix, p)
		}
	}
	if len(withMix) == 0 {
		return false
	}

	sheet := "IndustryMix"
	_, _ = f.NewSheet(sheet)
	// 持仓合计 travels on every row: the weight's denominator is the whole holdings
	// total, and a spreadsheet column of percentages with no denominator beside it
	// is the easiest thing in this file to misread.
	f.SetSheetRow(sheet, "A1", &[]any{"组合", "行业", "金额", "占比%", "主要来自", "持仓合计", "已归类"})
	row := 2
	for _, p := range withMix {
		for _, slice := range p.IndustryMix.Slices {
			f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{
				p.Name, slice.Industry, slice.Amount, slice.WeightPct,
				strings.Join(slice.ViaCodes, "、"),
				p.IndustryMix.TotalAmount, p.IndustryMix.ClassifiedAmount,
			})
			row++
		}
	}

	var withUnclassified []PortfolioSection
	for _, p := range withMix {
		if len(p.IndustryMix.Uncategorized) > 0 {
			withUnclassified = append(withUnclassified, p)
		}
	}
	if len(withUnclassified) == 0 {
		return true
	}
	usheet := "IndustryUncategorized"
	_, _ = f.NewSheet(usheet)
	f.SetSheetRow(usheet, "A1", &[]any{"组合", "代码", "名称", "金额", "原因"})
	urow := 2
	for _, p := range withUnclassified {
		for _, line := range p.IndustryMix.Uncategorized {
			f.SetSheetRow(usheet, fmt.Sprintf("A%d", urow), &[]any{
				p.Name, line.Code, line.Name, line.Amount, line.Reason,
			})
			urow++
		}
	}
	return true
}

// writeLedgerByCodeSheet adds what each code contributed. Books without a
// breakdown are skipped, and an unamortizable code leaves the figure cell empty
// with the reason in its own column — a 0 gets averaged into nonsense.
func writeLedgerByCodeSheet(f *excelize.File, data ReportData) {
	var withCodes []PortfolioSection
	for _, p := range data.Portfolios {
		if p.Ledger != nil && len(p.Ledger.ByCode) > 0 {
			withCodes = append(withCodes, p)
		}
	}
	if len(withCodes) == 0 {
		return
	}
	sheet := "LedgerByCode"
	_, _ = f.NewSheet(sheet)
	f.SetSheetRow(sheet, "A1", &[]any{"组合", "代码", "名称", "买入", "卖出", "已实现", "剩余成本", "笔数", "算不出来的原因"})
	row := 2
	for _, p := range withCodes {
		for _, line := range p.Ledger.ByCode {
			var realized, remaining any
			if line.RealizedPnL != nil {
				realized = *line.RealizedPnL
			}
			if line.RemainingCost != nil {
				remaining = *line.RemainingCost
			}
			f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{
				p.Name, line.Code, line.Name, line.BuyAmount, line.SellAmount,
				realized, remaining, line.TradeCount, line.Unknown,
			})
			row++
		}
	}
}

// writeChangeSheet adds what moved during the window. Reports true when it wrote
// anything.
//
// The share cell is left empty rather than zeroed for a row no price could
// attribute: a 0 there both reads as "no change" and gets averaged into nonsense
// by a spreadsheet. 变动 carries the hedged wording for the same rows.
func writeChangeSheet(f *excelize.File, data ReportData) bool {
	var withChanges []PortfolioSection
	for _, p := range data.Portfolios {
		if p.PositionChanges != nil && len(p.PositionChanges.Changes) > 0 {
			withChanges = append(withChanges, p)
		}
	}
	if len(withChanges) == 0 {
		return false
	}
	sheet := "PositionChanges"
	_, _ = f.NewSheet(sheet)
	f.SetSheetRow(sheet, "A1", &[]any{"组合", "起始日", "截止日", "代码", "名称", "变动", "份额变化", "变动前金额", "变动后金额", "能否确认为交易"})
	row := 2
	for _, p := range withChanges {
		changes := p.PositionChanges
		for _, change := range changes.Changes {
			var shares any
			if change.SharesDelta != nil {
				shares = *change.SharesDelta
			}
			attributed := "是"
			if !change.Attributed {
				attributed = "否（当时取不到价格）"
			}
			f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{
				p.Name, changes.FromDate, changes.ToDate, change.Code, change.Name,
				changeLabel(change), shares, change.BeforeAmount, change.AfterAmount, attributed,
			})
			row++
		}
	}
	return true
}
