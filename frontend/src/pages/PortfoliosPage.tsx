import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Briefcase, Download, Plus, Upload } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { useConfirm } from '@/components/ui/dialog'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { CheckboxField } from '@/components/ui/checkbox'
import { EmptyState, ErrorState, PageHeader } from '@/components/states'
import { Delta } from '@/components/Delta'
import { backupUrl, listPortfolios, restoreBackup, RISK_LABELS, type RiskProfile } from '@/lib/portfolio-api'
import { compareRow, sharedCodes } from '@/lib/portfolio-compare'
import { bookDayPnL } from '@/lib/day-pnl'
import { allTradesExportUrl, listRealizedByPortfolio } from '@/lib/trade-api'
import { useQuotesByCode } from '@/lib/use-quotes'
import { formatAmount, formatMoney } from '@/lib/format-number'
import { getApiErrorMessage } from '@/lib/api'
import { cn } from '@/lib/utils'
import { openDownload } from '@/lib/auth-token'
import { useIsMobile } from '@/hooks/use-mobile'
import { ListSkeleton } from '@/mobile/ListSkeleton'
import { PortfolioList } from '@/mobile/PortfolioList'
import { PortfolioCompare } from '@/mobile/PortfolioCompare'
import { FormError } from '@/components/ui/form-error'

/** How many books a phone can put side by side before a column stops being readable. */
const MOBILE_COMPARE_MAX = 3

