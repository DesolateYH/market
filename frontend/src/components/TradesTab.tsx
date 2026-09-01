import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Pencil, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useConfirm } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { EmptyState, ErrorState } from '@/components/states'
import { Delta } from '@/components/Delta'
import { TradeImportCard } from '@/components/TradeImportCard'
import { Section } from '@/components/Section'
import { useIsMobile } from '@/hooks/use-mobile'
import { CodeBasisList, TradeList, YearlyRealizedList } from '@/mobile/TradeList'
import {
  applyCostBasis,
  createTrade,
  deleteTrade,
  listTrades,
  TRADE_SIDE_LABEL,
  updateTrade,
  type CodeBasis,
  type Trade,
  type TradeInput,
  type TradeSide,
} from '@/lib/trade-api'
import { formatAmount, formatMoney } from '@/lib/format-number'
import { getApiErrorMessage, isConflictError } from '@/lib/api'
import { getPortfolio } from '@/lib/portfolio-api'
import { resolveSecurityName } from '@/lib/security-name-api'
import { FormError } from '@/components/ui/form-error'

const SIDES: TradeSide[] = ['buy', 'sell', 'dividend']

/**
 * How many ledger rows to render at once. The cap is 5000 per portfolio, and a
 * table that renders all of them makes the tab unusable long before the cap —
 * every keystroke in the form above re-renders the lot.
 */
const TRADE_PAGE_SIZE = 50

/**
 * Today in the browser's own zone. toISOString() would give the UTC day, so a CN
 * user recording an evening trade before 08:00 UTC would get yesterday's date
 * pre-filled — and the backend accepts it, because yesterday is a valid past date.
 */
