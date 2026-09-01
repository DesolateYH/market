import { lazy, Suspense, useMemo } from 'react'
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Bell, BellRing, Briefcase, CalendarClock, FileText, Newspaper, TrendingUp } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { CardAction } from '@/components/ui/card-action'
import { PageHeader, ErrorState, EmptyState, InlineEmpty } from '@/components/states'
import { Delta } from '@/components/Delta'
import { getOverview } from '@/lib/dashboard-api'
import { listPortfolios } from '@/lib/portfolio-api'
import { bookDayPnLBreakdown } from '@/lib/day-pnl'
import { dayMovers } from '@/lib/movers'
import { useQuotes } from '@/lib/use-quotes'
import { describeCron } from '@/lib/cron-describe'
import { getNewsDigest, listRelevantNews } from '@/lib/news-api'
import { downloadUrl } from '@/lib/report-api'
import { formatDateTime } from '@/lib/format-date'
import { runStatusClass, runStatusLabel } from '@/lib/run-labels'
import { formatAmount, formatMoney } from '@/lib/format-number'
import { useIsMobile } from '@/hooks/use-mobile'
import { openDownload } from '@/lib/auth-token'

/**
 * How old the holding amounts have to be before the dashboard calls it out.
 *
 * Two weeks: long enough that someone who updates monthly is not nagged on day
 * three, short enough that a total nobody has revisited in a month never passes for
 * current.
 */
const STALE_HOLDINGS_DAYS = 14

// The trend card is the only thing on this page that pulls in the chart library,
// and it sits below the fold and renders nothing until there are two days of
// snapshots. Loading it eagerly nearly doubled the entry chunk (119 kB -> 220 kB
// gzip), which every visitor paid on first load.
const IndustryMixCard = lazy(async () => ({
  default: (await import('@/components/IndustryMixCard')).IndustryMixCard,
}))
const AccountHoldingsCard = lazy(async () => ({
  default: (await import('@/components/AccountHoldingsCard')).AccountHoldingsCard,
}))
const CodePnLCard = lazy(async () => ({
  default: (await import('@/components/CodePnLCard')).CodePnLCard,
}))
const AssetTrendCard = lazy(async () => ({
  default: (await import('@/components/AssetTrendCard')).AssetTrendCard,
}))

