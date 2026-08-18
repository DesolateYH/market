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
		f.SetSheetRow(sheet, "A1", &[]any{"组合", "代码", "金额", "占比%", "现价"})
		row := 2
		for _, p := range data.Portfolios {
			for _, h := range p.Holdings {
				// Leave the cell empty rather than writing 0, which a spreadsheet
				// will happily average into a nonsense number.
				var price any
				if v, ok := domain.QuotePrice(h.Quote); ok {
					price = v
				}
				f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{p.Name, h.Code, h.Amount, h.Allocation * 100, price})
				row++
			}
		}
	}

	if hasSection(sections, domain.SectionPerformance) {
		sheet := "Performance"
		_, _ = f.NewSheet(sheet)
		used = true
		f.SetSheetRow(sheet, "A1", &[]any{"组合", "累计收益率%", "最大回撤%", "观测点", "对比基准", "基准同期%", "超额收益%"})
		row := 2
		for _, p := range data.Portfolios {
			// Blank rather than 0 when there is no benchmark: a 0 in a return
			// column reads as "the index went nowhere".
			var benchReturn, excess any
			if p.BenchmarkName != "" {
				benchReturn, excess = p.BenchmarkReturnPct, p.ExcessReturnPct
			}
			f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{
				p.Name, p.CumulativeReturnPct, p.MaxDrawdownPct, len(p.ValuePoints),
				p.BenchmarkName, benchReturn, excess,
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
func writeLedgerSheets(f *excelize.File, data ReportData) {
	var withLedger, withYears []PortfolioSection
	for _, p := range data.Portfolios {
		if p.Ledger == nil {
			continue
		}
		withLedger = append(withLedger, p)
		if len(p.Ledger.ByYear) > 0 {
			withYears = append(withYears, p)
		}
	}
	if len(withLedger) == 0 {
		return
	}

	sheet := "Ledger"
	_, _ = f.NewSheet(sheet)
	f.SetSheetRow(sheet, "A1", &[]any{"组合", "已实现盈亏", "净投入", "流水笔数", "未摊销成本的标的"})
	row := 2
	for _, p := range withLedger {
		f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{
			p.Name, p.Ledger.RealizedPnL, p.Ledger.NetInvested, p.Ledger.TradeCount,
			strings.Join(p.Ledger.SkippedCodes, "、"),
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