function todayLocal(): string {
  const now = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`
}

const sideClass: Record<TradeSide, string> = {
  buy: 'text-(--up)',
  sell: 'text-(--down)',
  dividend: 'text-muted-foreground',
}

function emptyForm(side: TradeSide = 'buy') {
  return { side, code: '', name: '', trade_date: todayLocal(), amount: '', shares: '', fee: '', note: '' }
}

/**
 * Fills the form from an existing row. Shares and fee become '' when absent
 * rather than '0': the empty box is what the ledger reads as "not recorded", and
 * showing 0 would make an edit silently assert a share count of zero.
 */
function formFromTrade(trade: Trade) {
  return {
    side: trade.side,
    code: trade.code,
    name: trade.name ?? '',
    trade_date: trade.trade_date,
    amount: String(trade.amount),
    shares: trade.shares == null ? '' : String(trade.shares),
    fee: trade.fee ? String(trade.fee) : '',
    note: trade.note ?? '',
  }
}

/**
 * Fills the name box from the code, but never over something the user typed.
 *
 * The name is a stored field here, not a hint: a ledger row saved without one
 * shows a bare 005827 in every table it appears in, and the roll-up loses the
 * only human-readable label it has. Debounced so a six-digit code is one
 * request rather than six, and re-checked at apply time so a slow response
 * cannot land on a box that has since been typed into or a different code.
 */
function useResolvedName(
  code: string,
  apply: (resolve: (current: { code: string; name: string }) => string) => void,
) {
  useEffect(() => {
    const trimmed = code.trim()
    if (!trimmed) return
    let cancelled = false
    const timer = setTimeout(() => {
      resolveSecurityName(trimmed.toUpperCase())
        .then((name) => {
          if (cancelled || !name) return
          apply((current) => (current.code.trim() === trimmed && current.name === '' ? name : current.name))
        })
        .catch(() => {})
    }, 500)
    return () => {
      cancelled = true
      clearTimeout(timer)
    }
    // apply is a stable setState wrapper; re-running on it would refire per keystroke.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [code])
}

export function TradesTab({ portfolioId }: { portfolioId: string }) {
  const queryClient = useQueryClient()
  const isMobile = useIsMobile()
  const { confirm, confirmDialog } = useConfirm()
  const [form, setForm] = useState(emptyForm())
  // The id being corrected, or null when the form is filing a new row.
  const [editingId, setEditingId] = useState<string | null>(null)
  // Filters narrow the listing only. Every derived total above it stays over the
  // whole ledger: a 已实现盈亏 that moved when you filtered by code would be a
  // different number wearing the same label.
  const [codeFilter, setCodeFilter] = useState('')
  const [sideFilter, setSideFilter] = useState('')
  const [yearFilter, setYearFilter] = useState('')
  const [visibleRows, setVisibleRows] = useState(TRADE_PAGE_SIZE)
  const [error, setError] = useState('')
  const { data, isLoading, isError, error: ledgerError, refetch } = useQuery({
    queryKey: ['trades', portfolioId],
    queryFn: () => listTrades(portfolioId),
  })
  // Same key the detail page uses, so this is served from cache rather than
  // being a second request.
  const portfolio = useQuery({
    queryKey: ['portfolio', portfolioId],
    queryFn: () => getPortfolio(portfolioId),
  })

  useResolvedName(form.code, (resolve) => setForm((current) => ({ ...current, name: resolve(current) })))

  // The prefix, not ['trades', portfolioId]: the detail page's summary bar reads
  // this book's key, but the portfolio list reads an account-wide roll-up under
  // ['trades','realized'] that is derived from this same ledger. Invalidating
  // only this book left that list showing the total from before the edit for the
  // next 30 seconds. The dashboard's 已实现盈亏 card is handled globally — see the
  // mutation cache in lib/query-client.
  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ['trades'] })
  }

  const formPayload = (): TradeInput => ({
    code: form.code,
    name: form.name || undefined,
    side: form.side,
    trade_date: form.trade_date,
    amount: Number(form.amount),
    // An empty share box means "not recorded", which the ledger keeps distinct
    // from zero — sending 0 would be a real share count. On an edit it also has
    // to be an explicit null: omitted, the stored count would survive the edit.
    shares: form.shares.trim() === '' ? null : Number(form.shares),
    fee: form.fee.trim() === '' ? 0 : Number(form.fee),
    note: form.note || undefined,
  })

  // The server refuses a row the ledger already holds with a 409 rather than
  // writing it, so the duplicate check lives in one place and covers every caller.
  // Here it becomes a question: two buys of the same amount on the same day are
  // legitimate, so the answer is the user's, not the client's.
  const confirmDuplicate = async (err: unknown): Promise<boolean> => {
    if (!isConflictError(err)) return false
    return confirm({
      title: '这本账里已经有一笔一模一样的流水',
      description: `${getApiErrorMessage(err)}\n\n确认再记一笔？两笔都会算进成本和已实现盈亏。`,
      confirmLabel: '还是要记',
    })
  }

  const create = useMutation({
    mutationFn: (allowDuplicate: boolean) =>
      createTrade(portfolioId, { ...formPayload(), allow_duplicate: allowDuplicate || undefined }),
    onSuccess: () => {
      toast.success('已记一笔流水')
      // Keep the side so a batch of buys stays a batch of buys.
      setForm(emptyForm(form.side))
      setError('')
      invalidate()
    },
    onError: (err) => {
      void confirmDuplicate(err).then((agreed) => {
        if (agreed) create.mutate(true)
        else if (!isConflictError(err)) setError(getApiErrorMessage(err))
      })
    },
  })

  // Correcting in place rather than delete-and-retype: a re-entered row lands at
  // the end of the insertion order, and that order is the only tie-break for
  // amortizing a same-day sale against the buy that funded it.
  const update = useMutation({
    mutationFn: ({ id, allowDuplicate }: { id: string; allowDuplicate: boolean }) =>
      updateTrade(id, { ...formPayload(), allow_duplicate: allowDuplicate || undefined }),
    onSuccess: () => {
      toast.success('已保存修改')
      setEditingId(null)
      setForm(emptyForm())
      setError('')
      invalidate()
    },
    onError: (err, variables) => {
      void confirmDuplicate(err).then((agreed) => {
        if (agreed) update.mutate({ id: variables.id, allowDuplicate: true })
        else if (!isConflictError(err)) setError(getApiErrorMessage(err))
      })
    },
  })

  const del = useMutation({
    mutationFn: (id: string) => deleteTrade(id),
    onSuccess: invalidate,
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  const apply = useMutation({
    mutationFn: () => applyCostBasis(portfolioId),
    onSuccess: (result) => {
      const parts = [`已回填 ${result.applied} 个持仓的成本`]
      if (result.skipped?.length) parts.push(`${result.skipped.length} 个算不出成本，已跳过`)
      if (result.no_ledger?.length) parts.push(`${result.no_ledger.length} 个没有流水，保留原值`)
      toast.success(parts.join('；'))
      // The holdings themselves changed, so the overview tab and every place that
      // sums cost has to refetch — not just this tab.
      queryClient.invalidateQueries({ queryKey: ['portfolio', portfolioId] })
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
      invalidate()
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  const submit = () => {
    if (!form.code.trim()) {
      setError('请填写代码')
      return
    }
    if (form.amount.trim() === '' || !Number.isFinite(Number(form.amount)) || Number(form.amount) <= 0) {
      setError('金额必须大于 0（买还是卖由类型决定）')
      return
    }
    if (form.shares.trim() !== '' && !(Number(form.shares) > 0)) {
      setError('份额留空表示没记录；填了就必须大于 0')
      return
    }
    setError('')
    if (editingId) update.mutate({ id: editingId, allowDuplicate: false })
    else create.mutate(false)
  }

  const startEdit = (trade: Trade) => {
    setEditingId(trade.id)
    setForm(formFromTrade(trade))
    setError('')
    // The form is at the top of the tab and the ledger runs below it. On a
    // desktop both are usually on screen; on a phone the entry you tapped can be
    // several screens down, and a tap whose only effect is off-screen reads as a
    // tap that did nothing.
    if (isMobile) document.getElementById('trade-form')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }

  const askDelete = (trade: Trade) => void confirm({
    title: '删除这条流水？',
    description: '成本和已实现盈亏会随之重算。',
    confirmLabel: '删除',
    destructive: true,
  }).then((ok) => { if (ok) del.mutate(trade.id) })

  const cancelEdit = () => {
    setEditingId(null)
    setForm(emptyForm())
    setError('')
  }

  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (isError || !data) return <ErrorState error={ledgerError} onRetry={() => refetch()} />

  const { trades, basis } = data
  const skipped = basis.skipped_codes ?? []
  const reconciliation = reconcile(basis.by_code, portfolio.data?.holdings)
  // Years present in the ledger, newest first. Taken from the rows rather than
  // from basis.by_year, which only lists years that realized something — a year
  // of nothing but buys has trades to show and would be missing from the list.
  const years = Array.from(new Set(trades.map((t) => t.trade_date.slice(0, 4)).filter(Boolean))).sort().reverse()
  const filtered = trades.filter(
    (trade) =>
      (!codeFilter || trade.code === codeFilter) &&
      (!sideFilter || trade.side === sideFilter) &&
      (!yearFilter || trade.trade_date.startsWith(yearFilter)),
  )
  const shown = filtered.slice(0, visibleRows)
  const filtering = codeFilter !== '' || sideFilter !== '' || yearFilter !== ''

  return (
    <div className="space-y-4">
      {confirmDialog}
      {/* The id is what startEdit scrolls to on a phone — see there for why. */}
      <Card id="trade-form">
        <CardHeader>
          <CardTitle className="text-base">{editingId ? '编辑流水' : '记一笔'}</CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <div className="space-y-1">
              <Label htmlFor="trade-side">类型</Label>
              <Select
                id="trade-side"
                value={form.side}
                onChange={(e) => setForm({ ...form, side: e.target.value as TradeSide })}
              >
                {SIDES.map((side) => (
                  <option key={side} value={side}>{TRADE_SIDE_LABEL[side]}</option>
                ))}
              </Select>
            </div>
            <div className="space-y-1">
              <Label htmlFor="trade-code">代码</Label>
              <Input id="trade-code" value={form.code} onChange={(e) => setForm({ ...form, code: e.target.value })} placeholder="005827 或 600519.SH" />
            </div>
            <div className="space-y-1">
              <Label htmlFor="trade-name">名称（选填，按代码自动填）</Label>
              <Input id="trade-name" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
            </div>
            <div className="space-y-1">
              <Label htmlFor="trade-date">日期</Label>
              <Input id="trade-date" type="date" value={form.trade_date} onChange={(e) => setForm({ ...form, trade_date: e.target.value })} />
            </div>
            <div className="space-y-1">
              <Label htmlFor="trade-amount">{form.side === 'dividend' ? '到账金额' : '成交金额'}</Label>
              <Input id="trade-amount" inputMode="decimal" value={form.amount} onChange={(e) => setForm({ ...form, amount: e.target.value })} />
            </div>
            {form.side !== 'dividend' && (
              <div className="space-y-1">
                <Label htmlFor="trade-shares">份额（选填）</Label>
                <Input id="trade-shares" inputMode="decimal" value={form.shares} onChange={(e) => setForm({ ...form, shares: e.target.value })} />
              </div>
            )}
            {/* A dividend is modelled as cash and adds no shares. Recording a
                reinvested one here understates the share count, which then flows
                into 按行情更新金额 as a low amount — so the form has to say what to
                do instead, at the moment the choice is made. */}
            {form.side === 'dividend' && (
              <p className="text-xs text-muted-foreground sm:col-span-2">
                这里按<strong>现金分红</strong>记账，不增加份额。如果是<strong>红利再投</strong>，请改选「买入」：
                金额填分红额、份额填再投得到的份额，否则份额会少算。
              </p>
            )}
            <div className="space-y-1">
              <Label htmlFor="trade-fee">费用（选填）</Label>
              <Input id="trade-fee" inputMode="decimal" value={form.fee} onChange={(e) => setForm({ ...form, fee: e.target.value })} />
            </div>
            <div className="space-y-1">
              <Label htmlFor="trade-note">备注（选填）</Label>
              <Input id="trade-note" value={form.note} onChange={(e) => setForm({ ...form, note: e.target.value })} />
            </div>
          </div>
          <p className="text-xs text-muted-foreground">
            只买不卖时，成本由金额直接算出，份额可以不填。一旦有卖出，份额是摊销成本的唯一依据——缺了就只能显示「无法计算」，不会拿 0 顶替。
          </p>
          <FormError error={error} />
          <div className="flex flex-wrap gap-2">
            <Button onClick={submit} disabled={create.isPending || update.isPending}>
              {create.isPending || update.isPending ? '保存中…' : editingId ? '保存修改' : '记一笔'}
            </Button>
            {editingId && <Button variant="ghost" onClick={cancelEdit}>取消编辑</Button>}
          </div>
        </CardContent>
      </Card>

      {reconciliation && (
        <Card className="border-amber-500/40 bg-amber-500/5">
          <CardHeader className="pb-2"><CardTitle className="text-base">流水和持仓对不上</CardTitle></CardHeader>
          <CardContent className="space-y-1 text-sm text-muted-foreground">
            {reconciliation.notHeld.length > 0 && (
              <p>
                流水显示还持有 {reconciliation.notHeld.join('、')}，但组合持仓里没有这几个标的。
                要么是持仓忘了加，要么是清仓的那笔卖出还没记。
              </p>
            )}
            {reconciliation.noLedger.length > 0 && (
              <p>
                {reconciliation.noLedger.join('、')} 有持仓但没有任何流水，它们的成本仍然是手填的，
                「回填到持仓成本」不会动这几行。
              </p>
            )}
          </CardContent>
        </Card>
      )}

      <TradeImportCard
        portfolioId={portfolioId}
        onImported={() => {
          // A bulk import moves the derived basis, which the overview tab and the
          // list page both show — refetching only this tab would leave them stale.
          invalidate()
          queryClient.invalidateQueries({ queryKey: ['portfolio', portfolioId] })
        }}
      />

      {trades.length === 0 ? (
        <EmptyState
          title="还没有流水"
          hint="记录买入和卖出后，成本、已实现盈亏和净投入都会自己算出来，不用再手填成本。"
        />
      ) : (
        <>
          <div className="grid gap-3 sm:grid-cols-2">
            <Card>
              <CardHeader className="pb-2"><CardTitle className="text-sm text-muted-foreground">净投入</CardTitle></CardHeader>
              <CardContent>
                <p className="text-2xl font-bold tabular-nums">{formatMoney(basis.net_invested, 2)}</p>
                <p className="mt-1 text-xs text-muted-foreground">买入 + 费用 − 卖出 − 分红。只看现金，不需要份额，所以永远算得出来。</p>
                {/* Fees only ever showed up one row at a time. Saying they are already
                    inside 已实现盈亏 matters: otherwise it reads as a number to
                    subtract again. */}
                {basis.fee_total > 0 ? (
                  <p className="mt-1 text-xs text-muted-foreground">
                    其中累计费用 <span className="font-medium tabular-nums text-foreground">{formatMoney(basis.fee_total, 2)}</span>
                    ——已经算进上面的净投入和已实现盈亏里了，这里单列只是让它别一直藏在每一行里。
                  </p>
                ) : null}
              </CardContent>
            </Card>
            <Card>
              <CardHeader className="pb-2"><CardTitle className="text-sm text-muted-foreground">已实现盈亏</CardTitle></CardHeader>
              <CardContent>
                <p className="text-2xl font-bold tabular-nums"><Delta value={basis.realized_pnl} digits={2} /></p>
                <p className="mt-1 text-xs text-muted-foreground">
                  {skipped.length > 0
                    ? `不含 ${skipped.length} 个无法摊销成本的标的（${skipped.join('、')}）`
                    : '卖出所得减去摊销成本，加上分红'}
                </p>
              </CardContent>
            </Card>
          </div>

          {/* Absent until something has been sold. A year table of one row
              reading 0.00 would answer "did I make anything this year" with a
              number, when the honest answer is "you have not sold anything". */}
          {basis.by_year && basis.by_year.length > 0 ? (
            <Section title={`按年份（${basis.by_year.length}）`} titleClassName="text-base" headerClassName="pb-2">
                {isMobile ? <YearlyRealizedList years={basis.by_year} /> : (
                <DataTable minWidth={420}>
                  <TableHeader>
                    <TableRow className="text-left text-muted-foreground">
                      <TableHead className="font-medium">年份</TableHead>
                      <TableHead className="text-right font-medium">已实现盈亏</TableHead>
                      <TableHead className="text-right font-medium">卖出/分红笔数</TableHead>
                      <TableHead className="font-medium">备注</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {basis.by_year.map((year) => (
                      <TableRow key={year.year}>
                        <TableCell className="font-medium tabular-nums">{year.year}</TableCell>
                        <TableCell className="text-right tabular-nums"><Delta value={year.realized_pnl} digits={2} /></TableCell>
                        <TableCell className="text-right tabular-nums text-muted-foreground">{year.realizing_count}</TableCell>
                        <TableCell className="text-xs text-muted-foreground">
                          {year.skipped_codes?.length ? `不含 ${year.skipped_codes.join('、')}（无法摊销成本）` : '—'}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </DataTable>
                )}
                <p className="mt-2 text-xs text-muted-foreground">
                  按卖出/分红发生的年份归属，不是按买入年份摊派——成本是哪一年付的不影响钱是哪一年落袋的。各年相加等于上面的已实现盈亏。
                </p>
            </Section>
          ) : null}

          <Section
            title={`按标的（${basis.by_code.length}）`}
            titleClassName="text-base"
            // 回填到持仓成本 is a wide button beside a title that grows with the
            // book; without the wrap it squeezes the count off a narrow desktop.
            headerClassName="flex-wrap"
            action={
              <Button
                variant="outline"
                size="sm"
                disabled={apply.isPending}
                onClick={() => void confirm({
                  title: '把流水算出的成本写进组合持仓？',
                  description:
                    '会覆盖你手填或截图导入的「成本」和「持有收益」，且不可撤销。\n没有流水的持仓、以及算不出成本的标的都会原样保留。',
                  confirmLabel: '回填成本',
                  destructive: true,
                }).then((ok) => { if (ok) apply.mutate() })}
              >
                {apply.isPending ? '回填中…' : '回填到持仓成本'}
              </Button>
            }
          >
              {/* Seven columns at minWidth={720}: on a phone 剩余成本, 剩余份额
                  and 已实现 were all off the right edge, and 已实现 is the reason
                  this table exists. */}
              {isMobile ? <CodeBasisList rows={basis.by_code} /> : (
              <DataTable minWidth={720}>
                <TableHeader>
                  <TableRow className="text-left text-muted-foreground">
                    <TableHead>标的</TableHead>
                    <TableHead className="text-right tabular-nums">买入</TableHead>
                    <TableHead className="text-right tabular-nums">卖出</TableHead>
                    <TableHead className="text-right tabular-nums">分红</TableHead>
                    <TableHead className="text-right tabular-nums">剩余成本</TableHead>
                    <TableHead className="text-right tabular-nums">剩余份额</TableHead>
                    <TableHead className="text-right tabular-nums">已实现</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {basis.by_code.map((row) => <CodeRow key={row.code} row={row} />)}
                </TableBody>
              </DataTable>
              )}
          </Section>

          {(() => {
          const ledgerTitle = `流水（${filtering ? `${filtered.length} / ${trades.length}` : trades.length}）`
          const ledgerFilters = (
            <>
              <Label htmlFor="trade-filter-code" className="sr-only">按标的筛选</Label>
              <Select
                id="trade-filter-code"
                value={codeFilter}
                onChange={(e) => { setCodeFilter(e.target.value); setVisibleRows(TRADE_PAGE_SIZE) }}
              >
                <option value="">全部标的</option>
                {basis.by_code.map((row) => (
                  <option key={row.code} value={row.code}>{row.name || row.code}</option>
                ))}
              </Select>
              <Label htmlFor="trade-filter-side" className="sr-only">按类型筛选</Label>
              <Select
                id="trade-filter-side"
                value={sideFilter}
                onChange={(e) => { setSideFilter(e.target.value); setVisibleRows(TRADE_PAGE_SIZE) }}
              >
                <option value="">全部类型</option>
                {SIDES.map((side) => (
                  <option key={side} value={side}>{TRADE_SIDE_LABEL[side]}</option>
                ))}
              </Select>
              {/* A single-year ledger gets no picker: it would offer one option
                  and crowd the two filters that do something. */}
              {years.length > 1 && (
                <>
                  <Label htmlFor="trade-filter-year" className="sr-only">按年份筛选</Label>
                  <Select
                    id="trade-filter-year"
                    value={yearFilter}
                    onChange={(e) => { setYearFilter(e.target.value); setVisibleRows(TRADE_PAGE_SIZE) }}
                  >
                    <option value="">全部年份</option>
                    {years.map((year) => (
                      <option key={year} value={year}>{year} 年</option>
                    ))}
                  </Select>
                </>
              )}
            </>
          )
          const ledgerFooter = (
            <>
              {filtered.length === 0 && (
                <p className="py-6 text-center text-sm text-muted-foreground">
                  没有符合筛选条件的流水。上面的合计仍是全部流水的结果。
                </p>
              )}
              {shown.length < filtered.length && (
                <div className="mt-3 flex justify-center">
                  <Button variant="outline" size="sm" onClick={() => setVisibleRows((n) => n + TRADE_PAGE_SIZE)}>
                    加载更多（还有 {filtered.length - shown.length} 条）
                  </Button>
                </div>
              )}
            </>
          )

          // Two lines per entry on a phone rather than eight columns behind a
          // sideways swipe — the three figures the entry exists to record
          // (金额/份额/费用) were the ones off the right edge. Outside a Card, like
          // every other phone list: `-mx-4` is measured against the shell's
          // padding, and a card's 24px would leave the dividers floating.
          if (isMobile) {
            return (
              <section className="space-y-2">
                <h2 className="text-xs font-medium text-muted-foreground">{ledgerTitle}</h2>
                <div className="grid grid-cols-2 gap-2">{ledgerFilters}</div>
                <TradeList
                  trades={shown}
                  onEdit={startEdit}
                  onDelete={askDelete}
                  editingId={editingId}
                  deleteDisabled={del.isPending}
                />
                {ledgerFooter}
              </section>
            )
          }

          return (
          <Card>
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
              <CardTitle className="text-base">{ledgerTitle}</CardTitle>
              <div className="flex flex-wrap items-center gap-2">{ledgerFilters}</div>
            </CardHeader>
            <CardContent>
              <DataTable minWidth={720}>
                <TableHeader>
                  <TableRow className="text-left text-muted-foreground">
                    <TableHead>日期</TableHead>
                    <TableHead>类型</TableHead>
                    <TableHead>标的</TableHead>
                    <TableHead className="text-right tabular-nums">金额</TableHead>
                    <TableHead className="text-right tabular-nums">份额</TableHead>
                    <TableHead className="text-right tabular-nums">费用</TableHead>
                    <TableHead>备注</TableHead>
                    <TableHead className="w-20"><span className="sr-only">操作</span></TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {shown.map((trade) => (
                    <TableRow key={trade.id}>
                      <TableCell className="tabular-nums">{trade.trade_date}</TableCell>
                      <TableCell className={`py-1.5 ${sideClass[trade.side]}`}>{TRADE_SIDE_LABEL[trade.side] ?? trade.side}</TableCell>
                      <TableCell>
                        {trade.name || trade.code}
                        {trade.name && <span className="ml-1 text-xs text-muted-foreground">{trade.code}</span>}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">{formatMoney(trade.amount, 2)}</TableCell>
                      <TableCell className="text-right tabular-nums">{trade.shares == null ? '—' : formatAmount(trade.shares, 2)}</TableCell>
                      <TableCell className="text-right tabular-nums">{trade.fee ? formatMoney(trade.fee, 2) : '—'}</TableCell>
                      <TableCell className="text-muted-foreground">{trade.note || '—'}</TableCell>
                      <TableCell className="text-right whitespace-nowrap">
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={`编辑 ${trade.trade_date} ${TRADE_SIDE_LABEL[trade.side]} ${trade.code}`}
                          onClick={() => startEdit(trade)}
                        >
                          <Pencil className="h-4 w-4" />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={`删除 ${trade.trade_date} ${TRADE_SIDE_LABEL[trade.side]} ${trade.code}`}
                          disabled={del.isPending}
                          onClick={() => askDelete(trade)}
                        >
                          <Trash2 className="h-4 w-4" />
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </DataTable>
              {ledgerFooter}
            </CardContent>
          </Card>
          )
          })()}
        </>
      )}
    </div>
  )
}

/**
 * Where the ledger and the holdings disagree — the main way anyone finds out
 * they forgot to record a trade. Both directions are real and mean different
 * things, so they are worded separately rather than counted together.
 *
 * A code the ledger reports as closed is not a discrepancy: a sold-out position
 * legitimately has trades and no holding.
 */
function reconcile(
  byCode: CodeBasis[],
  holdings?: { code: string }[],
): { notHeld: string[]; noLedger: string[] } | null {
  if (!holdings) return null
  const held = new Set(holdings.map((h) => h.code))
  const ledgered = new Set(byCode.map((row) => row.code))
  const notHeld = byCode.filter((row) => !row.closed && !held.has(row.code)).map((row) => row.code)
  const noLedger = holdings.filter((h) => !ledgered.has(h.code)).map((h) => h.code)
  if (notHeld.length === 0 && noLedger.length === 0) return null
  return { notHeld, noLedger }
}

function CodeRow({ row }: { row: CodeBasis }) {
  return (
    <TableRow>
      <TableCell>
        {row.name || row.code}
        {row.name && <span className="ml-1 text-xs text-muted-foreground">{row.code}</span>}
        {row.closed && <span className="ml-1 text-xs text-muted-foreground">已清仓</span>}
      </TableCell>
      <TableCell className="text-right tabular-nums">{formatMoney(row.buy_amount, 2)}</TableCell>
      <TableCell className="text-right tabular-nums">{row.sell_amount ? formatMoney(row.sell_amount, 2) : '—'}</TableCell>
      <TableCell className="text-right tabular-nums">{row.dividend_amount ? formatMoney(row.dividend_amount, 2) : '—'}</TableCell>
      {row.unknown ? (
        // One cell spanning the three derived columns, carrying the reason. A dash
        // in each would read as "zero cost, zero shares, no gain".
        <TableCell className="text-right text-xs text-muted-foreground" colSpan={3} title={row.unknown}>
          {row.unknown}
        </TableCell>
      ) : (
        <>
          <TableCell className="text-right tabular-nums">{formatMoney(row.remaining_cost ?? 0, 2)}</TableCell>
          <TableCell className="text-right tabular-nums">{row.remaining_shares == null ? '—' : formatAmount(row.remaining_shares, 2)}</TableCell>
          <TableCell className="text-right tabular-nums">
            {row.realized_pnl == null ? '—' : <Delta value={row.realized_pnl} digits={2} />}
          </TableCell>
        </>
      )}
    </TableRow>
  )
}