export function PortfoliosPage() {
  const isMobile = useIsMobile()
  const { data, isLoading, isError, error, refetch } = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })
  const [comparing, setComparing] = useState<string[]>([])
  // Selection is a mode on a phone: a checkbox on every row would cost the
  // reading view 28px per book for something used occasionally. On a desktop the
  // checkbox lives in the corner of each card and there is no mode at all.
  const [picking, setPicking] = useState(false)
  const [showArchived, setShowArchived] = useState(false)
  const [restoreNote, setRestoreNote] = useState('')
  const [restoreError, setRestoreError] = useState('')
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()

  const restore = useMutation({
    mutationFn: restoreBackup,
    onSuccess: (r) => {
      setRestoreError('')
      const skipped = r.skipped.length ? `，跳过 ${r.skipped.length} 项` : ''
      setRestoreNote(
        `已恢复：组合 ${r.portfolios} · 观察名单 ${r.watchlists} · 告警 ${r.alerts} · 流水 ${r.trades}` +
          ` · 报表模板 ${r.report_templates ?? 0} · 定时任务 ${r.schedules ?? 0}${skipped}`,
      )
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
      queryClient.invalidateQueries({ queryKey: ['watchlists'] })
      queryClient.invalidateQueries({ queryKey: ['alerts'] })
      // Ledgers landed on freshly created portfolios, so any open 交易流水 tab is
      // showing a book that no longer matches the server.
      queryClient.invalidateQueries({ queryKey: ['trades'] })
      queryClient.invalidateQueries({ queryKey: ['report-templates'] })
      queryClient.invalidateQueries({ queryKey: ['schedules'] })
    },
    onError: (err) => setRestoreError(getApiErrorMessage(err)),
  })

  // Restore only ever adds, so the risk is duplicates rather than data loss —
  // still worth a confirm before it lands in a live account.
  const onRestoreFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file) return
    setRestoreNote('')
    let parsed: unknown
    try {
      parsed = JSON.parse(await file.text())
    } catch {
      setRestoreError('这不是有效的备份文件（JSON 解析失败）')
      return
    }
    if (!parsed || typeof parsed !== 'object' || !('version' in parsed)) {
      setRestoreError('这不是有效的备份文件（缺少 version 字段）')
      return
    }
    const ok = await confirm({
      title: '从备份恢复？',
      description:
        '恢复只会新增，不会覆盖或删除现有数据。如果账号里已有同样的组合，会出现重复。' +
        '定时任务会按备份里的启用状态恢复——原来开着的会重新开始按时运行。',
      confirmLabel: '开始恢复',
    })
    if (!ok) return
    setRestoreError('')
    restore.mutate(parsed)
  }

  // One live quote per distinct code across all portfolios (best-effort, no
  // retry) so each card can show an estimated day P&L.
  const codes = useMemo(
    () => Array.from(new Set((data ?? []).flatMap((p) => p.holdings.map((h) => h.code)))),
    [data],
  )
  const quoteByCode = useQuotesByCode(codes)

  // One request for every book's banked P&L. It is the only figure on a card that
  // cannot be re-derived from the rest of it, and it renders as it arrives so a
  // slow ledger scan never holds up the list itself.
  const { data: realized } = useQuery({ queryKey: ['trades', 'realized'], queryFn: listRealizedByPortfolio })
  const realizedById = useMemo(
    () => new Map((realized ?? []).map((item) => [item.portfolio_id, item])),
    [realized],
  )

  // Archived books are hidden by default but counted out loud: hiding them
  // silently leaves someone hunting for a book they know they created.
  const archivedCount = (data ?? []).filter((p) => p.archived_at).length
  const visible = (data ?? []).filter((p) => showArchived || !p.archived_at)

  const toggleCompare = (id: string) =>
    setComparing((cur) => (cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id]))
  const selected = (data ?? []).filter((p) => comparing.includes(p.id))
  const rows = selected.map((p) => compareRow(p, quoteByCode))
  const overlap = sharedCodes(selected)
  // Beyond three the transposed columns are ~70px, which is not enough for a
  // money figure — so the phone says to drop one rather than render something
  // illegible. The desktop table scrolls and has no such limit.
  const compareOverflow = isMobile && rows.length > MOBILE_COMPARE_MAX

  return (
    <div className="space-y-5">
      {confirmDialog}
      <PageHeader
        title="组合"
        actions={
          <>
            {/* Comparison was unreachable on a phone: the checkbox that feeds it
                lives in the corner of a desktop card, and the phone list has no
                cards. This is the way in. */}
            {isMobile && (
              <Button
                variant={picking ? 'default' : 'outline'}
                onClick={() => {
                  setPicking((v) => !v)
                  if (picking) setComparing([])
                }}
              >
                {picking ? '完成对比' : '对比组合'}
              </Button>
            )}
            {/* Per-portfolio export is no use as a backup of an account with
                several books. A backup nobody can enumerate is one nobody can
                rely on, so the title names exactly what is in the file — and
                what is not. */}
            <Button
              variant="outline"
              title="含组合与持仓、交易流水、观察名单、告警规则、报表模板、定时任务。不含已生成的报表文件、分析记录、快照与通知——那些可以重新跑出来。"
              onClick={() => void openDownload(backupUrl())}
            >
              <Download className="h-4 w-4" /> 导出备份
            </Button>
            {/* The backup is JSON for restoring; this is a spreadsheet for
                reading. Per book it was one download each. */}
            <Button variant="outline" onClick={() => void openDownload(allTradesExportUrl())}>
              <Download className="h-4 w-4" /> 导出全部流水
            </Button>
            <Button asChild variant="outline">
              {/* The input is sr-only, so its focus ring lands in a 1px clipped
                    box; the label has to show it instead. */}
              <label className="cursor-pointer rounded-md focus-within:ring-2 focus-within:ring-ring focus-within:ring-offset-2">
                <Upload className="h-4 w-4" /> {restore.isPending ? '恢复中…' : '恢复备份'}
                <input
                  type="file"
                  accept="application/json,.json"
                  aria-label="恢复备份"
                  className="sr-only"
                  onChange={onRestoreFile}
                  disabled={restore.isPending}
                />
              </label>
            </Button>
            <Button asChild>
              <Link to="/portfolios/new">
                <Plus className="h-4 w-4" /> 新建组合
              </Link>
            </Button>
          </>
        }
      />

      {restoreNote && <p className="text-sm text-muted-foreground">{restoreNote}</p>}
      <FormError error={restoreError} />

      {/* A phone waits in the shape of the list it is waiting for; the desktop's
          card grid has no shape worth imitating in grey. */}
      {isLoading && (isMobile
        ? <ListSkeleton rows={4} label="正在加载组合" />
        : <Skeleton className="h-32 w-full" />)}
      {isError && <ErrorState error={error} onRetry={() => refetch()} />}

      {/* Judged by the rows that actually render, not by the whole response:
          archive every book and data.length is still non-zero, so the page went
          blank with nothing on it but the 显示已归档 toggle and no word on why.
          Every book archived is also not the same as never having had one —
          telling someone with retired books to create their first one hides
          their history behind a message that is simply wrong. */}
      {data && visible.length === 0 && (
        archivedCount > 0 ? (
          <EmptyState
            icon={<Briefcase className="h-8 w-8" />}
            title="在用的组合都已归档"
            hint={`已归档的 ${archivedCount} 本还留着持仓和流水，点下面的「显示已归档」就能展开。`}
          />
        ) : (
          <EmptyState icon={<Briefcase className="h-8 w-8" />} title="还没有组合。点击「新建组合」开始。" />
        )
      )}

      {/* Transposed on a phone: eight columns at minWidth={640} put 今日, 已实现
          and 合计盈亏 — the columns anyone opens a comparison for — off a 390px
          screen. See mobile/PortfolioCompare for why it is not a row per book. */}
      {isMobile && rows.length >= 2 && (
        compareOverflow ? (
          <p className="rounded-md border border-border bg-muted/40 px-3 py-2 text-sm text-muted-foreground">
            手机上一次最多对比 {MOBILE_COMPARE_MAX} 个组合，再多每一列就窄到读不出金额了。
            现在选了 {rows.length} 个，去掉 {rows.length - MOBILE_COMPARE_MAX} 个再看。
          </p>
        ) : (
          <PortfolioCompare
            rows={rows}
            sharedCodes={overlap}
            dayPnLBy={(id) => {
              const row = rows.find((r) => r.id === id)!
              return { pnl: row.dayPnL, pct: row.dayPct }
            }}
            realizedBy={(id) => realizedById.get(id)?.realized_pnl}
            totalBy={(id) => realizedById.get(id)?.total_pnl}
          />
        )
      )}

      {!isMobile && rows.length >= 2 && (
        <Card>
          <CardHeader className="flex-row items-center justify-between gap-2">
            <CardTitle className="text-base">对比 {rows.length} 个组合</CardTitle>
            <Button variant="outline" size="sm" onClick={() => setComparing([])}>清除对比</Button>
          </CardHeader>
          <CardContent>
            <DataTable minWidth={640}>
              <TableHeader>
                <TableRow className="text-left text-muted-foreground">
                  <TableHead>组合</TableHead>
                  <TableHead className="text-right tabular-nums">总资产</TableHead>
                  <TableHead className="text-right tabular-nums">持仓</TableHead>
                  <TableHead className="text-right tabular-nums">现金占比</TableHead>
                  <TableHead className="text-right tabular-nums">最大持仓</TableHead>
                  <TableHead className="text-right tabular-nums">今日</TableHead>
                  <TableHead className="text-right tabular-nums">已实现</TableHead>
                  <TableHead className="text-right tabular-nums">合计盈亏</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((r) => (
                  <TableRow key={r.id}>
                    <TableCell className="font-medium">
                      <Link to={`/portfolios/${r.id}`} className="hover:underline">{r.name}</Link>
                      <span className="ml-2 text-xs text-muted-foreground">{RISK_LABELS[r.riskProfile as RiskProfile]}</span>
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{formatAmount(r.totalAssets)}</TableCell>
                    <TableCell className="text-right tabular-nums text-muted-foreground">{r.holdingsCount}</TableCell>
                    <TableCell className="text-right tabular-nums text-muted-foreground">{r.cashPct == null ? '—' : `${r.cashPct.toFixed(1)}%`}</TableCell>
                    <TableCell className="text-right tabular-nums text-muted-foreground">{r.topWeight == null ? '—' : `${r.topCode} ${r.topWeight.toFixed(1)}%`}</TableCell>
                    <TableCell className="text-right tabular-nums">
                      {r.dayPnL == null ? <span className="text-muted-foreground">—</span> : (
                        <span className="flex items-center justify-end gap-2">
                          <Delta value={r.dayPnL} digits={0} />
                          {r.dayPct != null ? <Delta value={r.dayPct} percent digits={1} className="text-xs" /> : null}
                        </span>
                      )}
                    </TableCell>
                    {/* Both come from the request the cards already make, and
                        both are withheld by the server where a half is unknown —
                        an em dash, never a 0 that would read as break-even. */}
                    <TableCell className="text-right tabular-nums">
                      {realizedById.get(r.id)?.realized_pnl == null ? (
                        <span className="text-muted-foreground" title="这本账还没有交易流水">—</span>
                      ) : (
                        <Delta value={realizedById.get(r.id)!.realized_pnl!} digits={0} />
                      )}
                    </TableCell>
                    <TableCell className="text-right tabular-nums">
                      {realizedById.get(r.id)?.total_pnl == null ? (
                        <span className="text-muted-foreground" title="已实现或浮盈有一半算不出来，就没有合计">—</span>
                      ) : (
                        <Delta value={realizedById.get(r.id)!.total_pnl!} digits={0} />
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </DataTable>
            <p className="mt-3 text-xs text-muted-foreground">
              共同持仓：{overlap.length ? overlap.join('、') : '无'}
            </p>
          </CardContent>
        </Card>
      )}

      {archivedCount > 0 && (
        <button
          type="button"
          onClick={() => setShowArchived((v) => !v)}
          className="text-sm text-muted-foreground underline underline-offset-4 hover:text-foreground"
        >
          {showArchived ? `隐藏已归档的 ${archivedCount} 本` : `显示已归档 ${archivedCount} 本`}
        </button>
      )}

      {/* One row per book on a phone; the card grid below is the desktop's. The
          cards carry nine figures each, which is a screen and a half per book on
          a 390px viewport — see mobile/PortfolioList for what a row keeps. */}
      {isMobile ? (
        <PortfolioList
          portfolios={visible}
          dayPnLOf={(p) => bookDayPnL(p.holdings, quoteByCode)}
          comparing={picking ? comparing : null}
          onToggleCompare={toggleCompare}
        />
      ) : (
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
        {visible.map((p) => {
          const dayPnL = bookDayPnL(p.holdings, quoteByCode)
          const banked = realizedById.get(p.id)
          return (
          <div key={p.id} className="relative">
            {/* Outside the Link: ticking a box must not navigate away. */}
            {/* The row cannot grow to 44px here — it is pinned over the card's
                own header — so padding does the same job: the target is the label
                plus its padding, which is what a finger lands on. */}
            <CheckboxField
              className="absolute right-1 top-1 z-10 gap-1 p-2 text-xs text-muted-foreground max-md:min-h-0"
              aria-label={`对比 ${p.name}`}
              checked={comparing.includes(p.id)}
              onChange={() => toggleCompare(p.id)}
              label="对比"
            />
            <Link to={`/portfolios/${p.id}`}>
            <Card className={cn('transition-colors hover:border-border', p.archived_at && 'opacity-70')}>
              <CardHeader className="flex-row items-center justify-between gap-2 pr-20">
                <CardTitle className="min-w-0 truncate" title={p.name}>{p.name}</CardTitle>
                {RISK_LABELS[p.risk_profile] ? (
                  <span className="shrink-0 rounded-full border border-border bg-muted px-2 py-0.5 text-xs text-muted-foreground">
                    {RISK_LABELS[p.risk_profile]}
                  </span>
                ) : null}
              </CardHeader>
              <CardContent>
                {p.archived_at ? (
                  <p className="mb-1 text-xs text-muted-foreground">{p.archived_at.slice(0, 10)} 归档</p>
                ) : null}
                <p className="text-sm text-muted-foreground">{p.description || '无描述'}</p>
                <p className="mt-2 text-xs text-muted-foreground">
                  {p.holdings_count} 个持仓 · 持仓 {formatMoney(p.invested_amount)} · 现金 {formatMoney(p.cash_amount)}
                </p>
                {dayPnL != null ? (
                  <p className="mt-1 flex items-center gap-1 text-xs text-muted-foreground">
                    今日 <Delta value={dayPnL} digits={0} />
                  </p>
                ) : null}
                {/* Every book gets an entry now, with each figure absent where it
                    is unknown — so each line keys off its own field rather than
                    the entry, or a book with no ledger would read "已实现 0". */}
                {banked?.realized_pnl != null ? (
                  <p className="mt-1 flex flex-wrap items-center gap-1 text-xs text-muted-foreground">
                    已实现 <Delta value={banked.realized_pnl} digits={0} />
                    <span>· {banked.trade_count} 条流水</span>
                    {banked.skipped_codes?.length ? (
                      <span title="这些代码卖出时没记份额，成本无法摊销">不含 {banked.skipped_codes.join('、')}</span>
                    ) : null}
                  </p>
                ) : null}
                {banked?.unrealized_pnl != null ? (
                  <p className="mt-1 flex flex-wrap items-center gap-1 text-xs text-muted-foreground">
                    浮盈 <Delta value={banked.unrealized_pnl} digits={0} />
                    {banked.total_pnl != null ? (
                      <>
                        <span>· 合计</span>
                        <Delta value={banked.total_pnl} digits={0} />
                      </>
                    ) : null}
                    {banked.uncosted_amount ? (
                      <span title="这些持仓没记成本，浮盈算不进去">
                        未覆盖 {formatMoney(banked.uncosted_amount)}
                      </span>
                    ) : null}
                  </p>
                ) : null}
              </CardContent>
            </Card>
            </Link>
          </div>
          )
        })}
      </div>
      )}
    </div>
  )
}
