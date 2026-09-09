import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { Archive, BellPlus, MoreHorizontal, Trash2, TrendingDown } from 'lucide-react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Section } from '@/components/Section'
import { useIsMobile } from '@/hooks/use-mobile'
import { HoldingList } from '@/mobile/HoldingList'
import { RunHistoryList } from '@/mobile/RunHistoryList'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useConfirm } from '@/components/ui/dialog'
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/components/ui/tabs'
import { LookThroughTab } from '@/components/LookThroughTab'
import { Skeleton } from '@/components/ui/skeleton'
import { DataTable, TableBody, TableCell, TableFooter, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { PageHeader, ErrorState, EmptyState } from '@/components/states'
import { Delta } from '@/components/Delta'
import { RecommendationTab } from '@/components/RecommendationTab'
import { TradesTab } from '@/components/TradesTab'
import { MarkToMarketPanel } from '@/components/MarkToMarketPanel'
import { RebalancePanel } from '@/components/RebalancePanel'
import { PositionChangesCard } from '@/components/PositionChangesCard'
import { createPortfolio, deletePortfolio, deleteRun, getPortfolio, listRuns, portfolioExportUrl, setPortfolioArchived } from '@/lib/portfolio-api'
import { listRealizedByPortfolio, listTrades } from '@/lib/trade-api'
import { getPerformance } from '@/lib/performance-api'
import { listAlerts, METRIC_LABELS } from '@/lib/alert-api'
import { concentration } from '@/lib/concentration'
import { listRelevantNews } from '@/lib/news-api'
import { holdingDayPnL } from '@/lib/day-pnl'
import { runStatusClass, runStatusLabel, triggerLabel } from '@/lib/run-labels'
import { useQuotesByCode } from '@/lib/use-quotes'
import { todayChangePct } from '@/lib/quote-display'
import type { AssetQuote } from '@/types'
import { formatDateTime } from '@/lib/format-date'
import { formatAmount, formatMoney } from '@/lib/format-number'
import { getApiErrorMessage } from '@/lib/api'
import { openDownload } from '@/lib/auth-token'
import { useDismissOnEscape } from '@/mobile/dismissable-layer'

const TABS = ['overview', 'look-through', 'trades', 'recommendations', 'performance', 'alerts', 'history'] as const
type TabKey = (typeof TABS)[number]
const TAB_LABEL: Record<TabKey, string> = { overview: '概览/持仓', 'look-through': '穿透', trades: '交易流水', recommendations: '调仓建议', performance: '绩效', alerts: '告警', history: '历史' }

// The broad-market index, matching what the reports use. The full 绩效 page is
// where a different one gets picked; this summary does not need a selector.
const DEFAULT_BENCHMARK = 'sh000300'

// The month key is already the Shanghai calendar month; parsing it as a Date
// would re-apply the browser's zone.
function formatMonthKey(key: string): string {
  const [year, month] = key.split('-')
  return month ? `${year}年${Number(month)}月` : key
}

export function HoldingsTab({ holdings, quoteByCode, cash, portfolioId }: {
  holdings: { code: string; name?: string; amount: number; cost_amount?: number; holding_gain?: number }[]
  quoteByCode?: Map<string, AssetQuote>
  cash?: number
  /** Enables the per-row "set an alert" shortcut, which needs a rule owner. */
  portfolioId?: string
}) {
  const [sort, setSort] = useState<{ key: 'amount' | 'gain'; dir: 'desc' | 'asc' } | null>(null)
  const [filter, setFilter] = useState('')
  const isMobile = useIsMobile()
  if (holdings.length === 0) return <EmptyState title="暂无持仓" hint="编辑组合以添加持仓" />
  // One row per position on a phone; the eight-column table below is the
  // desktop's. See mobile/HoldingList for which four fields a row keeps and why
  // the other four are a tap away instead.
  if (isMobile) return <HoldingList holdings={holdings} quoteByCode={quoteByCode} cash={cash} />
  const total = holdings.reduce((sum, h) => sum + h.amount, 0)
  // Cumulative return from the user-entered/imported cost basis (optional). Only
  // shown when at least one holding carries cost data, to avoid an all-dash row.
  const hasCost = holdings.some((h) => h.cost_amount != null && h.cost_amount > 0)
  const totalCost = holdings.reduce((sum, h) => sum + (h.cost_amount ?? 0), 0)
  const totalGain = holdings.reduce((sum, h) => sum + (h.holding_gain ?? 0), 0)
  // cost_amount and holding_gain are independent optional fields, so a book
  // where only some rows carry cost is normal. The blended return has to pair
  // each gain with its own cost — otherwise a cost-less row's gain inflates it.
  const costedGain = holdings.reduce(
    (sum, h) => (h.cost_amount != null && h.cost_amount > 0 ? sum + (h.holding_gain ?? 0) : sum),
    0,
  )
  const weight = (amount: number) => (total > 0 ? `${((amount / total) * 100).toFixed(1)}%` : '—')
  // Estimated day P&L: the holding's invested amount moved by the quote's day
  // change %. Null when no quote is available (e.g. an A-share without token).
  // Same source as the amount below. deriveChangePct (via toQuoteDisplay)
  // prefers pct_chg, which for a fund is the previous session's NAV move, so
  // pairing it with an intraday-estimate amount can put opposite signs in one
  // cell.
  const dayPct = (h: { code: string }): number | null => {
    const quote = quoteByCode?.get(h.code)
    return quote ? todayChangePct(quote) : null
  }
  const dayPnL = (h: { code: string; amount: number }): number | null =>
    holdingDayPnL(h.amount, quoteByCode?.get(h.code))
  // Gate on "some holding produced a day P&L", not "quotes arrived": an
  // all-funds book before the intraday estimate lands has quotes for every
  // code and a day P&L for none, and a confident 0 there reads as "flat today".
  const showDay = !!quoteByCode && quoteByCode.size > 0
  const hasDayPnL = holdings.some((h) => holdingDayPnL(h.amount, quoteByCode?.get(h.code)) != null)
  const totalDay = holdings.reduce((sum, h) => sum + (dayPnL(h) ?? 0), 0)
  // Concentration only says something useful once there is more than one
  // position — a single holding is trivially 100%.
  const conc = holdings.length >= 2 ? concentration(holdings) : null
  const sortValue = (h: (typeof holdings)[number]) => (sort?.key === 'gain' ? (h.holding_gain ?? 0) : h.amount)
  // A filter narrows what you look at; the totals below still describe the
  // whole book, which is why they are computed from `holdings` above.
  const needle = filter.trim().toLowerCase()
  const visible = needle
    ? holdings.filter((h) => h.code.toLowerCase().includes(needle) || (h.name ?? '').toLowerCase().includes(needle))
    : holdings
  const rows = sort
    ? [...visible].sort((a, b) => (sort.dir === 'desc' ? sortValue(b) - sortValue(a) : sortValue(a) - sortValue(b)))
    : visible
  // Below ~8 positions the eye is faster than a filter box.
  const showFilter = holdings.length >= 8
  // desc -> asc -> off, per column.
  const cycleSort = (key: 'amount' | 'gain') =>
    setSort((s) => (s?.key !== key ? { key, dir: 'desc' } : s.dir === 'desc' ? { key, dir: 'asc' } : null))
  const sortArrow = (key: 'amount' | 'gain') => (sort?.key !== key ? '' : sort.dir === 'desc' ? ' ↓' : ' ↑')
  // Return on the holding's own cost basis, e.g. +50.0% — the number that says
  // whether a position is pulling its weight, which the total alone hides.
  const alertLink = (h: { code: string; name?: string }) =>
    `/alerts/new?${new URLSearchParams({ portfolio_id: portfolioId ?? '', code: h.code, name: h.name?.trim() || h.code })}`
  // A stop-loss is the rule people actually want off a holdings row, and it is
  // the one the generic link cannot express without picking the metric,
  // direction and sign by hand. -10% is a starting point, editable on the form.
  const stopLossLink = (h: { code: string; name?: string }) =>
    `/alerts/new?${new URLSearchParams({
      portfolio_id: portfolioId ?? '',
      code: h.code,
      name: h.name?.trim() || h.code,
      metric: 'holding_gain_pct',
      comparator: 'lt',
      threshold: '-10',
    })}`
  const gainPct = (h: { cost_amount?: number; holding_gain?: number }) =>
    h.cost_amount != null && h.cost_amount > 0 && h.holding_gain != null
      ? (h.holding_gain / h.cost_amount) * 100
      : null
  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between gap-2">
        <CardTitle>持仓 ({holdings.length})</CardTitle>
        {showFilter && (
          <input
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder="筛选代码或名称"
            aria-label="筛选持仓"
            autoCapitalize="characters"
            autoCorrect="off"
            spellCheck={false}
            className="h-8 w-44 rounded-md border border-input bg-background px-2 text-sm max-md:h-11 max-md:w-full max-md:text-base"
          />
        )}
      </CardHeader>
      <CardContent>
        <DataTable minWidth={720}>
          <TableHeader><TableRow className="text-left text-muted-foreground"><TableHead>代码</TableHead><TableHead>名称</TableHead><TableHead className="text-right tabular-nums"><button type="button" onClick={() => cycleSort('amount')} className="inline-flex items-center hover:text-foreground">金额{sortArrow('amount')}</button></TableHead><TableHead className="text-right tabular-nums">占比</TableHead>{hasCost && <TableHead className="text-right tabular-nums"><button type="button" onClick={() => cycleSort('gain')} className="inline-flex items-center hover:text-foreground">持有收益{sortArrow('gain')}</button></TableHead>}{hasCost && <TableHead className="text-right tabular-nums">收益率</TableHead>}{showDay && <TableHead className="text-right tabular-nums">今日</TableHead>}{portfolioId && <TableHead className="w-8"><span className="sr-only">操作</span></TableHead>}</TableRow></TableHeader>
          <TableBody>
            {rows.map((h) => {
              const pnl = dayPnL(h)
              const pct = dayPct(h)
              return (
                <TableRow key={h.code}><TableCell className="font-medium"><Link to={`/assets/${h.code}`} className="underline underline-offset-2">{h.code}</Link></TableCell><TableCell>{h.name?.trim() ? h.name : '—'}</TableCell><TableCell className="text-right tabular-nums">{formatAmount(h.amount)}</TableCell><TableCell className="text-right tabular-nums text-muted-foreground">{weight(h.amount)}</TableCell>{hasCost && <TableCell className="text-right tabular-nums">{h.holding_gain == null ? <span className="text-muted-foreground">—</span> : <Delta value={h.holding_gain} digits={0} />}</TableCell>}{hasCost && <TableCell className="text-right tabular-nums">{gainPct(h) == null ? <span className="text-muted-foreground">—</span> : <Delta value={gainPct(h)!} percent digits={1} />}</TableCell>}{showDay && <TableCell className="text-right tabular-nums">{pnl == null ? <span className="text-muted-foreground">—</span> : <span className="flex items-center justify-end gap-2"><Delta value={pnl} digits={0} />{pct != null ? <Delta value={pct} percent className="text-xs" /> : null}</span>}</TableCell>}{portfolioId && <TableCell className="text-right"><span className="inline-flex items-center justify-end gap-2"><Link to={stopLossLink(h)} aria-label={`为 ${h.code} 设置止损`} title="设置止损（持有收益率跌破阈值）" className="inline-flex text-muted-foreground hover:text-foreground"><TrendingDown className="h-4 w-4" /></Link><Link to={alertLink(h)} aria-label={`为 ${h.code} 设置告警`} title="设置告警" className="inline-flex text-muted-foreground hover:text-foreground"><BellPlus className="h-4 w-4" /></Link></span></TableCell>}</TableRow>
              )
            })}
          </TableBody>
          <TableFooter>
            <TableRow className="font-medium"><TableCell colSpan={2}>总额</TableCell><TableCell className="text-right tabular-nums">{formatAmount(total)}</TableCell><TableCell className="text-right tabular-nums text-muted-foreground">{total > 0 ? '100.0%' : '—'}</TableCell>{hasCost && <TableCell className="text-right tabular-nums"><Delta value={totalGain} digits={0} /></TableCell>}{hasCost && <TableCell className="text-right tabular-nums">{totalCost > 0 ? <Delta value={(costedGain / totalCost) * 100} percent digits={1} /> : <span className="text-muted-foreground">—</span>}</TableCell>}{showDay && <TableCell className="text-right tabular-nums">{hasDayPnL ? <Delta value={totalDay} digits={0} /> : <span className="text-muted-foreground">—</span>}</TableCell>}{portfolioId && <TableCell />}</TableRow>
          </TableFooter>
        </DataTable>
        {needle && rows.length === 0 && (
          <p className="py-3 text-center text-sm text-muted-foreground">没有匹配的持仓。</p>
        )}
        {conc ? (
          <p className="mt-1 text-sm text-muted-foreground">
            {`集中度 最大持仓 ${conc.top.code} ${conc.top.weight.toFixed(1)}% · 前三大 ${conc.topThreeWeight.toFixed(1)}% · 有效持仓数 ${conc.effectiveCount.toFixed(1)}`}
            {conc.level === 'high' ? <span className="ml-2 text-destructive">集中度偏高</span> : null}
          </p>
        ) : null}
        {cash != null ? (
          <p className="mt-1 text-sm text-muted-foreground">
            现金 {formatMoney(cash)} · 含现金总资产 {formatMoney(total + cash)}
            {total + cash > 0 ? ` · 现金占比 ${((cash / (total + cash)) * 100).toFixed(1)}%` : ''}
          </p>
        ) : null}
      </CardContent>
    </Card>
  )
}

