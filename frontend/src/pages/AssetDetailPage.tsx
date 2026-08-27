import type { ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from 'react-router-dom'
import { Line, LineChart, Tooltip, XAxis, YAxis } from 'recharts'
import { BellPlus, TrendingUp } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ErrorState, InlineEmpty, PageHeader } from '@/components/states'
import { VerdictTimeline } from '@/components/VerdictPanel'
import { Delta } from '@/components/Delta'
import { ChartFrame } from '@/components/ChartFrame'
import { useIsMobile } from '@/hooks/use-mobile'
import { AssetTradeList, DisclosureList, HeldInList, LedgerBookList } from '@/mobile/AssetLists'
import { StatRow } from '@/mobile/StatRow'
import { fetchAssetDetail, type AssetLedger } from '@/lib/ask-api'
import { TRADE_SIDE_LABEL } from '@/lib/trade-api'
import { formatMoney } from '@/lib/format-number'
import { formatDateTime } from '@/lib/format-date'
import { chartAxisProps, chartTooltipProps } from '@/lib/chart-theme'

const pct = (value: number, digits = 1) => `${value.toFixed(digits)}%`

/**
 * NavTrendCard plots the recent unit net value.
 *
 * Two points is not a trend, so a series that short renders nothing rather than
 * a line implying a direction it cannot support.
 */
function NavTrendCard({ points }: { points: { date: string; net_value: number }[] }) {
  if (points.length < 2) return null
  return (
    <ChartFrame
      title="近期净值走势"
      height={224}
      note="这是单位净值：分红当日会下跌，用它算区间收益会把一次分红读成一次亏损。收益口径请看上面的累计净值。"
    >
      <LineChart data={points}>
        <XAxis dataKey="date" {...chartAxisProps} />
        <YAxis domain={['auto', 'auto']} width={56} {...chartAxisProps} />
        <Tooltip {...chartTooltipProps} />
        <Line type="monotone" dataKey="net_value" name="单位净值" stroke="#2563eb" dot={false} strokeWidth={2} />
      </LineChart>
    </ChartFrame>
  )
}

/**
 * A titled block: a `Card` on a desktop, a labelled section on a phone.
 *
 * Every section of this page is a Card, and on a 390px screen a Card's 24px each
 * side plus the shell's 16px leaves ~310px — narrower than three of the four
 * tables it holds. The phone version drops the box so its lists can go full
 * bleed, and keeps the title as the section label.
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

/**
 * LedgerCard answers "did I make money on this" — previously reachable only one
 * portfolio at a time, inside a tab.
 *
 * A book that could not be amortized is named rather than folded into the total
 * as a zero, the same rule the ledger tab and the mailed report follow.
 */
