package reportgen

import (
	"bytes"
	"fmt"
	"html"
	"os"
	"strings"

	"market-backend/internal/domain"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// mdToHTML converts AI-generated Markdown (including GFM tables) into HTML.
// Raw HTML and unsafe URLs in the source are stripped (goldmark's safe default),
// so untrusted model output cannot inject markup into the report.
var mdToHTML = goldmark.New(goldmark.WithExtensions(extension.GFM))

func renderMarkdownToHTML(md string) string {
	var buf bytes.Buffer
	if err := mdToHTML.Convert([]byte(md), &buf); err != nil {
		// Never drop content: fall back to escaped preformatted text.
		return fmt.Sprintf("<pre style=\"white-space:pre-wrap\">%s</pre>", html.EscapeString(md))
	}
	return buf.String()
}

type HTMLRenderer struct{}

func NewHTMLRenderer() *HTMLRenderer { return &HTMLRenderer{} }

func (HTMLRenderer) Format() string { return "html" }

const htmlStyle = `<style>body{font-family:-apple-system,Segoe UI,Roboto,sans-serif;max-width:900px;margin:2rem auto;color:#0f172a;padding:0 1rem}h1{border-bottom:2px solid #e2e8f0;padding-bottom:.3rem}h2{margin-top:2rem;color:#1e293b}table{border-collapse:collapse;width:100%;margin:.5rem 0}th,td{border:1px solid #e2e8f0;padding:.4rem .6rem;text-align:left;font-size:14px}th{background:#f8fafc}.muted{color:#64748b;font-size:13px}.sev{font-size:12px;color:#b45309}</style>`

func (HTMLRenderer) Render(data ReportData, sections []string, outPath string) error {
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"zh\"><head><meta charset=\"utf-8\">")
	fmt.Fprintf(&b, "<title>%s</title>%s</head><body>", html.EscapeString(data.Title), htmlStyle)
	fmt.Fprintf(&b, "<h1>%s</h1><p class=\"muted\">生成时间: %s</p>", html.EscapeString(data.Title), data.GeneratedAt.Format("2006-01-02 15:04:05 MST"))
	if data.Notice != "" {
		fmt.Fprintf(&b, "<p class=\"muted\">%s</p>", html.EscapeString(data.Notice))
	}

	for _, p := range data.Portfolios {
		fmt.Fprintf(&b, "<h2>%s</h2>", html.EscapeString(p.Name))
		if hasSection(sections, domain.SectionPortfolioOverview) {
			// See the Markdown renderer: the cost columns are for costed books only.
			costed := len(p.Costs) > 0
			b.WriteString("<h3>持仓</h3><table><tr><th>代码</th><th>金额</th><th>占比</th><th>现价</th>")
			if costed {
				b.WriteString("<th>成本</th><th>持有收益</th>")
			}
			b.WriteString("</tr>")
			for _, h := range p.Holdings {
				fmt.Fprintf(&b, "<tr><td>%s</td><td>%.2f</td><td>%.1f%%</td><td>%s</td>", html.EscapeString(h.Code), h.Amount, h.Allocation*100, priceCell(h.Quote))
				if costed {
					if cost, ok := p.Costs[h.Code]; ok {
						fmt.Fprintf(&b, "<td>%.2f</td><td>%.2f</td>", cost.CostAmount, cost.HoldingGain)
					} else {
						b.WriteString("<td>—</td><td>—</td>")
					}
				}
				b.WriteString("</tr>")
			}
			b.WriteString("</table>")
		}
		if hasSection(sections, domain.SectionPerformance) {
			b.WriteString("<h3>绩效</h3><ul>")
			if hasCurve(p) {
				fmt.Fprintf(&b, "<li>累计收益率: %.2f%%</li><li>最大回撤: %.2f%%</li><li>观测点: %d</li>", p.CumulativeReturnPct, p.MaxDrawdownPct, len(p.ValuePoints))
			} else {
				fmt.Fprintf(&b, "<li class=\"muted\">%s</li>", html.EscapeString(noCurveNote))
			}
			if p.AnnualizedReturnPct != nil {
				fmt.Fprintf(&b, "<li>年化收益: %.2f%%</li>", *p.AnnualizedReturnPct)
			}
			if p.AnnualizedVolatilityPct != nil {
				fmt.Fprintf(&b, "<li>年化波动: %.2f%%</li>", *p.AnnualizedVolatilityPct)
			}
			for _, note := range p.SuspectSplitNotes {
				fmt.Fprintf(&b, "<li class=\"sev\">⚠️ %s</li>", html.EscapeString(note))
			}
			if p.AnnualizedNote != "" {
				fmt.Fprintf(&b, "<li class=\"muted\">%s</li>", html.EscapeString(p.AnnualizedNote))
			}
			if p.BenchmarkName != "" {
				fmt.Fprintf(&b, "<li>%s 同期: %.2f%%</li><li>超额收益: %.2f%%</li>",
					html.EscapeString(p.BenchmarkName), p.BenchmarkReturnPct, p.ExcessReturnPct)
			}
			if p.LedgerError != "" {
				fmt.Fprintf(&b, "<li class=\"sev\">⚠️ %s</li>", html.EscapeString(p.LedgerError))
			}
			if p.Ledger != nil {
				fmt.Fprintf(&b, "<li>已实现盈亏: %.2f（来自 %d 条流水）</li><li>净投入: %.2f</li>",
					p.Ledger.RealizedPnL, p.Ledger.TradeCount, p.Ledger.NetInvested)
				if p.Ledger.FeeTotal > 0 {
					fmt.Fprintf(&b, "<li>累计费用: %.2f（已包含在上面两个数里）</li>", p.Ledger.FeeTotal)
				}
				if len(p.Ledger.SkippedCodes) > 0 {
					fmt.Fprintf(&b, "<li>已实现盈亏不含 %d 个无法摊销成本的标的: %s</li>",
						len(p.Ledger.SkippedCodes), html.EscapeString(strings.Join(p.Ledger.SkippedCodes, "、")))
				}
			}
			b.WriteString("</ul>")
			if p.Ledger != nil && len(p.Ledger.ByCode) > 0 {
				b.WriteString("<h4>已实现盈亏按标的</h4><table><thead><tr><th>代码</th><th>名称</th><th>买入</th><th>卖出</th><th>已实现</th><th>剩余成本</th><th>笔数</th></tr></thead><tbody>")
				for _, line := range p.Ledger.ByCode {
					fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%.2f</td><td>%.2f</td><td>%s</td><td>%s</td><td>%d</td></tr>",
						html.EscapeString(line.Code), html.EscapeString(orDash(line.Name)),
						line.BuyAmount, line.SellAmount,
						html.EscapeString(moneyOrReason(line.RealizedPnL, line.Unknown)),
						html.EscapeString(moneyOrReason(line.RemainingCost, "")),
						line.TradeCount)
				}
				b.WriteString("</tbody></table>")
			}
			if p.Ledger != nil && len(p.Ledger.ByYear) > 0 {
				b.WriteString("<h4>已实现盈亏按年份</h4><table><thead><tr><th>年份</th><th>已实现盈亏</th><th>卖出/分红笔数</th><th>备注</th></tr></thead><tbody>")
				for _, y := range p.Ledger.ByYear {
					note := "—"
					if len(y.SkippedCodes) > 0 {
						note = "不含 " + html.EscapeString(strings.Join(y.SkippedCodes, "、"))
					}
					fmt.Fprintf(&b, "<tr><td>%s</td><td>%.2f</td><td>%d</td><td>%s</td></tr>",
						html.EscapeString(y.Year), y.RealizedPnL, y.RealizingCount, note)
				}
				b.WriteString("</tbody></table>")
			}
			// One month only restates the cumulative figure above.
			if len(p.MonthlyReturns) > 1 {
				b.WriteString("<h4>月度收益率</h4><table><tr><th>月份</th><th>收益率</th></tr>")
				for _, m := range p.MonthlyReturns {
					fmt.Fprintf(&b, "<tr><td>%s</td><td>%.2f%%</td></tr>", html.EscapeString(m.Month), m.ReturnPct)
				}
				b.WriteString("</table>")
			}
		}
		if hasSection(sections, domain.SectionIndustryMix) && p.IndustryMix != nil {
			mix := p.IndustryMix
			b.WriteString("<h3>持仓行业分布</h3>")
			// The denominator first: 40% of what. See the Markdown renderer.
			fmt.Fprintf(&b, "<p class=\"muted\">口径：占比的分母是全部持仓 %.2f（不含现金），其中已归类 %.2f</p>",
				mix.TotalAmount, mix.ClassifiedAmount)
			b.WriteString("<table><thead><tr><th>行业</th><th>金额</th><th>占比</th><th>主要来自</th></tr></thead><tbody>")
			for _, slice := range mix.Slices {
				fmt.Fprintf(&b, "<tr><td>%s</td><td>%.2f</td><td>%.1f%%</td><td>%s</td></tr>",
					html.EscapeString(slice.Industry), slice.Amount, slice.WeightPct,
					html.EscapeString(strings.Join(slice.ViaCodes, "、")))
			}
			b.WriteString("</tbody></table>")
			if len(mix.Uncategorized) > 0 {
				b.WriteString("<h4>无法归类的部分</h4><table><thead><tr><th>代码</th><th>名称</th><th>金额</th><th>原因</th></tr></thead><tbody>")
				for _, line := range mix.Uncategorized {
					fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%.2f</td><td>%s</td></tr>",
						html.EscapeString(line.Code), html.EscapeString(orDash(line.Name)),
						line.Amount, html.EscapeString(line.Reason))
				}
				b.WriteString("</tbody></table>")
			}
			if len(mix.Findings) > 0 || len(mix.Caveats) > 0 {
				b.WriteString("<ul>")
				for _, finding := range mix.Findings {
					fmt.Fprintf(&b, "<li class=\"sev\"><strong>%s</strong> %s</li>",
						html.EscapeString(finding.Title), html.EscapeString(finding.Detail))
				}
				for _, caveat := range mix.Caveats {
					fmt.Fprintf(&b, "<li class=\"muted\">%s</li>", html.EscapeString(caveat))
				}
				b.WriteString("</ul>")
			}
		}
		if hasSection(sections, domain.SectionPositionChanges) && p.PositionChanges != nil {
			changes := p.PositionChanges
			b.WriteString("<h3>持仓变动</h3>")
			if changes.FromDate == "" {
				fmt.Fprintf(&b, "<p class=\"muted\">%s</p>", html.EscapeString(noChangeWindowNote))
			} else {
				fmt.Fprintf(&b, "<p class=\"muted\">比较 %s 与 %s 两天的快照，另有 %d 个持仓没有变动</p>",
					html.EscapeString(changes.FromDate), html.EscapeString(changes.ToDate), changes.Unchanged)
				if len(changes.Changes) == 0 {
					b.WriteString("<p class=\"muted\">这段时间内持仓没有变动。</p>")
				} else {
					b.WriteString("<table><thead><tr><th>代码</th><th>名称</th><th>变动</th><th>份额</th><th>金额</th></tr></thead><tbody>")
					for _, change := range changes.Changes {
						fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%.2f → %.2f</td></tr>",
							html.EscapeString(change.Code), html.EscapeString(orDash(change.Name)),
							html.EscapeString(changeLabel(change)), html.EscapeString(changeShares(change)),
							change.BeforeAmount, change.AfterAmount)
					}
					b.WriteString("</tbody></table>")
					b.WriteString("<p class=\"muted\">判断依据是份额而不是金额：金额每天随行情变动，只看金额会把上涨读成加仓。</p>")
					if changes.Unattributed > 0 {
						fmt.Fprintf(&b, "<p class=\"muted\">其中 %d 行当时取不到价格，只能给出金额变化，不能断定是不是交易。</p>", changes.Unattributed)
					}
				}
			}
		}
		if hasSection(sections, domain.SectionAISummary) && p.AISummaryMD != "" {
			// AI summary is Markdown (may include GFM tables). Convert to safe HTML;
			// goldmark strips raw HTML/unsafe URLs by default, preventing injection.
			b.WriteString("<h3>AI 分析摘要</h3>")
			b.WriteString(renderMarkdownToHTML(p.AISummaryMD))
		}
		if hasSection(sections, domain.SectionAlerts) {
			b.WriteString("<h3>近期告警</h3>")
			if len(p.RecentEvents) == 0 {
				b.WriteString("<p class=\"muted\">无</p>")
			} else {
				b.WriteString("<ul>")
				for _, e := range p.RecentEvents {
					fmt.Fprintf(&b, "<li class=\"sev\">[%s] %s</li>", html.EscapeString(string(e.Severity)), html.EscapeString(e.Message))
				}
				b.WriteString("</ul>")
			}
		}
	}
	fmt.Fprintf(&b, "<hr><p class=\"muted\">%s</p>", html.EscapeString(Disclaimer))
	b.WriteString("</body></html>")
	return os.WriteFile(outPath, []byte(b.String()), 0o644)
}