/**
 * BookPnLCard is this book's banked and paper profit, added up.
 *
 * The list page shows both on every card and the detail page showed neither: the
 * paper half was a column total in the table, and the banked half was one tab
 * over. It shares the query key the list page uses, so arriving here from there
 * costs no request.
 *
 * Each figure is withheld by the server where it is unknown, and an em dash is
 * kept rather than a 0 — see listRealizedByPortfolio.
 */
function BookPnLCard({ portfolioId }: { portfolioId: string }) {
  const { data } = useQuery({
    queryKey: ['trades', 'realized'],
    queryFn: listRealizedByPortfolio,
    staleTime: 60_000,
  })
  const book = data?.find((item) => item.portfolio_id === portfolioId)
  if (!book || (book.realized_pnl == null && book.unrealized_pnl == null)) return null
  return (
    <Card>
      <CardHeader className="pb-2"><CardTitle className="text-base">这本账赚了多少</CardTitle></CardHeader>
      <CardContent>
        <div className="grid gap-4 sm:grid-cols-3">
          <div>
            <p className="text-sm text-muted-foreground">已实现</p>
            <p className="mt-1 text-2xl font-bold tabular-nums">
              {book.realized_pnl == null
                ? <span className="text-base font-normal text-muted-foreground">还没有交易流水</span>
                : <Delta value={book.realized_pnl} digits={0} />}
            </p>
            {book.skipped_codes?.length ? (
              <p className="mt-1 text-xs text-muted-foreground">不含 {book.skipped_codes.join('、')}：卖出时没记份额</p>
            ) : null}
          </div>
          <div>
            <p className="text-sm text-muted-foreground">持仓浮盈</p>
            <p className="mt-1 text-2xl font-bold tabular-nums">
              {book.unrealized_pnl == null
                ? <span className="text-base font-normal text-muted-foreground">持仓都没记成本</span>
                : <Delta value={book.unrealized_pnl} digits={0} />}
            </p>
            {book.uncosted_amount ? (
              <p className="mt-1 text-xs text-muted-foreground">未覆盖 {formatMoney(book.uncosted_amount)}（没记成本的持仓）</p>
            ) : null}
          </div>
          <div>
            <p className="text-sm text-muted-foreground">合计</p>
            <p className="mt-1 text-2xl font-bold tabular-nums">
              {book.total_pnl == null
                ? <span className="text-base font-normal text-muted-foreground">有一半算不出来</span>
                : <Delta value={book.total_pnl} digits={0} />}
            </p>
          </div>
        </div>
      </CardContent>
    </Card>
  )
}