function LedgerCard({ ledger }: { ledger?: AssetLedger }) {
  const isMobile = useIsMobile()
  return (
    <Section title="我在它上面赚到了多少">
        {!ledger ? (
          <InlineEmpty hint="还没有这个代码的交易流水。在组合详情的「交易流水」标签里录入买入/卖出，成本和已实现盈亏就会自己算出来。" />
        ) : (
          <>
            {isMobile ? (
              <div>
                <StatRow
                  label="已实现盈亏"
                  value={<Delta value={ledger.realized_pnl} />}
                  hints={ledger.unamortized_books?.length
                    ? [`不含 ${ledger.unamortized_books.join('、')}：这些账的成本摊销不出来`]
                    : []}
                />
                <StatRow
                  label="买入 / 卖出"
                  value={`${formatMoney(ledger.buy_amount)} / ${formatMoney(ledger.sell_amount)}`}
                  hints={ledger.dividend_amount > 0 ? [`另有分红 ${formatMoney(ledger.dividend_amount)}`] : []}
                />
                <StatRow
                  label="流水区间"
                  value={`${ledger.trade_count} 笔`}
                  hints={ledger.first_date ? [`${ledger.first_date} 起${ledger.last_date ? ` 至 ${ledger.last_date}` : ''}`] : []}
                />
              </div>
            ) : (
            <div className="grid gap-4 sm:grid-cols-3">
              <div>
                <p className="text-sm text-muted-foreground">已实现盈亏</p>
                <p className="mt-1 text-2xl font-bold tabular-nums">
                  <Delta value={ledger.realized_pnl} />
                </p>
                {ledger.unamortized_books?.length ? (
                  <p className="mt-1 text-xs text-muted-foreground">
                    不含 {ledger.unamortized_books.join('、')}：这些账的成本摊销不出来
                  </p>
                ) : null}
              </div>
              <div>
                <p className="text-sm text-muted-foreground">买入 / 卖出</p>
                <p className="mt-1 text-lg font-semibold tabular-nums">
                  {formatMoney(ledger.buy_amount)} / {formatMoney(ledger.sell_amount)}
                </p>
                {ledger.dividend_amount > 0 ? (
                  <p className="mt-1 text-xs text-muted-foreground">另有分红 {formatMoney(ledger.dividend_amount)}</p>
                ) : null}
              </div>
              <div>
                <p className="text-sm text-muted-foreground">流水区间</p>
                <p className="mt-1 text-sm tabular-nums">
                  共 {ledger.trade_count} 笔流水
                  {ledger.first_date ? `，${ledger.first_date} 起` : ''}
                  {ledger.last_date ? ` 至 ${ledger.last_date}` : ''}
                </p>
              </div>
            </div>
            )}

            {isMobile ? <div className="mt-3"><LedgerBookList books={ledger.books} /></div> : (
            <DataTable className="mt-4" minWidth={420}>
              <TableHeader>
                <TableRow className="text-left text-muted-foreground">
                  <TableHead className="font-medium">组合</TableHead>
                  <TableHead className="text-right font-medium">笔数</TableHead>
                  <TableHead className="text-right font-medium">买入</TableHead>
                  <TableHead className="text-right font-medium">卖出</TableHead>
                  <TableHead className="text-right font-medium">已实现</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {ledger.books.map((book) => (
                  <TableRow key={book.portfolio_id}>
                    <TableCell>
                      <Link className="underline underline-offset-2" to={`/portfolios/${book.portfolio_id}`}>
                        {book.portfolio_name}
                      </Link>
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{book.trade_count}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatMoney(book.buy_amount)}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatMoney(book.sell_amount)}</TableCell>
                    <TableCell className="text-right tabular-nums">
                      {book.realized_pnl == null ? (
                        <span className="text-muted-foreground" title={book.unknown}>
                          —
                        </span>
                      ) : (
                        <Delta value={book.realized_pnl} />
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </DataTable>
            )}
            {/* On a phone each reason sits on the row it explains — see
                mobile/AssetLists — so repeating them here would say it twice. */}
            {!isMobile && ledger.books
              .filter((book) => book.unknown)
              .map((book) => (
                <p key={book.portfolio_id} className="mt-2 text-xs text-muted-foreground">
                  {book.portfolio_name}：{book.unknown}
                </p>
              ))}
            {ledger.trades.length > 0 ? (
              <div className="mt-4">
                <p className="mb-1 text-sm text-muted-foreground">
                  最近的流水
                  {ledger.trades.length < ledger.trade_count
                    ? `（共 ${ledger.trade_count} 笔，这里只列最近 ${ledger.trades.length} 笔）`
                    : ''}
                </p>
                {isMobile ? <AssetTradeList trades={ledger.trades} /> : (
                <DataTable minWidth={420}>
                  <TableHeader>
                    <TableRow className="text-left text-muted-foreground">
                      <TableHead className="font-medium">日期</TableHead>
                      <TableHead className="font-medium">类型</TableHead>
                      <TableHead className="font-medium">组合</TableHead>
                      <TableHead className="text-right font-medium">金额</TableHead>
                      <TableHead className="text-right font-medium">份额</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {ledger.trades.map((row, index) => (
                      <TableRow key={`${row.trade_date}-${row.portfolio_id}-${index}`}>
                        <TableCell className="tabular-nums">{row.trade_date}</TableCell>
                        <TableCell>{TRADE_SIDE_LABEL[row.side]}</TableCell>
                        <TableCell className="text-muted-foreground">{row.portfolio_name}</TableCell>
                        <TableCell className="text-right tabular-nums">{formatMoney(row.amount)}</TableCell>
                        {/* An em dash, not 0: a share count of 0 would drive the
                            cost amortization the numbers above come from. */}
                        <TableCell className="text-right tabular-nums">
                          {row.shares == null ? <span className="text-muted-foreground">—</span> : row.shares}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </DataTable>
                )}
              </div>
            ) : null}
            <p className="mt-2 text-xs text-muted-foreground">
              每本账各自摊销成本后再相加。把各账的流水按代码合在一起算，会用一本账的买入去冲抵另一本账的卖出，得到的数字和「交易流水」标签里的对不上。
            </p>
          </>
        )}
    </Section>
  )
}

/**
 * AssetDetailPage gathers what the app already knew about one code but kept on
 * four different pages: the net value on the analysis view, the position in a
 * portfolio table, the judgements inside a run, the news in a feed.
 *
 * Every section is independent. One upstream being down leaves a gap, not a
 * blank page.
 */
export function AssetDetailPage() {
  const isMobile = useIsMobile()
  const { code } = useParams()
  const query = useQuery({
    queryKey: ['asset-detail', code],
    queryFn: () => fetchAssetDetail(code!),
    enabled: !!code,
    staleTime: 5 * 60 * 1000,
  })

  if (query.isLoading) {
    return (
      <div className="space-y-4" role="status" aria-label="正在加载标的详情">
        <Skeleton label="" className="h-24 w-full" />
        <Skeleton label="" className="h-64 w-full" />
      </div>
    )
  }
  if (query.isError) {
    return <ErrorState hint="未能取到该标的的信息" error={query.error} onRetry={() => query.refetch()} />
  }

  const detail = query.data!
  const trend = detail.quote?.net_value_trend ?? []
  // An alert rule belongs to a portfolio, so the shortcut targets the book with
  // the most money in this code — the one a stop-loss on it is really about.
  const biggestHolding = detail.held_in.reduce<(typeof detail.held_in)[number] | null>(
    (best, held) => (best === null || held.amount > best.amount ? held : best),
    null,
  )

  return (
    <div className="space-y-4">
      {/* Only a listed share has a board to name; a fund or an ETF genuinely has
          none, and an empty "所属行业：" would read as a lookup that failed. */}
      {/* The page gathers everything known about the code and offered nothing to
          do with it: every next step meant navigating away and re-finding the
          code. An alert needs a portfolio, so it is offered only for a code that
          is actually held — the biggest position, which is the book a stop-loss
          on it would be about. */}
      <PageHeader
        title={detail.name || detail.code}
        subtitle={detail.industry ? `${detail.code} · 所属行业 ${detail.industry}` : detail.code}
        actions={
          <>
            <Button asChild variant="outline">
              <Link to={`/quick-analyze?code=${encodeURIComponent(detail.code)}`}>
                <TrendingUp className="h-4 w-4" /> 快速分析
              </Link>
            </Button>
            {biggestHolding ? (
              <Button asChild variant="outline">
                <Link
                  to={`/alerts/new?${new URLSearchParams({
                    portfolio_id: biggestHolding.portfolio_id,
                    code: detail.code,
                    name: detail.name || detail.code,
                    metric: 'holding_gain_pct',
                    comparator: 'lt',
                    threshold: '-10',
                  })}`}
                >
                  <BellPlus className="h-4 w-4" /> 设置止损
                </Link>
              </Button>
            ) : null}
          </>
        }
      />

      <Section title="行情">
          {detail.quote ? isMobile ? (
            <div>
              <StatRow
                label="单位净值"
                value={detail.quote.net_value || '—'}
                hints={detail.quote.date ? [`截至 ${detail.quote.date}`] : []}
              />
              <StatRow
                label="累计净值"
                value={detail.quote.accumulated_net_value || '—'}
                hints={['含分红再投，收益按这个口径算']}
              />
              <StatRow
                label="当日涨跌"
                value={detail.quote.today_change_pct == null
                  ? <span className="text-muted-foreground">—</span>
                  : <Delta value={detail.quote.today_change_pct} percent />}
              />
            </div>
          ) : (
            <div className="grid gap-4 sm:grid-cols-3">
              <div>
                <p className="text-sm text-muted-foreground">单位净值</p>
                <p className="mt-1 text-2xl font-bold tabular-nums">{detail.quote.net_value || '—'}</p>
                {detail.quote.date ? (
                  <p className="mt-1 text-xs text-muted-foreground">截至 {detail.quote.date}</p>
                ) : null}
              </div>
              <div>
                <p className="text-sm text-muted-foreground">累计净值</p>
                <p className="mt-1 text-2xl font-bold tabular-nums">
                  {detail.quote.accumulated_net_value || '—'}
                </p>
                <p className="mt-1 text-xs text-muted-foreground">含分红再投，收益按这个口径算</p>
              </div>
              <div>
                <p className="text-sm text-muted-foreground">当日涨跌</p>
                <p className="mt-1 text-2xl font-bold tabular-nums">
                  {detail.quote.today_change_pct == null ? (
                    <span className="text-muted-foreground">—</span>
                  ) : (
                    <Delta value={detail.quote.today_change_pct} percent />
                  )}
                </p>
              </div>
            </div>
          ) : (
            <InlineEmpty
              hint={
                detail.quote_error
                  ? `这次没能取到行情：${detail.quote_error}。下面的持仓与判断不受影响。`
                  : '这次没能取到行情。下面的持仓与判断不受影响。'
              }
            />
          )}
      </Section>

      <NavTrendCard points={trend} />

      <Section title="我在哪里持有它">
          {detail.held_in.length === 0 ? (
            <InlineEmpty
              hint={
                (detail.archived_books ?? 0) > 0
                  ? `在用的组合里都没有这只标的，但已归档的 ${detail.archived_books} 本里还记着 ${formatMoney(detail.archived_amount ?? 0)}。下面的流水仍然包含那些交易。`
                  : '任何组合里都没有这只标的。可以把它加入观察名单，或在编辑组合时录入。'
              }
            />
          ) : (
            <>
              {isMobile ? <HeldInList held={detail.held_in} /> : (
              <DataTable minWidth={360}>
                <TableHeader>
                  <TableRow className="text-left text-muted-foreground">
                    <TableHead className="font-medium">组合</TableHead>
                    <TableHead className="text-right font-medium">金额</TableHead>
                    <TableHead className="text-right font-medium">占该组合</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {detail.held_in.map((held) => (
                    <TableRow key={held.portfolio_id}>
                      <TableCell>
                        <Link className="underline underline-offset-2" to={`/portfolios/${held.portfolio_id}`}>
                          {held.portfolio_name}
                        </Link>
                      </TableCell>
                      <TableCell className="text-right tabular-nums">{formatMoney(held.amount)}</TableCell>
                      <TableCell className="text-right tabular-nums">{pct(held.weight_pct)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </DataTable>
              )}
              <p className="mt-2 text-sm text-muted-foreground">
                合计持有 <span className="font-medium tabular-nums text-foreground">{formatMoney(detail.total_amount)}</span>。
                占比是各组合内部的比例——同样一笔钱在小组合里是重仓，在大组合里可能微不足道。
                {/* Named rather than merely dropped: someone who remembers holding
                    more of this is owed an account of where the rest went. */}
                {(detail.archived_books ?? 0) > 0 && (
                  <>
                    {' '}另有 {formatMoney(detail.archived_amount ?? 0)} 在已归档的 {detail.archived_books} 本账里，未计入合计。
                  </>
                )}
              </p>
            </>
          )}
      </Section>

      <LedgerCard ledger={detail.ledger} />

      <Section title="它自己重仓了什么">
          {!detail.disclosure ? (
            <InlineEmpty hint="没有取到这只基金的十大重仓披露：可能是场内标的、也可能上游暂时不可用。" />
          ) : (
            <>
              {isMobile ? <DisclosureList holdings={detail.disclosure.holdings} /> : (
              <DataTable minWidth={320}>
                <TableHeader>
                  <TableRow className="text-left text-muted-foreground">
                    <TableHead className="font-medium">代码</TableHead>
                    <TableHead className="font-medium">名称</TableHead>
                    <TableHead className="text-right font-medium">占净值</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {detail.disclosure.holdings.map((line) => (
                    <TableRow key={line.stock_code}>
                      <TableCell className="font-medium tabular-nums">{line.stock_code}</TableCell>
                      <TableCell>{line.stock_name}</TableCell>
                      <TableCell className="text-right tabular-nums">{pct(line.weight_pct, 2)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </DataTable>
              )}
              <p className="mt-2 text-xs text-muted-foreground">
                截至 {detail.disclosure.report_date} 的十大重仓，合计占净值{' '}
                {pct(detail.disclosure.holdings.reduce((sum, line) => sum + line.weight_pct, 0))}。
                基金按季度披露，这之后的调仓看不到。
              </p>
            </>
          )}
      </Section>

      <Section title="历史 AI 判断">
        <VerdictTimeline verdicts={detail.verdicts} score={detail.verdict_score} />
      </Section>

      <Section title="相关资讯">
          {detail.news.length === 0 ? (
            <InlineEmpty hint="最近抓到的资讯里没有提到它。资讯只保留最近 7 天，且按名称匹配。" />
          ) : (
            <ul className="space-y-2">
              {detail.news.map((item) => (
                <li key={item.id} className="border-t border-border pt-2 first:border-t-0 first:pt-0">
                  <a
                    className="text-sm underline underline-offset-2"
                    href={item.url}
                    target="_blank"
                    rel="noreferrer"
                  >
                    {item.title}
                  </a>
                  <p className="mt-0.5 text-xs text-muted-foreground">
                    {item.source} · {formatDateTime(item.published_at)}
                  </p>
                </li>
              ))}
            </ul>
          )}
      </Section>
    </div>
  )
}
