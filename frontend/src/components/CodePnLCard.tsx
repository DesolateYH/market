import { Fragment } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ErrorState, InlineEmpty } from '@/components/states'
import { Delta } from '@/components/Delta'
import { listRealizedByCode } from '@/lib/trade-api'
import { formatMoney } from '@/lib/format-number'
import { useIsMobile } from '@/hooks/use-mobile'
import { CodePnLList } from '@/mobile/DashboardLists'

/** How many rows each end of the ranking shows before the list is folded. */
const EDGE_ROWS = 5

/**
 * CodePnLCard ranks what each code has banked across the whole account.
 *
 * "Which fund actually made me money" was answerable one book at a time inside a
 * tab, and never at all for a code held in several books.
 *
 * Long ledgers show the top and bottom five rather than everything: the middle of
 * a fifty-row ranking is the part nobody reads, and a card that pushes the rest of
 * the dashboard off screen gets collapsed and never reopened.
 */
export function CodePnLCard() {
  const isMobile = useIsMobile()
  const query = useQuery({
    queryKey: ['trades', 'by-code'],
    queryFn: listRealizedByCode,
    staleTime: 60_000,
  })

  const rows = query.data ?? []
  const folded = rows.length > EDGE_ROWS * 2
  const shown = folded ? [...rows.slice(0, EDGE_ROWS), ...rows.slice(-EDGE_ROWS)] : rows

  return (
    <Card>
      <CardHeader>
        <CardTitle>各标的落袋盈亏</CardTitle>
      </CardHeader>
      <CardContent>
        {query.isLoading ? (
          <Skeleton label="" className="h-40 w-full" />
        ) : query.isError ? (
          <ErrorState hint="未能取到各标的的已实现盈亏" error={query.error} onRetry={() => query.refetch()} />
        ) : rows.length === 0 ? (
          <InlineEmpty hint="还没有交易流水。在组合详情的「交易流水」标签里录入买入/卖出，这里就会按标的排出赚了多少。" />
        ) : (
          <>
            {/* Rows on a phone: five columns at minWidth={480} put 已实现 — the
                figure the ranking is sorted on — off a 390px screen. */}
            {isMobile ? (
              <CodePnLList
                rows={shown}
                foldAfter={folded ? { index: EDGE_ROWS, hidden: rows.length - EDGE_ROWS * 2 } : undefined}
              />
            ) : (
            <DataTable minWidth={480}>
              <TableHeader>
                <TableRow className="text-left text-muted-foreground">
                  <TableHead className="font-medium">标的</TableHead>
                  <TableHead className="text-right font-medium">已实现</TableHead>
                  <TableHead className="text-right font-medium">买入</TableHead>
                  <TableHead className="text-right font-medium">卖出</TableHead>
                  <TableHead className="text-right font-medium">笔数</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {shown.map((row, index) => (
                  <Fragment key={row.code}>
                    {folded && index === EDGE_ROWS ? (
                      <TableRow>
                        <TableCell className="text-xs text-muted-foreground" colSpan={5}>
                          省略中间 {rows.length - EDGE_ROWS * 2} 个标的
                        </TableCell>
                      </TableRow>
                    ) : null}
                    <TableRow>
                      <TableCell>
                        <Link className="underline underline-offset-2" to={`/assets/${row.code}`}>
                          {row.name?.trim() || row.code}
                        </Link>
                        {row.book_count > 1 ? (
                          <span className="ml-1 text-xs text-muted-foreground">{row.book_count} 本账</span>
                        ) : null}
                        {row.unamortized_books ? (
                          <span className="ml-1 text-xs text-muted-foreground" title="这些账里该标的卖出时没记份额，成本摊销不出来">
                            不含 {row.unamortized_books} 本账
                          </span>
                        ) : null}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">
                        <Delta value={row.realized_pnl} digits={0} />
                      </TableCell>
                      <TableCell className="text-right tabular-nums">{formatMoney(row.buy_amount)}</TableCell>
                      <TableCell className="text-right tabular-nums">{formatMoney(row.sell_amount)}</TableCell>
                      <TableCell className="text-right tabular-nums">{row.trade_count}</TableCell>
                    </TableRow>
                  </Fragment>
                ))}
              </TableBody>
            </DataTable>
            )}
            <p className="mt-2 text-xs text-muted-foreground">
              已实现只算卖出和分红落袋的部分，不含还持有的浮盈。同一个代码在每本账里各自摊销成本后相加——把各账的流水合起来算，会用一本账的买入去冲抵另一本账的卖出。
            </p>
          </>
        )}
      </CardContent>
    </Card>
  )
}
