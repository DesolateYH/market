package reportgen

import (
	"fmt"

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
		f.SetSheetRow(sheet, "A1", &[]any{"组合", "累计收益率%", "最大回撤%", "观测点"})
		row := 2
		for _, p := range data.Portfolios {
			f.SetSheetRow(sheet, fmt.Sprintf("A%d", row), &[]any{p.Name, p.CumulativeReturnPct, p.MaxDrawdownPct, len(p.ValuePoints)})
			row++
		}
		// value series sheet
		vsheet := "ValueSeries"
		_, _ = f.NewSheet(vsheet)
		f.SetSheetRow(vsheet, "A1", &[]any{"组合", "时间", "名义价值"})
		vrow := 2
		for _, p := range data.Portfolios {
			for _, vp := range p.ValuePoints {
				f.SetSheetRow(vsheet, fmt.Sprintf("A%d", vrow), &[]any{p.Name, vp.T.Format("2006-01-02 15:04"), vp.Value})
				vrow++
			}
		}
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