// OverviewTab fetches a live quote per holding code (best-effort, no retry) and
// hands the map to HoldingsTab so it can show each holding's estimated day P&L.
function OverviewTab({ holdings, cash, portfolioId }: { holdings: { code: string; name?: string; amount: number; cost_amount?: number; holding_gain?: number }[]; cash?: number; portfolioId: string }) {
  const codes = useMemo(() => Array.from(new Set(holdings.map((h) => h.code))), [holdings])
  const quoteByCode = useQuotesByCode(codes)
  return (
    <div className="space-y-4">
      <HoldingsTab holdings={holdings} quoteByCode={quoteByCode} cash={cash} portfolioId={portfolioId} />
      <BookPnLCard portfolioId={portfolioId} />
      <PositionChangesCard portfolioId={portfolioId} />
      {/* Above the rebalance panel on purpose: a rebalance computed from stale
          amounts tells you to trade against numbers that are months old. */}
      <MarkToMarketPanel portfolioId={portfolioId} />
      <RebalancePanel holdings={holdings} cash={cash} portfolioId={portfolioId} />
      <HoldingNews portfolioId={portfolioId} />
    </div>
  )
}

// Recent news naming one of this portfolio's holdings. Hidden when nothing
// matches, so an unnamed book doesn't show an empty card.
function HoldingNews({ portfolioId }: { portfolioId: string }) {
  const { data } = useQuery({
    queryKey: ['news-relevant', portfolioId],
    queryFn: () => listRelevantNews(5, portfolioId),
    staleTime: 5 * 60_000,
  })
  if (!data || data.length === 0) return null
  return (
    <Card>
      <CardHeader><CardTitle className="text-base">相关资讯</CardTitle></CardHeader>
      <CardContent className="space-y-1 text-sm">
        {data.map((item) => (
          <div key={item.id} className="flex items-center justify-between gap-2 border-b border-border pb-1">
            <a
              href={item.url}
              target="_blank"
              rel="noopener noreferrer"
              className="min-w-0 truncate text-foreground hover:text-primary"
            >
              {item.title}
            </a>
            <span className="shrink-0 text-xs text-muted-foreground">{item.source_label}</span>
          </div>
        ))}
      </CardContent>
    </Card>
  )
}

