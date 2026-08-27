import { Fragment, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Skeleton } from '@/components/ui/skeleton'
import { ErrorState, InlineEmpty } from '@/components/states'
import { Delta } from '@/components/Delta'
import { useIsMobile } from '@/hooks/use-mobile'
import { AccountHoldingList } from '@/mobile/AccountHoldingList'
import { ListSkeleton } from '@/mobile/ListSkeleton'
import { listPortfolios } from '@/lib/portfolio-api'
import { aggregatePositions } from '@/lib/account-holdings'
import { useQuotesByCode } from '@/lib/use-quotes'
import { formatMoney } from '@/lib/format-number'

/** How many rows show before the list is folded. */
const VISIBLE_ROWS = 8

/**
 * AccountHoldingsCard is every position the account holds, across every live book.
 *
 * "How much of X do I hold" had no answer for anyone with more than one book: the
 * asset detail page answers it one code at a time, the portfolio list answers it
 * one book at a time, and nothing put the two together.
 */
export function AccountHoldingsCard() {
  const [expanded, setExpanded] = useState(false)
  const isMobile = useIsMobile()
  const { data, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['portfolios'],
    queryFn: listPortfolios,
    staleTime: 60_000,
  })
  const codes = useMemo(
    () => Array.from(new Set((data ?? []).flatMap((p) => p.holdings.map((h) => h.code)))),
    [data],
  )
  const quoteByCode = useQuotesByCode(codes)
  const positions = useMemo(() => aggregatePositions(data ?? [], quoteByCode), [data, quoteByCode])
  const shown = expanded ? positions : positions.slice(0, VISIBLE_ROWS)

  const foldControl = positions.length > VISIBLE_ROWS && (
    <button
      type="button"
      onClick={() => setExpanded((v) => !v)}
      className="mt-2 text-sm text-muted-foreground underline underline-offset-4 hover:text-foreground"
    >
      {expanded ? '收起' : `展开其余 ${positions.length - VISIBLE_ROWS} 个标的`}
    </button>
  )

  const footnote = (
    <p className="mt-2 text-xs text-muted-foreground">
      占比的分母是全部账的持仓合计（不含现金，不含已归档的账）。同一个代码在几本账里持有会合并成一行——
      分散在多本账里的仓位，加起来可能比任何一本账里看到的都重。
    </p>
  )

  // On a phone this card is rows off a divider, not a 560px table inside a box:
  // the dashboard is the page the app opens on, and 「我现在持有什么」 is the
  // reason to scroll down it. A Card here would also fight the list's full
  // bleed — `-mx-4` is measured against the shell's padding, not a card's.
  if (isMobile) {
    return (
      <section className="space-y-2">
        <h2 className="text-xs font-medium text-muted-foreground">全部持仓</h2>
        {isLoading ? (
          <ListSkeleton rows={4} label="正在加载全部持仓" />
        ) : isError ? (
          <ErrorState hint="未能取到持仓" error={error} onRetry={() => refetch()} />
        ) : positions.length === 0 ? (
          <InlineEmpty hint="还没有持仓。新建一个组合并录入持仓后，这里会把所有账里的同一个标的合并起来看。" />
        ) : (
          <>
            <AccountHoldingList positions={shown} />
            {foldControl}
            {footnote}
          </>
        )}
      </section>
    )
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>全部持仓</CardTitle>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <Skeleton label="" className="h-40 w-full" />
        ) : isError ? (
          <ErrorState hint="未能取到持仓" error={error} onRetry={() => refetch()} />
        ) : positions.length === 0 ? (
          <InlineEmpty hint="还没有持仓。新建一个组合并录入持仓后，这里会把所有账里的同一个标的合并起来看。" />
        ) : (
          <>
            <DataTable minWidth={560}>
              <TableHeader>
                <TableRow>
                  <TableHead>标的</TableHead>
                  <TableHead className="text-right">金额</TableHead>
                  <TableHead className="text-right">占比</TableHead>
                  <TableHead className="text-right">今日</TableHead>
                  <TableHead>在哪些账里</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {shown.map((position) => (
                  <Fragment key={position.code}>
                    <TableRow>
                      <TableCell>
                        <Link className="underline underline-offset-2" to={`/assets/${position.code}`}>
                          {position.name || position.code}
                        </Link>
                      </TableCell>
                      <TableCell className="text-right tabular-nums">{formatMoney(position.amount)}</TableCell>
                      <TableCell className="text-right tabular-nums text-muted-foreground">
                        {position.weightPct.toFixed(1)}%
                      </TableCell>
                      <TableCell className="text-right tabular-nums">
                        {/* A dash is "no usable quote", not a flat day. */}
                        {position.dayPnL == null ? (
                          <span className="text-muted-foreground">—</span>
                        ) : (
                          <Delta value={position.dayPnL} digits={0} />
                        )}
                      </TableCell>
                      <TableCell className="text-xs text-muted-foreground">
                        {position.books.map((book, index) => (
                          <Fragment key={book.id}>
                            {index > 0 ? '、' : ''}
                            <Link className="underline underline-offset-2" to={`/portfolios/${book.id}`}>
                              {book.name}
                            </Link>
                          </Fragment>
                        ))}
                      </TableCell>
                    </TableRow>
                  </Fragment>
                ))}
              </TableBody>
            </DataTable>
            {foldControl}
            {footnote}
          </>
        )}
      </CardContent>
    </Card>
  )
}