function DigestTeaser() {
  const digest = useQuery({ queryKey: ['news-digest'], queryFn: getNewsDigest, staleTime: 5 * 60_000 })
  const d = digest.data
  if (!d || d.status !== 'completed') return null
  const positives = d.industries.filter((i) => i.sentiment === 'positive').length
  const negatives = d.industries.filter((i) => i.sentiment === 'negative').length
  return (
    <Card>
      <CardHeader className="pb-2 flex-row items-center gap-2">
        <Newspaper className="h-4 w-4 text-primary" />
        <CardTitle className="text-base">资讯解读</CardTitle>
      </CardHeader>
      <CardContent className="space-y-1 text-sm">
        <p className="line-clamp-2 text-foreground">{d.summary.replace(/^#+\s*/gm, '')}</p>
        <p className="text-xs text-muted-foreground">
          基于 {d.article_count} 篇 · {positives} 个行业利好 · {negatives} 个行业利空 · {formatDateTime(d.created_at)}
        </p>
        <CardAction to="/news">查看解读 →</CardAction>
      </CardContent>
    </Card>
  )
}

// News that names one of the user's holdings — the part of the feed worth
// reading first. Hidden entirely when nothing matches.
function HoldingNewsCard() {
  const { data } = useQuery({
    queryKey: ['news-relevant', 'dashboard'],
    queryFn: () => listRelevantNews(5),
    staleTime: 5 * 60_000,
  })
  if (!data || data.length === 0) return null
  return (
    <Card>
      <CardHeader className="pb-2 flex-row items-center gap-2">
        <Newspaper className="h-4 w-4 text-muted-foreground" />
        <CardTitle className="text-base">持仓相关资讯</CardTitle>
      </CardHeader>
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
        <CardAction to="/news">查看全部资讯 →</CardAction>
      </CardContent>
    </Card>
  )
}

// The dashboard overview returns at most 5 of each preview list, so a length of
// exactly 5 means "5 or more".
const DASHBOARD_PREVIEW_LIMIT = 5
const previewCount = (n: number) => (n >= DASHBOARD_PREVIEW_LIMIT ? `${DASHBOARD_PREVIEW_LIMIT}+` : String(n))

// Alerts that are still worth looking at. Module-level with an injectable
// clock, because eslint's react-hooks/purity rejects Date.now() during render.
const ALERT_ATTENTION_WINDOW_MS = 48 * 60 * 60 * 1000
function countFreshAlerts(
  events: { fired_at: string }[],
  now: number = Date.now(),
): number {
  return events.filter((e) => {
    const at = Date.parse(e.fired_at)
    return Number.isFinite(at) && now - at <= ALERT_ATTENTION_WINDOW_MS
  }).length
}

// The realized total states its own denominator. A code whose cost could not be
// amortized is left out of the sum, and a total that drops rows without saying so
// is the one number on this page a user has no way to check.
function realizedHint(skipped?: string[]): string {
  if (!skipped?.length) return '流水里卖出与分红已入账的部分'
  return `不含 ${skipped.length} 个无法摊销成本的标的（${skipped.join('、')}）`
}

// The total is a sum of two figures the reader can see elsewhere, so it shows its
// own decomposition — otherwise it is a third number that appears to disagree
// with both. The money it does not cover is stated in yuan: a caveat naming three
// codes says nothing about whether they matter.
function totalPnLHint(data: {
  realized_pnl?: number
  total_gain?: number
  uncosted_amount?: number
}): string {
  const parts = [`已实现 ${signed(data.realized_pnl ?? 0)}`, `浮盈 ${signed(data.total_gain ?? 0)}`]
  if (data.uncosted_amount) parts.push(`未覆盖 ${formatAmount(data.uncosted_amount)}（未记成本的持仓）`)
  return parts.join(' · ')
}

// A fee total on its own says nothing: 42 元 is either two trades or two hundred.
// The row count is the denominator, and the share of banked profit is the number
// that answers 「is the churn eating the gains」 — only when there is profit to
// compare against, since a share of a loss reads backwards.
function feeHint(data: { trade_count?: number; fee_total?: number; realized_pnl?: number }): string {
  const parts = ['已包含在已实现盈亏里，不是另外一笔扣减']
  if (data.trade_count) parts.unshift(`${data.trade_count} 笔流水`)
  const fee = data.fee_total ?? 0
  const realized = data.realized_pnl ?? 0
  if (fee > 0 && realized > 0) {
    parts.splice(1, 0, `相当于已实现盈亏的 ${((fee / realized) * 100).toFixed(1)}%`)
  }
  return parts.join(' · ')
}

const signed = (value: number) => `${value >= 0 ? '+' : '−'}${formatAmount(Math.abs(value))}`

// A bare 「—」 meant "still loading", "the quote source is down" and "nothing
// could be priced" all at once — so an outage read as a flat market, with no
// hint that only 6 of 20 holdings had a price.
function dayHint(
  quotes: { isPending: boolean; isError: boolean; refetch: () => void },
  priced: number,
  total: number,
): React.ReactNode {
  if (quotes.isPending) return '按最新行情估算'
  if (quotes.isError) {
    return (
      <>
        行情获取失败 ·{' '}
        <button type="button" className="text-primary hover:underline" onClick={quotes.refetch}>重试</button>
      </>
    )
  }
  if (total > 0 && priced < total) return `按最新行情估算 · 已覆盖 ${priced}/${total} 个持仓`
  return '按最新行情估算'
}

/**
 * One figure, as a card on a desktop and as a row on a phone.
 *
 * Six of these stacked as cards is about 600px of scrolling before the page shows
 * anything else, and the reader opened the app for the first two. On a phone the
 * balance keeps its size (`hero`) and the rest become label-left, value-right
 * rows off a shared divider.
 *
 * The hints survive the shrink. Every one of them exists because the bare number
 * misleads — a total that excludes archived books, a gain measured against only
 * the positions that recorded a cost, fees already inside the realised figure. A
 * compact row is worth two lines; a confident wrong number is not worth any.
 */
function StatCard({ title, children, hint, hero }: { title: string; children: React.ReactNode; hint?: React.ReactNode; hero?: boolean }) {
  const isMobile = useIsMobile()

  if (isMobile) {
    if (hero) {
      return (
        // Full-bleed and tinted: this is the head of the page, and a tinted box
        // inset by the shell's 16px reads as a stray panel sitting on it. The
        // wash fades to nothing rather than ending on an edge, so the rows below
        // keep their own divider as the only line on the screen.
        <div
          data-testid={`stat-${title}`}
          className="-mx-4 -mt-2 bg-gradient-to-b from-primary/8 to-transparent px-4 pb-3 pt-3"
        >
          <div className="text-xs text-muted-foreground">{title}</div>
          <div className="mt-1 text-[2rem] font-bold leading-none tracking-tight tabular-nums text-foreground">{children}</div>
          {hint && <p className="mt-2 text-xs leading-relaxed text-muted-foreground">{hint}</p>}
        </div>
      )
    }
    return (
      <div data-testid={`stat-${title}`} className="border-t border-border py-2.5">
        <div className="flex items-baseline justify-between gap-3">
          <span className="shrink-0 text-xs text-muted-foreground">{title}</span>
          <span className="min-w-0 text-right text-base font-medium tabular-nums text-foreground">{children}</span>
        </div>
        {hint && <p className="mt-1 text-xs text-muted-foreground">{hint}</p>}
      </div>
    )
  }

  return (
    <Card data-testid={`stat-${title}`}>
      <CardHeader className="pb-2"><CardTitle className="text-sm font-medium text-muted-foreground">{title}</CardTitle></CardHeader>
      <CardContent>
        <div className="text-3xl font-bold tabular-nums text-foreground">{children}</div>
        {hint && <p className="mt-1 text-xs text-muted-foreground">{hint}</p>}
      </CardContent>
    </Card>
  )
}

// Counts, not money. They earned equal billing with the balance when they were
// all StatCards, which pushed "how much do I have" off the top of the page.
function CountStrip({ items }: { items: { label: string; value: number; to?: string; suffix?: string }[] }) {
  return (
    <div className="flex flex-wrap items-center gap-x-6 gap-y-2 rounded-lg border border-border bg-card px-4 py-3 text-sm">
      {items.map((it) => {
        const body = (
          <>
            <span className="text-muted-foreground">{it.label}</span>
            <span className="ml-2 font-semibold tabular-nums text-foreground">{it.value}</span>
            {it.suffix && <span className="ml-0.5 text-xs text-muted-foreground">{it.suffix}</span>}
          </>
        )
        return it.to ? (
          <Link key={it.label} to={it.to} className="hover:text-primary">{body}</Link>
        ) : (
          <span key={it.label}>{body}</span>
        )
      })}
    </div>
  )
}

function DashboardSkeleton() {
  const isMobile = useIsMobile()

  // The phone gets the phone's layout: a full-bleed band where the balance goes,
  // then rows off a divider. The grid below is the desktop's, and rendering it on
  // a phone made the page arrive by throwing itself away and rebuilding.
  if (isMobile) {
    return (
      <div role="status" aria-busy="true" className="space-y-4">
        <span className="sr-only">正在加载仪表盘</span>
        <div className="-mx-4 -mt-2 bg-gradient-to-b from-primary/8 to-transparent px-4 pb-3 pt-3">
          <Skeleton label="" className="h-3 w-14" />
          <Skeleton label="" className="mt-2 h-8 w-40" />
          <Skeleton label="" className="mt-2.5 h-3 w-56" />
        </div>
        <div>
          {Array.from({ length: 4 }).map((_, i) => (
            <div key={i} className="flex items-center justify-between gap-3 border-t border-border py-3">
              <Skeleton label="" className="h-3 w-16" />
              <Skeleton label="" className="h-4 w-24" />
            </div>
          ))}
        </div>
        <Skeleton label="" className="h-40 w-full" />
      </div>
    )
  }

  return (
    <div className="space-y-5">
      <Skeleton className="h-8 w-40" label="正在加载仪表盘" />
      {/* One announcement for the page, not nine: the blocks below are the same
          wait, and labelling each would read 「加载中」 eight times over. */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-24 w-full" label="" />)}
      </div>
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-4">
        {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-40 w-full" label="" />)}
      </div>
    </div>
  )
}

export function DashboardPage() {
  const { data, isLoading, isError, error, refetch } = useQuery({ queryKey: ['dashboard'], queryFn: getOverview })

  // Day P&L is priced client-side from live quotes, so it needs the holdings
  // (the overview endpoint only carries totals).
  const portfolios = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })
  // Live books only, matching 总资产 above (the overview leaves archived books out
  // of every holdings figure it returns) and 全部持仓 below. Everything derived
  // from this list is about today — the day move, its coverage denominator, the
  // movers — and today is about money still being managed: archiving a book made
  // the balance drop by its full value while its swings kept moving 今日盈亏.
  const holdings = useMemo(
    () => (portfolios.data ?? []).filter((p) => !p.archived_at).flatMap((p) => p.holdings),
    [portfolios.data],
  )
  const codes = useMemo(() => Array.from(new Set(holdings.map((h) => h.code))), [holdings])
  const quotes = useQuotes(codes)
  const quoteByCode = quotes.byCode
  // +500 means one thing on a 50k book and another on 500k, so show the share
  // as well — over the slice the sum was actually measured on. "Has a quote
  // object" is a different test from "contributed": a fund still carrying last
  // session's NAV has one and adds nothing, and counting it in the denominator
  // halved the reported move.
  const { pnl: dayPnL, pricedAmount, pricedCount } = bookDayPnLBreakdown(holdings, quoteByCode)
  const dayPct = dayPnL != null && pricedAmount > 0 ? (dayPnL / pricedAmount) * 100 : null
  const movers = dayMovers(holdings, quoteByCode, 3)
  // Quotes for US/A-shares come back with the ticker as their name, so prefer
  // the name stored on the holding.
  const nameByCode = new Map(holdings.filter((h) => h.name?.trim()).map((h) => [h.code, h.name!.trim()]))
  const quoteName = (code: string) => nameByCode.get(code) || quoteByCode.get(code)?.name?.trim() || code

  if (isLoading) return <DashboardSkeleton />
  if (isError || !data) return <ErrorState error={error} onRetry={() => refetch()} />

  // Only things the user has to act on. Enabled schedules and finished report
  // runs are neither, and counting them kept this card permanently lit for
  // anyone actually using the app — burying the unread notification that did
  // need attention. Alerts age out, since a fortnight-old one is history.
  const failedReports = data.recent_reports.filter((r) => r.status === 'failed').length
  const freshAlerts = countFreshAlerts(data.recent_alert_events)
  // A stop-loss that quietly stopped watching is exactly the kind of thing this
  // card exists for: nothing else on any page you visit routinely would tell you.
  const deadAlerts = data.dead_alert_count ?? 0
  // Past this, "总资产" is quietly a month-old number. Holding amounts are typed in
  // by hand and nothing refreshes them from a quote, so going stale is the normal
  // state of an account nobody has touched — and the one thing no other card says.
  const staleHoldings = (data.holdings_age_days ?? 0) >= STALE_HOLDINGS_DAYS
  // Two consecutive failures, not one: a job that failed once and runs again tonight
  // is not something to act on, and a card that nags about it teaches people to
  // ignore the card. A run of them means it will not fix itself.
  const unlisted = data.unlisted_positions ?? 0
  const brokenJobs = data.upcoming_jobs.filter(
    (j) => j.last_run_status === 'failed' && (j.last_run_streak ?? 0) >= 2,
  )
  const attention =
    data.unread_notifications +
    failedReports +
    freshAlerts +
    deadAlerts +
    (staleHoldings ? 1 : 0) +
    (unlisted > 0 ? 1 : 0) +
    brokenJobs.length
  const totalCost = data.total_cost ?? 0

  const archivedCount = data.archived_count ?? 0
  const holdingsAge = data.holdings_age_days

  if (data.portfolio_count === 0) {
    return (
      <div className="space-y-5">
        <PageHeader title="仪表盘" />
        {/* Every book archived is not the same as never having had one: telling
            someone with a retired book to go and create their first one loses
            their history behind a wrong message. */}
        <EmptyState
          icon={<Briefcase className="h-8 w-8" />}
          title={archivedCount > 0 ? '在用的组合都已归档' : '还没有组合'}
          hint={
            archivedCount > 0
              ? `已归档的 ${archivedCount} 本还留着流水、快照和分析记录，在组合列表里可以展开查看或撤销归档。`
              : '建一个组合后，这里会显示总资产、今日盈亏和持仓异动。'
          }
          action={
            <div className="flex flex-wrap justify-center gap-2">
              <Button asChild><Link to="/portfolios/new">新建组合</Link></Button>
              <Button asChild variant="outline"><Link to="/quick-analyze">先试试快速分析</Link></Button>
            </div>
          }
        />
        {data.unread_notifications > 0 && (
          <p className="text-sm text-muted-foreground">
            <Link className="text-primary hover:underline" to="/notifications">
              {data.unread_notifications} 条未读通知
            </Link>
          </p>
        )}
      </div>
    )
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title="仪表盘"
        actions={<Button asChild><Link to="/quick-analyze"><TrendingUp className="h-4 w-4" /> 发起分析</Link></Button>}
      />

      {/* No gap on a phone: the rows carry their own top border, so a gap would
          leave the dividers floating clear of the text they separate. */}
      <div className="grid grid-cols-1 gap-4 max-md:gap-0 sm:grid-cols-2 lg:grid-cols-3">
        <StatCard
          hero
          title="总资产"
          hint={
            `持仓 ${formatAmount(data.total_invested)} · 现金 ${formatAmount(data.total_cash)}` +
            // A total that silently shrank when a book was archived would read as
            // money having gone missing.
            (archivedCount > 0 ? ` · 不含已归档的 ${archivedCount} 本` : '') +
            // Holding amounts are typed in, not quoted: this number is exactly as
            // fresh as the last edit, and read as today's without saying so.
            (holdingsAge != null && holdingsAge > 0 ? ` · 金额录入于 ${holdingsAge} 天前` : '')
          }
        >
          {formatMoney(data.total_invested + data.total_cash)}
        </StatCard>
        <StatCard title="今日盈亏" hint={dayHint(quotes, pricedCount, holdings.length)}>
          {quotes.isPending ? (
            <Skeleton className="h-8 w-32" />
          ) : (
            <span className="flex items-baseline gap-2">
              <Delta value={dayPnL ?? NaN} digits={0} />
              {dayPct != null && <Delta value={dayPct} percent className="text-base" />}
            </span>
          )}
        </StatCard>
        {/* Only when something carries a cost basis: gain/cost of 0/0 would
            print a confident 0%, which claims "flat" rather than "unknown". */}
        {totalCost > 0 && (
          <StatCard title="累计收益" hint="相对已记录的持仓成本">
            <span className="flex items-baseline gap-2">
              <Delta value={data.total_gain ?? 0} digits={0} />
              <Delta value={((data.total_gain ?? 0) / totalCost) * 100} percent className="text-base" />
            </span>
          </StatCard>
        )}
        {/* Only once a ledger exists. Without trades this would be a confident 0,
            which claims "you have banked nothing" rather than "nothing recorded". */}
        {(data.ledger_portfolios ?? 0) > 0 && (
          <StatCard title="已实现盈亏" hint={realizedHint(data.realized_skipped_codes)}>
            <Delta value={data.realized_pnl ?? 0} digits={0} />
          </StatCard>
        )}
        {/* The server withholds total_pnl whenever either half is unknown, so the
            card disappears with it rather than falling back to a 0 that would
            read as break-even. */}
        {data.total_pnl != null && (
          <StatCard title="累计总盈亏" hint={totalPnLHint(data)}>
            <Delta value={data.total_pnl} digits={0} />
          </StatCard>
        )}
        {/* Fees only ever appeared one row at a time. The total is the answer to
            「am I trading too much」, and the hint has to say it is already inside
            已实现盈亏 — otherwise it reads as another deduction. */}
        {(data.ledger_portfolios ?? 0) > 0 && (
          <StatCard title="手续费合计" hint={feeHint(data)}>
            <span className="text-2xl font-bold tabular-nums text-foreground">
              {(data.fee_total ?? 0).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}
            </span>
          </StatCard>
        )}
      </div>

      {/* A failed ledger read hides the banked card, the total and the per-code
          ranking all at once, which otherwise looks identical to an account that
          has never recorded a trade. */}
      {data.ledger_error ? (
        <p className="text-sm text-muted-foreground">
          {data.ledger_error} ·{' '}
          <button type="button" className="text-primary hover:underline" onClick={() => refetch()}>重试</button>
        </p>
      ) : null}

      <CountStrip
        items={[
          { label: '组合', value: data.portfolio_count, to: '/portfolios' },
          ...(archivedCount > 0
            ? [{ label: '已归档', value: archivedCount, to: '/portfolios', suffix: '本' }]
            : []),
          { label: '近 7 天分析', value: data.recent_analysis_count, suffix: '次' },
          { label: '未读通知', value: data.unread_notifications, to: '/notifications' },
          { label: '活跃告警', value: data.active_alert_count, to: '/alerts', suffix: '条规则' },
        ]}
      />

      {(data.asset_trend?.length ?? 0) >= 2 && (
        <Suspense fallback={<Skeleton className="h-56 w-full" />}>
          <AssetTrendCard points={data.asset_trend} />
        </Suspense>
      )}

      {/* Below the fold and lazy like the rest: it re-uses the portfolios query the
          page already makes, so the only new cost is the chunk. */}
      {data.portfolio_count > 0 && holdings.length > 0 && (
        <Suspense fallback={<Skeleton className="h-56 w-full" />}>
          <AccountHoldingsCard />
        </Suspense>
      )}

      {/* Only once there is something to classify, and lazily: the mix resolves
          fund disclosures upstream, and the overview above it must not wait. */}
      {data.portfolio_count > 0 && holdings.length > 0 && (
        <Suspense fallback={<Skeleton className="h-56 w-full" />}>
          <IndustryMixCard />
        </Suspense>
      )}

      {/* Only once some book has a ledger, and lazily below the overview: the
          ranking is a whole-account amortization walk, and nothing above it
          should wait for one. */}
      {(data.ledger_portfolios ?? 0) > 0 && (
        <Suspense fallback={<Skeleton className="h-56 w-full" />}>
          <CodePnLCard />
        </Suspense>
      )}

      {/* 需要关注 */}
      <Card data-testid="attention-card" className={attention > 0 ? 'border-primary/40' : undefined}>
        <CardHeader className="pb-2 flex-row items-center gap-2">
          <BellRing className="h-4 w-4 text-primary" />
          <CardTitle className="text-base">需要关注</CardTitle>
        </CardHeader>
        <CardContent className="text-sm text-muted-foreground">
          {attention === 0 ? (
            <p>暂无待办，一切就绪。</p>
          ) : (
            <ul className="space-y-1">
              {data.unread_notifications > 0 && <li>· <Link className="text-primary hover:underline" to="/notifications">处理 {data.unread_notifications} 条未读通知</Link></li>}
              {/* The backend caps both preview lists at 5, so a filtered count
                  that still reaches 5 means "at least 5" — a bare 5 reads as an
                  exact total that never grows no matter how many there are. */}
              {freshAlerts > 0 && <li>· <Link className="text-primary hover:underline" to="/alert-events">核对近 48 小时的 {previewCount(freshAlerts)} 条告警</Link></li>}
              {failedReports > 0 && <li>· <Link className="text-primary hover:underline" to="/report-runs">排查 {previewCount(failedReports)} 份报表生成失败</Link></li>}
              {deadAlerts > 0 && <li>· <Link className="text-primary hover:underline" to="/alerts">{deadAlerts} 条告警规则所属组合已归档，不会再触发</Link></li>}
              {brokenJobs.map((j) => (
                <li key={j.id}>
                  ·{' '}
                  <Link className="text-primary hover:underline" to={`/schedules/${j.id}`}>
                    定时任务「{j.name}」已连续 {j.last_run_streak} 次失败
                  </Link>
                </li>
              ))}
              {/* Money the app is not counting anywhere: a buy in the ledger that was
                  never added to the holdings is invisible to the total, the industry
                  mix and every alert. The panel that fixes it is one click away. */}
              {unlisted > 0 && (
                <li>
                  ·{' '}
                  <Link
                    className="text-primary hover:underline"
                    to={
                      data.unlisted_book_id
                        ? `/portfolios/${data.unlisted_book_id}?mark=1`
                        : '/portfolios'
                    }
                  >
                    有 {unlisted} 个标的买过但没记进持仓
                    {data.unlisted_book_name ? `（${data.unlisted_book_name}）` : ''}
                  </Link>
                  ——记流水不会自动改持仓，它们现在不计入总资产、行业分布和告警。
                </li>
              )}
              {/* Straight to the panel that fixes it, on the book that needs it: a
                  link to the list leaves the reader searching for which one and
                  then for a folded section. */}
              {staleHoldings && (
                <li>
                  ·{' '}
                  <Link
                    className="text-primary hover:underline"
                    to={
                      data.stalest_book_id
                        ? `/portfolios/${data.stalest_book_id}?mark=1`
                        : '/portfolios'
                    }
                  >
                    {data.stalest_book_name
                      ? `「${data.stalest_book_name}」的持仓金额已有 ${data.holdings_age_days} 天没更新`
                      : `持仓金额已有 ${data.holdings_age_days} 天没更新`}
                  </Link>
                  ——金额是手工录入的，不会自己跟着行情走，上面的总资产还是那天的数。
                </li>
              )}
            </ul>
          )}
        </CardContent>
      </Card>

      {movers.gainers.length > 0 || movers.losers.length > 0 ? (
        <Card data-testid="movers-card">
          <CardHeader className="pb-2 flex-row items-center gap-2">
            <TrendingUp className="h-4 w-4 text-muted-foreground" />
            <CardTitle className="text-base">今日异动</CardTitle>
          </CardHeader>
          <CardContent className="grid grid-cols-1 gap-4 text-sm sm:grid-cols-2">
            {([['领涨', movers.gainers], ['领跌', movers.losers]] as const).map(([label, list]) => (
              <div key={label} className="space-y-1">
                <p className="text-xs text-muted-foreground">{label}</p>
                {list.length === 0 ? <p className="text-muted-foreground">—</p> : null}
                {list.map((m) => (
                  <div key={m.code} className="flex items-center justify-between gap-2">
                    <Link
                      to={`/quick-analyze?code=${encodeURIComponent(m.code)}`}
                      className="min-w-0 truncate text-foreground hover:text-primary"
                    >
                      {quoteName(m.code)}
                      <span className="ml-1 text-xs text-muted-foreground">{m.code}</span>
                    </Link>
                    <span className="flex shrink-0 items-center gap-2">
                      <Delta value={m.pnl} digits={0} />
                      <Delta value={m.pct} percent className="text-xs" />
                    </span>
                  </div>
                ))}
              </div>
            ))}
          </CardContent>
        </Card>
      ) : null}

      <HoldingNewsCard />

      <DigestTeaser />

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-4">
        <Card>
          <CardHeader className="flex-row items-center gap-2"><Bell className="h-4 w-4 text-muted-foreground" /><CardTitle className="text-base">最新通知</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.latest_notifications.length === 0 && <InlineEmpty hint="暂无通知，有告警或报表结果时会出现在这里。" />}
            {data.latest_notifications.map((n) => (
              <div key={n.id} className="border-b border-border pb-1">
                <p className="text-foreground">{n.title}</p>
                <p className="text-xs text-muted-foreground">{formatDateTime(n.created_at)}</p>
              </div>
            ))}
            <CardAction to="/notifications">查看全部 →</CardAction>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center gap-2"><BellRing className="h-4 w-4 text-muted-foreground" /><CardTitle className="text-base">最近告警</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.recent_alert_events.length === 0 && (
              <InlineEmpty
                hint="近期没有触发过告警。"
                action={<CardAction to="/alerts">管理告警规则 →</CardAction>}
              />
            )}
            {/* A message with no rule beside it leaves "which of my rules was that"
                as the first question, and the answer was two pages away. */}
            {data.recent_alert_events.map((e) => (
              <div key={e.id} className="border-b border-border pb-1">
                <p className="text-foreground">{e.message}</p>
                <p className="text-xs text-muted-foreground">
                  {formatDateTime(e.fired_at)}
                  {e.rule_name ? (
                    <>
                      {' · '}
                      {e.rule_id ? (
                        <Link to={`/alert-events?rule=${e.rule_id}`} className="hover:underline">
                          {e.rule_name}
                        </Link>
                      ) : (
                        e.rule_name
                      )}
                    </>
                  ) : null}
                </p>
              </div>
            ))}
            <CardAction to="/alert-events">查看全部 →</CardAction>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center gap-2"><CalendarClock className="h-4 w-4 text-muted-foreground" /><CardTitle className="text-base">即将执行</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.upcoming_jobs.length === 0 && (
              <InlineEmpty
                hint="没有启用中的定时任务。"
                action={<CardAction to="/schedules/new">新建一个 →</CardAction>}
              />
            )}
            {data.upcoming_jobs.map((j) => (
              <div key={j.id} className="border-b border-border pb-1">
                <p className="text-foreground">{j.name}</p>
                <p className="text-xs text-muted-foreground">
                  <span title={j.cron_expr}>{describeCron(j.cron_expr) ?? j.cron_expr}</span>
                  {j.next_run_at ? ` · 下次 ${formatDateTime(j.next_run_at)}` : ''}
                  {/* 下次 without 上次结果 reads as a promise the job has not been
                      keeping. */}
                  {j.last_run_status && j.last_run_status !== 'completed' ? (
                    <span className={runStatusClass(j.last_run_status) || undefined}>
                      {` · 上次${runStatusLabel(j.last_run_status)}`}
                    </span>
                  ) : null}
                </p>
              </div>
            ))}
            <CardAction to="/schedules">查看全部 →</CardAction>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center gap-2"><FileText className="h-4 w-4 text-muted-foreground" /><CardTitle className="text-base">最近报表</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.recent_reports.length === 0 && (
              <InlineEmpty
                hint="还没有生成过报表。"
                action={<CardAction to="/reports">配置报表模板 →</CardAction>}
              />
            )}
            {data.recent_reports.map((r) => (
              <div key={r.id} className="flex items-center justify-between border-b border-border pb-1">
                <span className="text-foreground">{r.output_format.toUpperCase()} · {formatDateTime(r.generated_at)}</span>
                {/* Inside a justify-between row, so it keeps its own width and
                    only grows in height. */}
                {r.status === 'completed' && (
                  <CardAction className="max-md:w-auto" onClick={() => void openDownload(downloadUrl(r.id))}>
                    下载
                  </CardAction>
                )}
              </div>
            ))}
            <CardAction to="/reports">报表中心 →</CardAction>
          </CardContent>
        </Card>
      </div>

      <div className="flex gap-3">
        <Link to="/portfolios" className="inline-flex items-center gap-2 text-sm text-primary hover:underline"><Briefcase className="h-4 w-4" /> 管理组合</Link>
      </div>
    </div>
  )
}