// Six flat buttons put 删除 one pixel away from 导出 CSV and gave equal weight
// to things done daily and things done once. Only 发起分析 and 编辑 stay out.
function ActionsMenu({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)

  // Escape goes through the shared handler so that one press closes one layer,
  // even with another hand-rolled panel open behind this one.
  useDismissOnEscape(open, () => setOpen(false))

  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    return () => document.removeEventListener('mousedown', onDown)
  }, [open])

  return (
    <div ref={box} className="relative">
      <Button
        variant="outline"
        size="icon"
        aria-label="更多操作"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        <MoreHorizontal className="h-4 w-4" />
      </Button>
      {open && (
        // Deliberately not role="menu": that promises arrow-key navigation
        // this does not implement. Plain buttons and links are what these are.
        //
        // data-back-dismissable is how it tells the Android back gesture it is
        // here: without a role, `useAndroidBack` could not see it, so backing
        // out of an open 删除组合 menu navigated the page away underneath it, or
        // exited the app outright. The Escape listener above is what actually
        // closes it; the attribute only has to be findable.
        <div
          data-back-dismissable
          onClick={() => setOpen(false)}
          className="absolute right-0 z-20 mt-1 w-44 rounded-md border border-border bg-card p-1 shadow-md"
        >
          {children}
        </div>
      )}
    </div>
  )
}

