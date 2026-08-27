import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { useConfirm } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ErrorState, InlineEmpty } from '@/components/states'
import { Delta } from '@/components/Delta'
import { applyMarkToMarket, previewMarkToMarket, type MarkToMarketView } from '@/lib/trade-api'
import { getApiErrorMessage } from '@/lib/api'
import { formatAmount, formatMoney } from '@/lib/format-number'
import { useIsMobile } from '@/hooks/use-mobile'
import { MarkToMarketList } from '@/mobile/PortfolioPanelLists'

/**
 * MarkToMarketPanel offers to recompute each holding's 金额 from the ledger's share
 * count and the current price.
 *
 * The amounts in a book are market values typed in by hand — nothing in the app
 * refreshes them — so a book is stale the moment the market moves. Where the ledger
 * knows the shares, that multiplication is the app's to do.
 *
 * Folded by default and fetched only on open: pricing a book costs upstream requests,
 * and this is not something the page needs in order to render.
 */
/** Sums the deltas of a set of suggestions. */
function sumDelta(rows: { delta: number }[]): number {
  return rows.reduce((sum, row) => sum + row.delta, 0)
}

/** The confirm title names both halves, because they are different kinds of change. */
function actionTitle(changed: number, missing: number): string {
  const parts = []
  if (changed > 0) parts.push(`更新 ${changed} 个持仓的金额`)
  if (missing > 0) parts.push(`补上 ${missing} 个漏记的持仓`)
  return `${parts.join('，')}？`
}

function actionLabel(data: MarkToMarketView): string {
  const parts = []
  if (data.changed > 0) {
    parts.push(`更新 ${data.changed} 个（合计 ${formatMoney(sumDelta(data.suggestions))}）`)
  }
  if (data.missing.length > 0) parts.push(`补上 ${data.missing.length} 个`)
  return parts.join(' · ')
}

