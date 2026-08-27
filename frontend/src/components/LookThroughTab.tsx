import type { ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from 'recharts'
import { AlertTriangle, Info } from 'lucide-react'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { EmptyState, ErrorState, InlineEmpty } from '@/components/states'
import { IndustryMixCard } from '@/components/IndustryMixCard'
import { chartTooltipProps } from '@/lib/chart-theme'
import { fetchLookThrough, type LookThroughResult, type XRayFinding } from '@/lib/look-through-api'
import { formatMoney } from '@/lib/format-number'
import { useIsMobile } from '@/hooks/use-mobile'
import { MobileChart } from '@/mobile/MobileChart'
import { OverlapList, StockExposureList, UncoveredList } from '@/mobile/LookThroughLists'

const COLORS = ['#2563eb', '#059669', '#d97706', '#dc2626', '#7c3aed', '#0891b2', '#db2777', '#65a30d']

// How many resolved names the chart and table show before collapsing the rest.
// A twenty-fund portfolio resolves to well over a hundred stocks, and the tail
// of them are fractions of a percent each.
const TOP_STOCKS = 15

const pct = (value: number, digits = 1) => `${value.toFixed(digits)}%`

/**
 * CoverageBanner is deliberately the first thing on the page.
 *
 * Every number below it is computed from the disclosed top ten only. Read
 * without the coverage figure, a "9% in 贵州茅台" reads as the whole truth when
 * it is 9% of the part that can be seen.
 */
function CoverageBanner({ result }: { result: LookThroughResult }) {
  const uncoveredAmount = result.uncovered_funds.reduce((sum, fund) => sum + fund.amount, 0)
  return (
    <div className="rounded-lg border border-border bg-muted/40 p-4 text-sm">
      <p className="font-medium text-foreground">
        本次穿透基于各基金已披露的十大重仓
        {result.oldest_report_date ? `（最早报告期 ${result.oldest_report_date}）` : null}
      </p>
      <ul className="mt-2 space-y-1 text-muted-foreground">
        <li>
          已穿透 {formatMoney(result.covered_amount)} / 共 {formatMoney(result.total_amount)}，
          其中十大重仓合计覆盖对应基金净值的 <span className="tabular-nums font-medium text-foreground">{pct(result.weighted_coverage_pct)}</span>
        </li>
        {uncoveredAmount > 0 ? (
          <li>
            {formatMoney(uncoveredAmount)} 未能穿透（见下方列表），这部分持有什么在这里看不到
          </li>
        ) : null}
        <li>基金按季度披露，报告期之后的调仓不在其中</li>
      </ul>
    </div>
  )
}

function FindingRow({ finding }: { finding: XRayFinding }) {
  const warning = finding.severity === 'warning'
  const Icon = warning ? AlertTriangle : Info
  return (
    <li className="flex gap-3 border-t border-border py-3 first:border-t-0 first:pt-0">
      <Icon
        className={warning ? 'mt-0.5 h-4 w-4 shrink-0 text-(--down)' : 'mt-0.5 h-4 w-4 shrink-0 text-muted-foreground'}
        aria-hidden
      />
      <div>
        <p className="font-medium text-foreground">{finding.title}</p>
        <p className="mt-0.5 text-sm text-muted-foreground">{finding.detail}</p>
      </div>
    </li>
  )
}

/**
 * A titled block: a `Card` on a desktop, a labelled section on a phone.
 *
 * Same reason as the asset page's: a Card's 24px each side plus the shell's 16px
 * leaves a 390px screen ~310px, which is narrower than every table this tab
 * holds, and a full-bleed list cannot live inside a box.
 */
function Section({ title, children }: { title: string; children: ReactNode }) {
  const isMobile = useIsMobile()
  if (isMobile) {
    return (
      <section className="space-y-1.5">
        <h2 className="text-xs font-medium text-muted-foreground">{title}</h2>
        {children}
      </section>
    )
  }
  return (
    <Card>
      <CardHeader><CardTitle>{title}</CardTitle></CardHeader>
      <CardContent>{children}</CardContent>
    </Card>
  )
}

export function LookThroughTab({ portfolioId }: { portfolioId: string }) {
  const isMobile = useIsMobile()
  const query = useQuery({
    queryKey: ['look-through', portfolioId],
    queryFn: () => fetchLookThrough(portfolioId),
    // Quarterly data behind a week-long server cache: refetching on every tab
    // focus buys nothing and costs a request.
    staleTime: 30 * 60 * 1000,
  })

  if (query.isLoading) {
    return (
      <div className="space-y-4" role="status" aria-label="正在穿透基金持仓">
        <Skeleton label="" className="h-24 w-full" />
        <Skeleton label="" className="h-64 w-full" />
      </div>
    )
  }
  if (query.isError) {
    return <ErrorState hint="未能取到基金持仓穿透结果" error={query.error} onRetry={() => query.refetch()} />
  }

  const result = query.data!
  const hasEvidence = result.covered_amount > 0 && result.stocks.length > 0

  if (!hasEvidence) {
    return (
      <div className="space-y-4">
        <EmptyState
          title="本次没有可用的穿透数据"
          hint="组合里的基金都没有返回可用的十大重仓披露。下方列出了每只基金的具体原因。"
        />
        {/* Still worth rendering: a book of directly held shares has no fund
            disclosure to see through, but its industries are known outright. */}
        <IndustryMixCard portfolioId={portfolioId} />
        <UncoveredCard result={result} />
      </div>
    )
  }

  const topStocks = result.stocks.slice(0, TOP_STOCKS)
  const chartData = topStocks.map((stock) => ({
    name: stock.stock_name || stock.stock_code,
    value: stock.amount,
  }))
  const tailCount = result.stocks.length - topStocks.length

  return (
    <div className="space-y-4">
      <CoverageBanner result={result} />

      <IndustryMixCard portfolioId={portfolioId} />

      <Section title="组合体检">
          {result.findings.length === 0 ? (
            <InlineEmpty hint="没有触发任何体检规则：穿透后没有出现单一个股过重、基金高度重叠或披露过期的情况。" />
          ) : (
            <ul>
              {result.findings.map((finding) => (
                <FindingRow key={`${finding.rule}-${finding.title}`} finding={finding} />
              ))}
            </ul>
          )}
      </Section>

      <Section title="穿透后的个股暴露">
          {isMobile ? (
            <div className="space-y-2">
              {/* The donut keeps its place above the rows; each row carries the
                  colour of its own slice, which is what ties the two together
                  once they are stacked instead of side by side. */}
              <MobileChart title="按金额分布" height={200}>
                <PieChart>
                  <Pie data={chartData} cx="50%" cy="50%" innerRadius={46} outerRadius={78} paddingAngle={3} dataKey="value">
                    {chartData.map((entry, index) => (
                      <Cell key={entry.name} fill={COLORS[index % COLORS.length]} />
                    ))}
                  </Pie>
                  <Tooltip {...chartTooltipProps} formatter={(v) => formatMoney(Number(v))} />
                </PieChart>
              </MobileChart>
              <StockExposureList stocks={topStocks} colorOf={(i) => COLORS[i % COLORS.length]} />
              {tailCount > 0 ? (
                <p className="text-xs text-muted-foreground">另有 {tailCount} 只权重更小的个股未列出。</p>
              ) : null}
            </div>
          ) : (
          <div className="grid gap-5 md:grid-cols-[minmax(0,260px)_minmax(0,1fr)]">
            <div className="h-56">
              <ResponsiveContainer width="100%" height="100%">
                <PieChart>
                  <Pie data={chartData} cx="50%" cy="50%" innerRadius={46} outerRadius={78} paddingAngle={3} dataKey="value">
                    {chartData.map((entry, index) => (
                      <Cell key={entry.name} fill={COLORS[index % COLORS.length]} />
                    ))}
                  </Pie>
                  <Tooltip {...chartTooltipProps} formatter={(v) => formatMoney(Number(v))} />
                </PieChart>
              </ResponsiveContainer>
            </div>
            <div className="overflow-x-auto">
              <DataTable minWidth={420}>
                <TableHeader>
                  <TableRow className="text-left text-muted-foreground">
                    <TableHead className="font-medium">代码</TableHead>
                    <TableHead className="font-medium">名称</TableHead>
                    <TableHead className="text-right font-medium">占组合</TableHead>
                    <TableHead className="text-right font-medium">金额</TableHead>
                    <TableHead className="font-medium">经由</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {topStocks.map((stock) => (
                    <TableRow key={stock.stock_code}>
                      <TableCell className="font-medium tabular-nums">{stock.stock_code}</TableCell>
                      <TableCell>{stock.stock_name || '—'}</TableCell>
                      <TableCell className="text-right tabular-nums">{pct(stock.weight_pct, 2)}</TableCell>
                      <TableCell className="text-right tabular-nums text-muted-foreground">{formatMoney(stock.amount)}</TableCell>
                      <TableCell className="text-xs text-muted-foreground">{stock.via_funds.join('、')}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </DataTable>
              {tailCount > 0 ? (
                <p className="mt-2 text-xs text-muted-foreground">另有 {tailCount} 只权重更小的个股未列出。</p>
              ) : null}
            </div>
          </div>
          )}
      </Section>

      <Section title="基金之间的重叠">
          {result.overlaps.length === 0 ? (
            <InlineEmpty hint="已穿透的基金之间没有共同的重仓股，至少在各自披露的十大里没有。" />
          ) : isMobile ? (
            <div className="space-y-2">
              <OverlapList overlaps={result.overlaps} />
              <p className="text-xs text-muted-foreground">
                重叠 = 每只共同持股在两边占比中较小的那个，累加而成。它的含义是「这两只基金有百分之几就是同一个仓位」，
                只算已披露的十大重仓，真实重叠只会更高。
              </p>
            </div>
          ) : (
            <div className="overflow-x-auto">
              <DataTable minWidth={520}>
                <TableHeader>
                  <TableRow className="text-left text-muted-foreground">
                    <TableHead className="font-medium">基金 A</TableHead>
                    <TableHead className="font-medium">基金 B</TableHead>
                    <TableHead className="text-right font-medium">重叠</TableHead>
                    <TableHead className="font-medium">共同重仓</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {result.overlaps.map((overlap) => (
                    <TableRow key={`${overlap.fund_a}-${overlap.fund_b}`}>
                      <TableCell className="font-medium tabular-nums">
                        <Link className="underline underline-offset-2" to={`/assets/${overlap.fund_a}`}>{overlap.fund_a}</Link>
                      </TableCell>
                      <TableCell className="font-medium tabular-nums">
                        <Link className="underline underline-offset-2" to={`/assets/${overlap.fund_b}`}>{overlap.fund_b}</Link>
                      </TableCell>
                      <TableCell className="text-right tabular-nums">{pct(overlap.overlap_pct)}</TableCell>
                      <TableCell className="text-xs text-muted-foreground">{overlap.shared_stocks.join('、')}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </DataTable>
              <p className="mt-2 text-xs text-muted-foreground">
                重叠 = 每只共同持股在两边占比中较小的那个，累加而成。它的含义是「这两只基金有百分之几就是同一个仓位」，
                只算已披露的十大重仓，真实重叠只会更高。
              </p>
            </div>
          )}
      </Section>

      <UncoveredCard result={result} />
    </div>
  )
}

function UncoveredCard({ result }: { result: LookThroughResult }) {
  const isMobile = useIsMobile()
  if (result.uncovered_funds.length === 0) return null
  return (
    <Section title="未能穿透的持仓">
        {isMobile ? <UncoveredList funds={result.uncovered_funds} /> : (
        <DataTable minWidth={420}>
          <TableHeader>
            <TableRow className="text-left text-muted-foreground">
              <TableHead className="font-medium">代码</TableHead>
              <TableHead className="font-medium">名称</TableHead>
              <TableHead className="text-right font-medium">金额</TableHead>
              <TableHead className="font-medium">原因</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {result.uncovered_funds.map((fund) => (
              <TableRow key={fund.code}>
                <TableCell className="font-medium tabular-nums">{fund.code}</TableCell>
                <TableCell>{fund.name?.trim() ? fund.name : '—'}</TableCell>
                <TableCell className="text-right tabular-nums">{formatMoney(fund.amount)}</TableCell>
                <TableCell className="text-xs text-muted-foreground">{fund.reason}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </DataTable>
        )}
        <p className="mt-2 text-xs text-muted-foreground">
          这些持仓没有参与上面任何一个数字的计算——它们不是「没有风险」，只是看不到。
        </p>
    </Section>
  )
}
