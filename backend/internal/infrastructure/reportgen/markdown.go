package reportgen

import (
	"fmt"
	"os"
	"strings"

	"market-backend/internal/domain"
)

type MarkdownRenderer struct{}

func NewMarkdownRenderer() *MarkdownRenderer { return &MarkdownRenderer{} }

func (MarkdownRenderer) Format() string { return "markdown" }

func (MarkdownRenderer) Render(data ReportData, sections []string, outPath string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", data.Title)
	fmt.Fprintf(&b, "_生成时间: %s_\n\n", data.GeneratedAt.Format("2006-01-02 15:04:05 MST"))
	if data.Notice != "" {
		fmt.Fprintf(&b, "> %s\n\n", data.Notice)
	}

	for _, p := range data.Portfolios {
		fmt.Fprintf(&b, "## %s\n\n", p.Name)

		if hasSection(sections, domain.SectionPortfolioOverview) {
			b.WriteString("### 持仓\n\n| 代码 | 金额 | 占比 | 现价 |\n|---|---|---|---|\n")
			for _, h := range p.Holdings {
				fmt.Fprintf(&b, "| %s | %.2f | %.1f%% | %s |\n", h.Code, h.Amount, h.Allocation*100, priceCell(h.Quote))
			}
			b.WriteString("\n")
		}
		if hasSection(sections, domain.SectionPerformance) {
			fmt.Fprintf(&b, "### 绩效\n\n- 累计收益率: %.2f%%\n- 最大回撤: %.2f%%\n- 观测点: %d\n", p.CumulativeReturnPct, p.MaxDrawdownPct, len(p.ValuePoints))
			if p.BenchmarkName != "" {
				fmt.Fprintf(&b, "- %s 同期: %.2f%%\n- 超额收益: %.2f%%\n", p.BenchmarkName, p.BenchmarkReturnPct, p.ExcessReturnPct)
			}
			if p.Ledger != nil {
				fmt.Fprintf(&b, "- 已实现盈亏: %.2f（来自 %d 条流水）\n- 净投入: %.2f\n",
					p.Ledger.RealizedPnL, p.Ledger.TradeCount, p.Ledger.NetInvested)
				if len(p.Ledger.SkippedCodes) > 0 {
					fmt.Fprintf(&b, "- 已实现盈亏不含 %d 个无法摊销成本的标的: %s\n",
						len(p.Ledger.SkippedCodes), strings.Join(p.Ledger.SkippedCodes, "、"))
				}
				if len(p.Ledger.ByYear) > 0 {
					b.WriteString("\n#### 已实现盈亏按年份\n\n| 年份 | 已实现盈亏 | 卖出/分红笔数 | 备注 |\n|---|---|---|---|\n")
					for _, y := range p.Ledger.ByYear {
						note := "—"
						if len(y.SkippedCodes) > 0 {
							note = "不含 " + strings.Join(y.SkippedCodes, "、")
						}
						fmt.Fprintf(&b, "| %s | %.2f | %d | %s |\n", y.Year, y.RealizedPnL, y.RealizingCount, note)
					}
				}
			}
			b.WriteString("\n")
			// One month only restates the cumulative figure above.
			if len(p.MonthlyReturns) > 1 {
				b.WriteString("#### 月度收益率\n\n| 月份 | 收益率 |\n|---|---|\n")
				for _, m := range p.MonthlyReturns {
					fmt.Fprintf(&b, "| %s | %.2f%% |\n", m.Month, m.ReturnPct)
				}
				b.WriteString("\n")
			}
		}
		if hasSection(sections, domain.SectionAISummary) && p.AISummaryMD != "" {
			b.WriteString("### AI 分析摘要\n\n")
			b.WriteString(p.AISummaryMD)
			b.WriteString("\n\n")
		}
		if hasSection(sections, domain.SectionAlerts) {
			b.WriteString("### 近期告警\n\n")
			if len(p.RecentEvents) == 0 {
				b.WriteString("_无_\n\n")
			} else {
				for _, e := range p.RecentEvents {
					fmt.Fprintf(&b, "- [%s] %s\n", e.Severity, e.Message)
				}
				b.WriteString("\n")
			}
		}
	}
	fmt.Fprintf(&b, "---\n\n_%s_\n", Disclaimer)
	return os.WriteFile(outPath, []byte(b.String()), 0o644)
}
