import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ErrorState } from '@/components/states'
import { Delta } from '@/components/Delta'
import { useIsMobile } from '@/hooks/use-mobile'
import { BacktestOutcomeList } from '@/mobile/BacktestLists'
import { getRunBacktest, type BacktestSkipKind, type RecommendationBacktest } from '@/lib/industry-api'

/** Trading-bar horizons, not calendar days — the backend counts bars in the series. */
const HORIZONS = [10, 30, 60] as const

const SKIP_LABEL: Record<BacktestSkipKind, string> = {
  not_due: '还不到评估时点',
  no_entry_nav: '推荐时没有记录净值',
  nav_unavailable: '净值取不到',
}

/**
 * 推荐效果回测 for one run.
 *
 * Deliberately not shown until asked for: it fetches a NAV history per pick, and
 * a page that silently does that on every visit trains people to ignore the
 * numbers rather than read them.
 */
export function BacktestCard({ runId }: { runId: string }) {
  const [horizon, setHorizon] = useState<number | null>(null)
  const query = useQuery({
    queryKey: ['industry-backtest', runId, horizon],
    queryFn: () => getRunBacktest(runId, horizon!),
    enabled: horizon != null,
  })

  return (
    <Card>
      <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2 pb-2">
        <CardTitle className="text-base">推荐效果回测</CardTitle>
        <div className="flex flex-wrap items-center gap-2">
          {HORIZONS.map((days) => (
            <Button
              key={days}
              size="sm"
              variant={horizon === days ? 'secondary' : 'outline'}
              aria-pressed={horizon === days}
              onClick={() => setHorizon(days)}
            >
              {days} 个交易日
            </Button>
          ))}
        </div>
      </CardHeader>
      <CardContent className="space-y-3 text-sm">
        {horizon == null ? (
          <p className="text-muted-foreground">
            选一个区间，看这批推荐在之后 N 个交易日的真实表现。区间按净值序列里的交易日算，不是自然日。
          </p>
        ) : query.isLoading ? (
          <Skeleton className="h-24 w-full" />
        ) : query.isError ? (
          <ErrorState error={query.error} onRetry={() => query.refetch()} />
        ) : query.data ? (
          <Result data={query.data} />
        ) : null}
      </CardContent>
    </Card>
  )
}

function Result({ data }: { data: RecommendationBacktest }) {
  const isMobile = useIsMobile()
  const { summary, outcomes, skipped, caveats } = data
  return (
    <div className="space-y-3">
      {/* The denominator leads. A hit rate whose base is unstated is the easiest
          way for this feature to mislead, so the base is the first thing shown. */}
      <p className="text-muted-foreground">{summary.denominator_note}</p>

      {summary.evaluated_count === 0 ? (
        <p className="text-muted-foreground">这批推荐还没有一只到评估时点，所以没有可报的数字。</p>
      ) : (
        <div className="grid gap-3 sm:grid-cols-3">
          <Stat label="平均收益" value={summary.avg_return_pct} />
          <Stat label="中位数收益" value={summary.median_return_pct} />
          <div>
            <p className="text-xs text-muted-foreground">上涨比例</p>
            <p className="text-lg font-semibold tabular-nums">
              {summary.rising_rate_pct == null
                ? '—'
                : `${summary.rising_rate_pct}%（${summary.rising_count}/${summary.evaluated_count}）`}
            </p>
          </div>
        </div>
      )}

      <p className="text-xs text-muted-foreground">{summary.metric_note}</p>

      {/* Rows on a phone: 收益 — the whole answer — was the sixth column of six
          at minWidth={640}. */}
      {outcomes.length > 0 && isMobile ? <BacktestOutcomeList outcomes={outcomes} /> : null}
      {outcomes.length > 0 && !isMobile ? (
        <DataTable minWidth={640}>
          <TableHeader>
            <TableRow className="text-left text-muted-foreground">
              <TableHead>标的</TableHead>
              <TableHead>推荐日</TableHead>
              <TableHead className="text-right tabular-nums">推荐时净值</TableHead>
              <TableHead>评估日</TableHead>
              <TableHead className="text-right tabular-nums">评估时净值</TableHead>
              <TableHead className="text-right tabular-nums">收益</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {outcomes.map((row) => (
              <TableRow key={row.code}>
                <TableCell>
                  {row.name || row.code}
                  <span className="ml-1 text-xs text-muted-foreground">{row.code}</span>
                </TableCell>
                <TableCell className="tabular-nums">{row.entry_trade_date}</TableCell>
                <TableCell className="text-right tabular-nums">{row.entry_nav.toFixed(4)}</TableCell>
                <TableCell className="tabular-nums">{row.eval_trade_date}</TableCell>
                <TableCell className="text-right tabular-nums">{row.eval_nav.toFixed(4)}</TableCell>
                <TableCell className="text-right tabular-nums"><Delta value={row.return_pct} percent /></TableCell>
              </TableRow>
            ))}
          </TableBody>
        </DataTable>
      ) : null}

      {/* Skipped picks are listed, not counted away: "3 只" with no names invites
          the assumption that they were the losers. */}
      {skipped.length > 0 ? (
        <div className="space-y-1">
          <p className="text-xs font-medium text-foreground">未纳入统计（{skipped.length}）</p>
          <ul className="space-y-0.5 text-xs text-muted-foreground">
            {skipped.map((row) => (
              <li key={`${row.code}-${row.kind}`}>
                {row.name || row.code}（{row.code}）· {SKIP_LABEL[row.kind] ?? row.kind}：{row.reason}
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      {caveats.length > 0 ? (
        <ul className="space-y-0.5 text-xs text-muted-foreground">
          {caveats.map((note) => <li key={note}>· {note}</li>)}
        </ul>
      ) : null}
    </div>
  )
}

function Stat({ label, value }: { label: string; value: number | null }) {
  return (
    <div>
      <p className="text-xs text-muted-foreground">{label}</p>
      <p className="text-lg font-semibold tabular-nums">
        {value == null ? '—' : <Delta value={value} percent />}
      </p>
    </div>
  )
}