export function MarkToMarketPanel({ portfolioId }: { portfolioId?: string }) {
  const isMobile = useIsMobile()
  // The dashboard's staleness warning links straight here, so it opens the panel
  // rather than dropping the reader on a page with a folded section to hunt for.
  const [searchParams] = useSearchParams()
  const [open, setOpen] = useState(searchParams.get('mark') === '1')
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()

  const preview = useQuery({
    queryKey: ['mark-to-market', portfolioId],
    queryFn: () => previewMarkToMarket(portfolioId!),
    enabled: open && !!portfolioId,
    // Prices move; a preview held from ten minutes ago would be applied as if fresh.
    staleTime: 0,
  })

  const apply = useMutation({
    mutationFn: () => applyMarkToMarket(portfolioId!),
    onSuccess: (result) => {
      const parts = []
      if (result.applied) {
        // The real total, not the previewed one. The apply re-prices, so what was
        // written can differ from what the reader agreed to — reporting the number
        // they saw would be reporting a number that is not in their book.
        parts.push(`已按行情更新 ${result.applied} 个持仓（合计 ${formatMoney(sumDelta(result.changes))}）`)
      }
      if (result.added.length) parts.push(`从流水补上 ${result.added.length} 个漏记的持仓`)
      if (!parts.length) parts.push('没有需要改的')
      if (result.skipped.length) parts.push(`${result.skipped.length} 个算不出来，保留原值`)
      toast.success(parts.join('；'))
      // Prices move between the preview and the write. A silent difference would
      // leave the reader believing a figure their book does not contain.
      const previewed = sumDelta(preview.data?.suggestions ?? [])
      const written = sumDelta(result.changes)
      if (result.applied > 0 && Math.abs(written - previewed) > 0.01) {
        toast(`价格在确认这段时间里动了：预览是 ${formatMoney(previewed)}，实际写入 ${formatMoney(written)}`)
      }
      // The holdings changed, so everything that sums them has to refetch — not
      // just this panel.
      queryClient.invalidateQueries({ queryKey: ['portfolio', portfolioId] })
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
      queryClient.invalidateQueries({ queryKey: ['overview'] })
      queryClient.invalidateQueries({ queryKey: ['mark-to-market', portfolioId] })
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  if (!portfolioId) return null
  const data = preview.data

  return (
    <Card>
      {confirmDialog}
      <CardContent className="p-4">
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          className="flex w-full items-center justify-between text-left text-base font-semibold hover:text-primary"
        >
          按行情更新金额
          <span className="text-xs font-normal text-muted-foreground">{open ? '收起' : '展开'}</span>
        </button>

        {open ? (
          <div className="mt-3 space-y-3">
            <p className="text-xs text-muted-foreground">
              持仓金额是手工录入的市值，不会自己跟着行情走。份额取自交易流水，价格取自行情——两者都有的持仓，
              这里可以替你算一遍。<strong>算不出来的会原样保留</strong>，下面会逐个说明原因。
            </p>

            {preview.isLoading ? (
              <Skeleton className="h-32 w-full" />
            ) : preview.isError ? (
              <ErrorState hint="未能按行情估值" error={preview.error} onRetry={() => preview.refetch()} />
            ) : data ? (
              <>
                {/* The price behind the numbers, before the numbers. A fund's 净值 is
                    yesterday's close and an estimate gets revised — a reader agreeing
                    to overwrite their own figures is entitled to know which. */}
                {data.as_of_note ? (
                  <p className="text-sm text-foreground">{data.as_of_note}</p>
                ) : null}

                {data.suggestions.length > 0 ? (
                  // Rows on a phone. Six columns at minWidth={620} put 按行情 and
                  // 差额 off a 390px screen — and those are the two figures the
                  // reader is being asked to accept over their own.
                  isMobile ? <MarkToMarketList suggestions={data.suggestions} /> : (
                  <DataTable minWidth={620}>
                    <TableHeader>
                      <TableRow className="text-left text-muted-foreground">
                        <TableHead>标的</TableHead>
                        <TableHead className="text-right">份额</TableHead>
                        <TableHead className="text-right">价格</TableHead>
                        <TableHead className="text-right">现在记的</TableHead>
                        <TableHead className="text-right">按行情</TableHead>
                        <TableHead className="text-right">差额</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {data.suggestions.map((s) => (
                        <TableRow key={s.code}>
                          <TableCell>
                            {s.name || s.code}
                            <span className="ml-1 text-xs text-muted-foreground tabular-nums">{s.code}</span>
                          </TableCell>
                          <TableCell className="text-right tabular-nums">{s.shares}</TableCell>
                          <TableCell className="text-right tabular-nums">
                            {s.basis.price}
                            <span className="ml-1 text-xs text-muted-foreground">
                              {s.basis.label}
                              {s.basis.estimated ? '(估)' : ''}
                            </span>
                          </TableCell>
                          <TableCell className="text-right tabular-nums text-muted-foreground">
                            {formatAmount(s.current_amount)}
                          </TableCell>
                          <TableCell className="text-right tabular-nums font-medium">{formatAmount(s.amount)}</TableCell>
                          <TableCell className="text-right tabular-nums">
                            <Delta value={s.delta} digits={0} />
                            {s.large_move ? (
                              <span
                                className="ml-1 text-amber-700 dark:text-amber-400"
                                title="和你记的差得比较多，先核对一下"
                              >
                                !
                              </span>
                            ) : null}
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </DataTable>
                  )
                ) : null}

                {/* A position in the ledger that the book never listed is invisible
                    to the account total, the industry mix and every alert — the
                    worst kind of missing, because nothing else on any page hints
                    that it is there. */}
                {data.missing.length > 0 ? (
                  <div className="rounded-md border border-amber-500/40 bg-amber-500/10 p-3 text-sm">
                    <p className="mb-1 font-medium text-amber-800 dark:text-amber-300">
                      流水里有这 {data.missing.length} 个标的，持仓表里没有：
                    </p>
                    <ul className="space-y-0.5 text-xs text-amber-800/90 dark:text-amber-300/90">
                      {data.missing.map((m) => (
                        <li key={m.code} className="tabular-nums">
                          · {m.name || m.code}（{m.code}）{m.shares} 份 × {m.basis.price} ={' '}
                          {formatMoney(m.amount)}
                        </li>
                      ))}
                    </ul>
                    <p className="mt-1 text-xs text-amber-800/80 dark:text-amber-300/80">
                      记流水不会自动改持仓，所以它们现在不计入总资产、行业分布和告警。下面的按钮会把它们补进持仓表。
                    </p>
                  </div>
                ) : null}

                {/* Named, not omitted: a list of only what the app can do leaves the
                    reader thinking the rest was already current. */}
                {data.skipped.length > 0 ? (
                  <div className="rounded-md border border-border p-3 text-xs text-muted-foreground">
                    <p className="mb-1 font-medium text-foreground">这 {data.skipped.length} 个不会动：</p>
                    <ul className="space-y-0.5">
                      {data.skipped.map((s) => (
                        <li key={s.code}>
                          · {s.name || s.code}
                          {s.name ? <span className="ml-1 tabular-nums">{s.code}</span> : null}——{s.reason}
                        </li>
                      ))}
                    </ul>
                  </div>
                ) : null}

                {/* The share count is multiplied by a price to overwrite a real money
                    figure, so a count that may be low has to be said before the
                    button, not discovered from a total that looks wrong. */}
                {data.dividend_caveats > 0 ? (
                  <p className="text-xs text-amber-700 dark:text-amber-400">
                    其中 {data.dividend_caveats} 个标的的流水里有分红记录。分红在这里按现金记账、不增加份额——
                    如果那几笔其实是<strong>红利再投</strong>，份额会少算、这里算出的金额也会偏低。
                    红利再投请记为「买入」（金额填分红额，份额填再投得到的份额）。
                  </p>
                ) : null}

                {/* A split changes the share count with no trade to explain it, and
                    this would write that straight over a real number. The app cannot
                    tell that from a book nobody has updated in a year, so it asks. */}
                {data.large_moves > 0 ? (
                  <p className="text-xs text-amber-700 dark:text-amber-400">
                    有 {data.large_moves} 行和你记的差了四成以上（标了 !）。可能只是很久没更新，
                    也可能这只基金做过<strong>份额拆分/折算</strong>——那种情况不产生流水，份额就对不上了，
                    请先核对再写入。
                  </p>
                ) : null}

                {/* Otherwise an existing row ends up with no 持有收益 beside a newly
                    added row that has one, which reads as a bug rather than as a
                    second thing to do. */}
                {data.cost_gaps > 0 ? (
                  <p className="text-xs text-muted-foreground">
                    另有 {data.cost_gaps} 个持仓没记成本，而流水里算得出来——更新金额不会动成本，
                    要补的话去「交易流水」页点「回填到持仓成本」。
                  </p>
                ) : null}

                {data.note ? <InlineEmpty hint={data.note} /> : null}

                {data.changed > 0 || data.missing.length > 0 ? (
                  <Button
                    size="sm"
                    disabled={apply.isPending}
                    onClick={() => void confirm({
                      title: actionTitle(data.changed, data.missing.length),
                      description:
                        (data.changed > 0
                          ? '会覆盖你手填或截图导入的「金额」，并同步重算「持有收益」，且不可撤销。\n'
                          : '') +
                        (data.missing.length > 0
                          ? '补上的持仓会带着流水算出的成本，所以持有收益一开始就是对的。\n'
                          : '') +
                        '算不出来的持仓原样保留。',
                      confirmLabel: '写入持仓',
                      destructive: true,
                    }).then((ok) => { if (ok) apply.mutate() })}
                  >
                    {apply.isPending ? '写入中…' : actionLabel(data)}
                  </Button>
                ) : null}
              </>
            ) : null}
          </div>
        ) : null}
      </CardContent>
    </Card>
  )
}