const menuItemClass =
  'flex w-full items-center rounded-sm px-2 py-1.5 text-left text-sm text-foreground hover:bg-accent hover:text-accent-foreground'

function StatTile({ label, children, hint }: { label: string; children: React.ReactNode; hint?: string }) {
  return (
    <Card>
      <CardHeader className="pb-2"><CardTitle className="text-sm text-muted-foreground">{label}</CardTitle></CardHeader>
      <CardContent>
        <div className="text-2xl">{children}</div>
        {hint && <p className="mt-1 text-xs text-muted-foreground">{hint}</p>}
      </CardContent>
    </Card>
  )
}

// What this book is worth, on every tab. It used to live only in the holdings
// table footer, so 绩效 / 告警 / 历史 showed a name, a description and six
// buttons — and the 概览 tab made you scroll past every row to reach it.
function PortfolioSummary({ holdings, cash, portfolioId }: {
  holdings: { amount: number; cost_amount?: number; holding_gain?: number }[]
  cash?: number
  portfolioId: string
}) {
  // The ledger answers a different question from 累计收益 above: that is paper
  // gain on what is still held, this is money actually banked. Shown here rather
  // than only inside the 流水 tab, because a summary that omits realized profit
  // reads as the whole picture. Cheap to ask for — the tab loads it anyway, and
  // react-query shares the cache entry.
  const ledger = useQuery({
    queryKey: ['trades', portfolioId],
    queryFn: () => listTrades(portfolioId),
  })
  const invested = holdings.reduce((sum, h) => sum + h.amount, 0)
  const total = invested + (cash ?? 0)
  // Cost is optional per holding, so pair each gain with its own cost — see
  // the same rule in HoldingsTab's footer.
  const costed = holdings.filter((h) => h.cost_amount != null && h.cost_amount > 0)
  const totalCost = costed.reduce((sum, h) => sum + (h.cost_amount ?? 0), 0)
  const totalGain = costed.reduce((sum, h) => sum + (h.holding_gain ?? 0), 0)
  return (
    <div
      data-testid="portfolio-summary"
      className="flex flex-wrap items-end gap-x-8 gap-y-3 rounded-lg border border-border bg-card px-4 py-3"
    >
      <div>
        <p className="text-xs text-muted-foreground">总资产</p>
        <p className="text-2xl font-bold tabular-nums text-foreground">{formatMoney(total)}</p>
        <p className="mt-0.5 text-xs text-muted-foreground">
          持仓 {formatMoney(invested)}{cash != null ? ` · 现金 ${formatMoney(cash)}` : ''}
        </p>
      </div>
      {totalCost > 0 && (
        <div>
          <p className="text-xs text-muted-foreground">累计收益</p>
          <p className="flex items-baseline gap-2 text-2xl font-bold">
            <Delta value={totalGain} digits={0} />
            <Delta value={(totalGain / totalCost) * 100} percent className="text-base" />
          </p>
          <p className="mt-0.5 text-xs text-muted-foreground">相对已记录的持仓成本 {formatMoney(totalCost)}</p>
        </div>
      )}
      {/* Only with a ledger: a 0.00 here would tell someone who has never
          recorded a trade that their selling made them nothing. */}
      {(ledger.data?.trades.length ?? 0) > 0 && (
        <div>
          <p className="text-xs text-muted-foreground">已实现盈亏</p>
          <p className="text-2xl font-bold"><Delta value={ledger.data!.basis.realized_pnl} digits={0} /></p>
          <p className="mt-0.5 text-xs text-muted-foreground">
            净投入 {formatMoney(ledger.data!.basis.net_invested)}
            {ledger.data!.basis.skipped_codes?.length
              ? ` · 不含 ${ledger.data!.basis.skipped_codes.length} 个无法摊销成本的标的`
              : ''}
          </p>
        </div>
      )}
    </div>
  )
}

