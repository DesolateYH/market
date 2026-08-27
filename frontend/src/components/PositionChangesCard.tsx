import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Skeleton } from '@/components/ui/skeleton'
import { ErrorState, InlineEmpty } from '@/components/states'
import { ToggleButton } from '@/components/ui/toggle'
import { getPositionChanges, type PositionChange } from '@/lib/portfolio-api'
import { formatMoney } from '@/lib/format-number'
import { useIsMobile } from '@/hooks/use-mobile'
import { PositionChangeList } from '@/mobile/PortfolioPanelLists'

const RANGES = [
  { key: '7d', label: '近 7 天' },
  { key: '30d', label: '近 30 天' },
  { key: '90d', label: '近 90 天' },
  { key: 'all', label: '全部' },
] as const

const KIND_LABEL: Record<PositionChange['kind'], string> = {
  added: '新增',
  removed: '清空',
  increased: '加仓',
  reduced: '减仓',
}

/**
 * The label an unattributed row gets instead of 加仓/减仓.
 *
 * An amount-based holding's value moves with the market every day, so calling an
 * amount increase "加仓" without a share count behind it is a claim about a trade
 * that may never have happened.
 */
const UNATTRIBUTED_LABEL: Record<PositionChange['kind'], string> = {
  added: '新增',
  removed: '清空',
  increased: '金额变多',
  reduced: '金额变少',
}

function kindClass(kind: PositionChange['kind']): string {
  return kind === 'added' || kind === 'increased' ? 'text-up' : 'text-down'
}

/**
 * PositionChangesCard answers "when did this position appear" and "what did I
 * trim last month" — questions the daily snapshots could always have answered and
 * nothing ever asked them.
 */
export function PositionChangesCard({ portfolioId }: { portfolioId: string }) {
  const isMobile = useIsMobile()
  const [range, setRange] = useState<string>('30d')
  const query = useQuery({
    queryKey: ['position-changes', portfolioId, range],
    queryFn: () => getPositionChanges(portfolioId, range),
    staleTime: 60_000,
  })
  const data = query.data

  return (
    <Card>
      <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
        <CardTitle className="text-base">持仓变动</CardTitle>
        <div className="flex flex-wrap gap-1.5">
          {RANGES.map((r) => (
            <ToggleButton key={r.key} pressed={range === r.key} onClick={() => setRange(r.key)}>
              {r.label}
            </ToggleButton>
          ))}
        </div>
      </CardHeader>
      <CardContent>
        {query.isLoading ? (
          <Skeleton label="" className="h-32 w-full" />
        ) : query.isError ? (
          <ErrorState hint="未能取到持仓变动" error={query.error} onRetry={() => query.refetch()} />
        ) : data?.note ? (
          // Not the same as "nothing moved", and the empty list alone cannot say so.
          <InlineEmpty hint={data.note} />
        ) : data && data.changes.length === 0 ? (
          <InlineEmpty hint={`${data.from_date} 到 ${data.to_date} 之间，${data.unchanged} 个持仓都没有动过。`} />
        ) : data ? (
          <>
            {/* Rows on a phone: the desktop prints `before → after` in one cell,
                which is two money figures side by side and puts 金额 off a 390px
                screen entirely. */}
            {isMobile ? (
              <PositionChangeList
                changes={data.changes}
                kindLabel={(c) => (c.attributed ? KIND_LABEL[c.kind] : UNATTRIBUTED_LABEL[c.kind])}
                kindClass={kindClass}
              />
            ) : (
            <DataTable minWidth={520}>
              <TableHeader>
                <TableRow>
                  <TableHead>标的</TableHead>
                  <TableHead>变动</TableHead>
                  <TableHead className="text-right">份额</TableHead>
                  <TableHead className="text-right">金额</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {data.changes.map((change) => (
                  <TableRow key={change.code}>
                    <TableCell>
                      <Link className="underline underline-offset-2" to={`/assets/${change.code}`}>
                        {change.name?.trim() || change.code}
                      </Link>
                    </TableCell>
                    <TableCell className={kindClass(change.kind)}>
                      {change.attributed ? KIND_LABEL[change.kind] : UNATTRIBUTED_LABEL[change.kind]}
                    </TableCell>
                    <TableCell className="text-right tabular-nums">
                      {change.shares_delta == null ? (
                        <span className="text-muted-foreground" title="这个标的当时没有可用价格，无法从份额判断是不是交易">
                          —
                        </span>
                      ) : (
                        `${change.shares_delta > 0 ? '+' : ''}${change.shares_delta}`
                      )}
                    </TableCell>
                    <TableCell className="text-right tabular-nums">
                      {formatMoney(change.before_amount)} → {formatMoney(change.after_amount)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </DataTable>
            )}
            <p className="mt-2 text-xs text-muted-foreground">
              比较的是 {data.from_date} 与 {data.to_date} 两天的快照，另有 {data.unchanged} 个持仓没有变动。
              判断依据是<strong>份额</strong>而不是金额——金额每天都随行情变，只看金额会把上涨读成加仓。
              {data.unattributed > 0
                ? `其中 ${data.unattributed} 行当时取不到价格，只能给出金额变化，不能断定是不是交易。`
                : ''}
            </p>
          </>
        ) : null}
      </CardContent>
    </Card>
  )
}
