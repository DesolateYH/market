import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ErrorState } from '@/components/states'
import { Delta } from '@/components/Delta'
import { useIsMobile } from '@/hooks/use-mobile'
import { BacktestIndustryList } from '@/mobile/BacktestLists'
import { getBacktestOverview, type RecommendationBacktestOverview } from '@/lib/industry-api'

/** Trading-bar horizons, not calendar days — the backend counts bars in the series. */
const HORIZONS = [10, 30, 60] as const

/**
 * 推荐效果总览: every recent run measured on one horizon.
 *
 * Like the per-run card it stays inert until asked, because answering means
 * fetching a net value history per pick across up to twenty runs. And like it,
 * the denominator is shown before any number — here it matters more, because the
 * unit is a recommendation rather than a fund and the two are easy to conflate.
 */
export function BacktestOverviewCard() {
  const [horizon, setHorizon] = useState<number | null>(null)
  const query = useQuery({
    queryKey: ['industry-backtest-overview', horizon],
    queryFn: () => getBacktestOverview(horizon!),
    enabled: horizon != null,
  })

  return (
    <Card>
      <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2 pb-2">
        <CardTitle className="text-base">推荐效果总览（跨轮）</CardTitle>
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
            选一个区间，把最近的多轮推荐放在一起看：整体表现如何、哪些行业的推荐更靠谱。
            每只推荐要取一次净值历史，第一次算可能要等十几秒。
          </p>
        ) : query.isLoading ? (
          <Skeleton className="h-32 w-full" label="正在汇总推荐回测，首次可能要十几秒" />
        ) : query.isError ? (
          <ErrorState error={query.error} onRetry={() => query.refetch()} />
        ) : query.data ? (
          <Overview data={query.data} />
        ) : null}
      </CardContent>
    </Card>
  )
}

function Overview({ data }: { data: RecommendationBacktestOverview }) {
  const isMobile = useIsMobile()
  const { summary, by_industry: byIndustry, caveats } = data

  if (data.runs_covered === 0) {
    return <p className="text-muted-foreground">最近还没有产出推荐的运行，没有可汇总的内容。</p>
  }

  return (
    <div className="space-y-3">
      <p className="text-muted-foreground">
        覆盖最近 {data.runs_covered} 轮推荐（读取 {data.runs_read} 轮，其余没有产出推荐）。{summary.denominator_note}
      </p>

      {summary.evaluated_count === 0 ? (
        <p className="text-muted-foreground">还没有一只到评估时点，所以没有可报的数字。</p>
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

      {/* Rows on a phone: 平均收益 and 上涨比例 were the last two of five at
          minWidth={560}, and they are the two the rollup exists to give. */}
      {byIndustry.length > 0 && isMobile && <BacktestIndustryList slices={byIndustry} />}
      {byIndustry.length > 0 && !isMobile && (
        <DataTable minWidth={560}>
          <TableHeader>
            <TableRow className="text-left text-muted-foreground">
              <TableHead>行业</TableHead>
              <TableHead className="text-right tabular-nums">推荐轮次</TableHead>
              <TableHead className="text-right tabular-nums">已评估/推荐</TableHead>
              <TableHead className="text-right tabular-nums">平均收益</TableHead>
              <TableHead className="text-right tabular-nums">上涨比例</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {byIndustry.map((slice) => (
              <TableRow key={slice.industry_key}>
                <TableCell>{slice.industry_label || slice.industry_key}</TableCell>
                <TableCell className="text-right tabular-nums">{slice.run_count}</TableCell>
                {/* Each row carries its own base: an industry with two measured
                    picks and one with thirty look identical without it. */}
                <TableCell className="text-right tabular-nums">
                  {slice.summary.evaluated_count}/{slice.summary.picks_total}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {slice.summary.avg_return_pct == null ? '—' : <Delta value={slice.summary.avg_return_pct} percent />}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {slice.summary.rising_rate_pct == null ? '—' : `${slice.summary.rising_rate_pct}%`}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </DataTable>
      )}

      <p className="text-xs text-muted-foreground">{summary.metric_note}</p>
      <ul className="space-y-0.5 text-xs text-muted-foreground">
        {caveats.map((line) => <li key={line}>· {line}</li>)}
      </ul>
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