function PerformanceTab({ id }: { id: string }) {
  // The comparison is requested here too: 累计收益 on its own does not answer
  // "am I beating the market", which is the question this tab is opened for.
  const { data, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['performance', id, 'all', DEFAULT_BENCHMARK],
    queryFn: () => getPerformance(id, 'all', DEFAULT_BENCHMARK),
  })
  if (isLoading) return <Skeleton className="h-40 w-full" />
  if (isError || !data) return <ErrorState error={error} onRetry={() => refetch()} />
  if (data.count === 0) {
    return <EmptyState title="暂无绩效数据" hint="市值每个交易日会自动记录一次，攒够两天即可查看" />
  }
  const bench = data.benchmark
  const months = data.monthly_returns ?? []
  const thisMonth = months.length > 0 ? months[months.length - 1] : undefined
  return (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
      <StatTile label="累计收益"><Delta value={data.cumulative_return_pct} percent /></StatTile>
      <StatTile label="最大回撤"><Delta value={-Math.abs(data.max_drawdown_pct)} percent /></StatTile>
      {thisMonth && (
        <StatTile label="本月收益" hint={formatMonthKey(thisMonth.month)}>
          <Delta value={thisMonth.return_pct} percent />
        </StatTile>
      )}
      {bench && (
        <StatTile
          label={`超额收益 (对比${bench.name})`}
          hint={`${bench.name} 同期 ${bench.cumulative_return_pct >= 0 ? '+' : ''}${bench.cumulative_return_pct.toFixed(2)}%`}
        >
          <Delta value={bench.excess_return_pct} percent />
        </StatTile>
      )}
      {data.benchmark_error && <p className="text-sm text-muted-foreground sm:col-span-2">{data.benchmark_error}</p>}
      <div className="sm:col-span-2"><Button asChild variant="outline"><Link to={`/portfolios/${id}/performance`}>查看完整绩效图表 →</Link></Button></div>
    </div>
  )
}

function AlertsTab({ id }: { id: string }) {
  const { data, isLoading, isError, error, refetch } = useQuery({ queryKey: ['alerts', id], queryFn: () => listAlerts(id) })
  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (isError || !data) return <ErrorState error={error} onRetry={() => refetch()} />
  if (data.length === 0) return <EmptyState title="暂无告警规则" hint="为该组合创建价格/涨跌/回撤告警" action={<Button asChild size="sm"><Link to="/alerts/new">新建告警</Link></Button>} />
  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between"><CardTitle className="text-base">告警规则 ({data.length})</CardTitle><Button asChild size="sm" variant="outline"><Link to="/alerts">管理</Link></Button></CardHeader>
      <CardContent className="space-y-2 text-sm">
        {data.map((a) => (
          <div key={a.id} className="flex items-center justify-between border-b border-border pb-1">
            <span className="text-foreground">{a.name} · <span className="text-muted-foreground">{METRIC_LABELS[a.metric]}</span></span>
            <span className={a.enabled ? 'text-xs text-primary' : 'text-xs text-muted-foreground'}>{a.enabled ? '启用' : '停用'}</span>
          </div>
        ))}
      </CardContent>
    </Card>
  )
}

