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
			// The cost columns appear only for a book that records costs: two
			// columns of dashes are worse than none.
			costed := len(p.Costs) > 0
			b.WriteString("### 持仓\n\n| 代码 | 金额 | 占比 | 现价 |")
			if costed {
				b.WriteString(" 成本 | 持有收益 |")
			}
			b.WriteString("\n|---|---|---|---|")
			if costed {
				b.WriteString("---|---|")
			}
			b.WriteString("\n")
			for _, h := range p.Holdings {
				fmt.Fprintf(&b, "| %s | %.2f | %.1f%% | %s |", h.Code, h.Amount, h.Allocation*100, priceCell(h.Quote))
				if costed {
					cost, ok := p.Costs[h.Code]
					if !ok {
						// An em dash, not a 0: a 0 cost turns the whole position
						// into profit.
						b.WriteString(" — | — |")
					} else {
						fmt.Fprintf(&b, " %.2f | %.2f |", cost.CostAmount, cost.HoldingGain)
					}
				}
				b.WriteString("\n")
			}
			b.WriteString("\n")
		}
		if hasSection(sections, domain.SectionPerformance) {
			b.WriteString("### 绩效\n\n")
			if hasCurve(p) {
				fmt.Fprintf(&b, "- 累计收益率: %.2f%%\n- 最大回撤: %.2f%%\n- 观测点: %d\n", p.CumulativeReturnPct, p.MaxDrawdownPct, len(p.ValuePoints))
			} else {
				fmt.Fprintf(&b, "- %s\n", noCurveNote)
			}
			if p.AnnualizedReturnPct != nil {
				fmt.Fprintf(&b, "- 年化收益: %.2f%%\n", *p.AnnualizedReturnPct)
			}
			if p.AnnualizedVolatilityPct != nil {
				fmt.Fprintf(&b, "- 年化波动: %.2f%%\n", *p.AnnualizedVolatilityPct)
			}
			if p.AnnualizedNote != "" {
				fmt.Fprintf(&b, "- %s\n", p.AnnualizedNote)
			}
			for _, note := range p.SuspectSplitNotes {
				fmt.Fprintf(&b, "- ⚠️ %s\n", note)
			}
			if p.BenchmarkName != "" {
				fmt.Fprintf(&b, "- %s 同期: %.2f%%\n- 超额收益: %.2f%%\n", p.BenchmarkName, p.BenchmarkReturnPct, p.ExcessReturnPct)
			}
			if p.LedgerError != "" {
				fmt.Fprintf(&b, "- ⚠️ %s\n", p.LedgerError)
			}
			if p.Ledger != nil {
				fmt.Fprintf(&b, "- 已实现盈亏: %.2f（来自 %d 条流水）\n- 净投入: %.2f\n",
					p.Ledger.RealizedPnL, p.Ledger.TradeCount, p.Ledger.NetInvested)
				if p.Ledger.FeeTotal > 0 {
					fmt.Fprintf(&b, "- 累计费用: %.2f（已包含在上面两个数里）\n", p.Ledger.FeeTotal)
				}
				if len(p.Ledger.SkippedCodes) > 0 {
					fmt.Fprintf(&b, "- 已实现盈亏不含 %d 个无法摊销成本的标的: %s\n",
						len(p.Ledger.SkippedCodes), strings.Join(p.Ledger.SkippedCodes, "、"))
				}
				if len(p.Ledger.ByCode) > 0 {
					b.WriteString("\n#### 已实现盈亏按标的\n\n| 代码 | 名称 | 买入 | 卖出 | 已实现 | 剩余成本 | 笔数 |\n|---|---|---|---|---|---|---|\n")
					for _, line := range p.Ledger.ByCode {
						fmt.Fprintf(&b, "| %s | %s | %.2f | %.2f | %s | %s | %d |\n",
							line.Code, orDash(line.Name), line.BuyAmount, line.SellAmount,
							moneyOrReason(line.RealizedPnL, line.Unknown), moneyOrReason(line.RemainingCost, ""),
							line.TradeCount)
					}
					b.WriteString("\n")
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
		if hasSection(sections, domain.SectionIndustryMix) && p.IndustryMix != nil {
			mix := p.IndustryMix
			b.WriteString("### 持仓行业分布\n\n")
			// The denominator first: 40% of what. Every percentage below is over the
			// whole holdings total, so the slices and the unclassified lines add to
			// 100% instead of renormalising over what happened to be classified.
			fmt.Fprintf(&b, "_口径：占比的分母是全部持仓 %.2f（不含现金），其中已归类 %.2f_\n\n",
				mix.TotalAmount, mix.ClassifiedAmount)
			b.WriteString("| 行业 | 金额 | 占比 | 主要来自 |\n|---|---|---|---|\n")
			for _, slice := range mix.Slices {
				fmt.Fprintf(&b, "| %s | %.2f | %.1f%% | %s |\n",
					slice.Industry, slice.Amount, slice.WeightPct, strings.Join(slice.ViaCodes, "、"))
			}
			b.WriteString("\n")
			if len(mix.Uncategorized) > 0 {
				b.WriteString("#### 无法归类的部分\n\n| 代码 | 名称 | 金额 | 原因 |\n|---|---|---|---|\n")
				for _, line := range mix.Uncategorized {
					fmt.Fprintf(&b, "| %s | %s | %.2f | %s |\n",
						line.Code, orDash(line.Name), line.Amount, line.Reason)
				}
				b.WriteString("\n")
			}
			for _, finding := range mix.Findings {
				fmt.Fprintf(&b, "- **%s** %s\n", finding.Title, finding.Detail)
			}
			for _, caveat := range mix.Caveats {
				fmt.Fprintf(&b, "- %s\n", caveat)
			}
			b.WriteString("\n")
		}
		if hasSection(sections, domain.SectionPositionChanges) && p.PositionChanges != nil {
			changes := p.PositionChanges
			b.WriteString("### 持仓变动\n\n")
			if changes.FromDate == "" {
				fmt.Fprintf(&b, "_%s_\n\n", noChangeWindowNote)
			} else {
				fmt.Fprintf(&b, "_比较 %s 与 %s 两天的快照，另有 %d 个持仓没有变动_\n\n",
					changes.FromDate, changes.ToDate, changes.Unchanged)
				if len(changes.Changes) == 0 {
					b.WriteString("_这段时间内持仓没有变动。_\n\n")
				} else {
					b.WriteString("| 代码 | 名称 | 变动 | 份额 | 金额 |\n|---|---|---|---|---|\n")
					for _, change := range changes.Changes {
						fmt.Fprintf(&b, "| %s | %s | %s | %s | %.2f → %.2f |\n",
							change.Code, orDash(change.Name), changeLabel(change), changeShares(change),
							change.BeforeAmount, change.AfterAmount)
					}
					b.WriteString("\n")
					// The rule the whole section rests on, stated where the numbers are.
					b.WriteString("_判断依据是份额而不是金额：金额每天随行情变动，只看金额会把上涨读成加仓。_\n\n")
					if changes.Unattributed > 0 {
						fmt.Fprintf(&b, "_其中 %d 行当时取不到价格，只能给出金额变化，不能断定是不是交易。_\n\n", changes.Unattributed)
					}
				}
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