// A daily schedule turns this into hundreds of near-identical rows. 持仓/警告
// give them something to differ by, the destructive status picks the failed
// ones out, and the row delete is the only way in the UI to clear those out —
// the standalone 分析历史 page that had it was never routed.
function HistoryTab({ id }: { id: string }) {
  const isMobile = useIsMobile()
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()
  const { data, isLoading, isError, error, refetch } = useQuery({ queryKey: ['runs', id], queryFn: () => listRuns(id) })
  const del = useMutation({
    mutationFn: (runId: string) => deleteRun(runId),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['runs', id] }),
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })
  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (isError || !data) return <ErrorState error={error} onRetry={() => refetch()} />
  if (data.length === 0) return <EmptyState title="暂无分析历史" hint="发起一次分析后会记录在此" />
  const askDelete = (r: (typeof data)[number]) => void confirm({
    title: '删除该次分析记录？',
    description: '删除后无法恢复。',
    confirmLabel: '删除',
    destructive: true,
  }).then((ok) => { if (ok) del.mutate(r.id) })

  return (
    <Section title={`分析历史 (${data.length})`} titleClassName="text-base">
      {confirmDialog}
      {/* Six columns at minWidth={600}: 持仓 and 警告 — what tells one run from
          the next — were off a 390px screen, and so was the delete that clears a
          failed run out. */}
      {isMobile ? (
        <RunHistoryList
          runs={data}
          hrefOf={(r) => `/portfolios/${id}/runs/${r.id}`}
          onDelete={askDelete}
          deleteDisabled={del.isPending}
        />
      ) : (
        <DataTable minWidth={600}>
          <TableHeader>
            <TableRow className="text-left text-muted-foreground">
              <TableHead>时间</TableHead>
              <TableHead>触发</TableHead>
              <TableHead>状态</TableHead>
              <TableHead className="text-right tabular-nums">持仓</TableHead>
              <TableHead className="text-right tabular-nums">警告</TableHead>
              <TableHead className="w-8"><span className="sr-only">操作</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data.map((r) => (
              <TableRow key={r.id}>
                <TableCell>
                  <Link to={`/portfolios/${id}/runs/${r.id}`} className="hover:text-primary">{formatDateTime(r.started_at)}</Link>
                </TableCell>
                <TableCell className="text-muted-foreground">{triggerLabel(r.triggered_by)}</TableCell>
                <TableCell className={`py-1.5 ${runStatusClass(r.status)}`}>{runStatusLabel(r.status)}</TableCell>
                <TableCell className="text-right tabular-nums">{r.holdings_count}</TableCell>
                <TableCell className="text-right tabular-nums">{r.warnings_count}</TableCell>
                <TableCell className="text-right">
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={`删除 ${formatDateTime(r.started_at)} 的分析记录`}
                    disabled={del.isPending}
                    onClick={() => askDelete(r)}
                  >
                    <Trash2 className="h-4 w-4" />
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </DataTable>
      )}
    </Section>
  )
}

export function PortfolioDetailPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()
  const [params, setParams] = useSearchParams()
  const tabParam = params.get('tab')
  const tab: TabKey = (TABS as readonly string[]).includes(tabParam ?? '') ? (tabParam as TabKey) : 'overview'

  const { data, isLoading, isError, error, refetch } = useQuery({ queryKey: ['portfolio', id], queryFn: () => getPortfolio(id!), enabled: !!id })

  const del = useMutation({
    mutationFn: () => deletePortfolio(id!),
    onSuccess: () => {
      toast.success('组合已删除')
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
      navigate('/portfolios')
    },
  })

  // Archiving keeps the ledger, the snapshots and the analysis history, and drops
  // the book out of the hourly background sweeps. It is the option 删除组合 should
  // almost always have been.
  const archive = useMutation({
    mutationFn: (archived: boolean) => setPortfolioArchived(id!, archived),
    onSuccess: (_, archived) => {
      toast.success(archived ? '组合已归档' : '组合已恢复')
      queryClient.invalidateQueries({ queryKey: ['portfolio', id] })
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  const dup = useMutation({
    mutationFn: () =>
      createPortfolio({
        name: `${data!.name} 副本`,
        description: data!.description,
        cash_amount: data!.cash_amount,
        risk_profile: data!.risk_profile,
        holdings: data!.holdings,
      }),
    onSuccess: (res) => {
      toast.success('已复制组合')
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
      navigate(`/portfolios/${res.id}`)
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  if (isLoading) return <div className="space-y-4"><Skeleton className="h-9 w-48" /><Skeleton className="h-40 w-full" /></div>
  if (isError || !data) return <ErrorState error={error} onRetry={() => refetch()} />

  return (
    <div className="space-y-5">
      {confirmDialog}
      {/* An archived book looked exactly like a live one here — the only sign was a
          menu item you had to open the menu to see. Everything on this page still
          works, and none of it counts towards the account any more, which is
          precisely the thing someone arriving from a link needs told. */}
      {data.archived_at && (
        <div className="flex flex-wrap items-center gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm">
          <Archive className="h-4 w-4 shrink-0 text-amber-700 dark:text-amber-400" />
          <span className="text-amber-800 dark:text-amber-300">
            这本账已于 {data.archived_at.slice(0, 10)} 归档：不再记快照、不评估告警，也不计入账户总资产与全部持仓。下面的数字仍按最新行情算。
          </span>
          <button
            type="button"
            className="underline underline-offset-4 disabled:opacity-50"
            disabled={archive.isPending}
            onClick={() => archive.mutate(false)}
          >
            取消归档
          </button>
        </div>
      )}
      <PageHeader
        title={data.name}
        subtitle={data.description || '无描述'}
        actions={
          <>
            <Button asChild><Link to={`/portfolios/${id}/analyze`}>＋ 发起分析</Link></Button>
            <Button asChild variant="outline"><Link to={`/portfolios/${id}/edit`}>编辑</Link></Button>
            <ActionsMenu>
              <button type="button" className={menuItemClass} onClick={() => dup.mutate()} disabled={dup.isPending}>
                复制为新组合
              </button>
              {/* A button rather than a link: the URL needs a short-lived ticket
                  fetched first, because the session token must not travel in a query
                  string that nginx logs. */}
              <button type="button" className={menuItemClass} onClick={() => void openDownload(portfolioExportUrl(id!))}>导出 JSON</button>
              <button type="button" className={menuItemClass} onClick={() => void openDownload(portfolioExportUrl(id!, 'csv'))}>导出 CSV</button>
              <div className="my-1 border-t border-border" />
              {data.archived_at ? (
                <button type="button" className={menuItemClass} onClick={() => archive.mutate(false)} disabled={archive.isPending}>
                  取消归档
                </button>
              ) : (
                <button
                  type="button"
                  className={menuItemClass}
                  disabled={archive.isPending}
                  onClick={() => void confirm({
                    title: '归档该组合？',
                    description: '持仓、流水、分析记录和快照都会保留，只是从组合列表里收起来，并且不再参与每日市值快照和告警评估。随时可以取消归档。',
                    confirmLabel: '归档',
                  }).then((ok) => { if (ok) archive.mutate(true) })}
                >
                  归档组合
                </button>
              )}
              <button
                type="button"
               
                className={`${menuItemClass} text-destructive hover:bg-destructive/10 hover:text-destructive`}
                onClick={() => void confirm({ title: '删除该组合？', description: '持仓、流水、分析记录、快照和告警规则都会一并删除，无法撤销。已经触发过的告警事件会保留。如果只是不再用这本账，可以改用归档。', confirmLabel: '删除组合', destructive: true }).then((ok) => { if (ok) del.mutate() })}
              >
                删除组合
              </button>
            </ActionsMenu>
          </>
        }
      />

      <PortfolioSummary holdings={data.holdings} cash={data.cash_amount} portfolioId={id!} />

      <Tabs value={tab} onValueChange={(v) => setParams({ tab: v }, { replace: true })}>
        <TabsList>
          {TABS.map((t) => <TabsTrigger key={t} value={t}>{TAB_LABEL[t]}</TabsTrigger>)}
        </TabsList>
        <TabsContent value="overview" className="space-y-4"><OverviewTab holdings={data.holdings} cash={data.cash_amount} portfolioId={id!} /></TabsContent>
        <TabsContent value="look-through">{tab === 'look-through' && <LookThroughTab portfolioId={id!} />}</TabsContent>
        <TabsContent value="trades">{tab === 'trades' && <TradesTab portfolioId={id!} />}</TabsContent>
        <TabsContent value="recommendations">{tab === 'recommendations' && <RecommendationTab portfolioId={id!} />}</TabsContent>
        <TabsContent value="performance">{tab === 'performance' && <PerformanceTab id={id!} />}</TabsContent>
        <TabsContent value="alerts">{tab === 'alerts' && <AlertsTab id={id!} />}</TabsContent>
        <TabsContent value="history">{tab === 'history' && <HistoryTab id={id!} />}</TabsContent>
      </Tabs>
    </div>
  )
}
