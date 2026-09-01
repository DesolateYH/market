import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { EmptyState, ErrorState } from '@/components/states'
import { Delta } from '@/components/Delta'
import { useIsMobile } from '@/hooks/use-mobile'
import { StatRow } from '@/mobile/StatRow'
import { ConfidenceList } from '@/mobile/VerdictLists'
import { DirectionList, SettledTargetList } from '@/mobile/RebalanceLists'
import {
  fetchRebalanceScorecard,
  REBALANCE_DIRECTION_LABELS,
  type RebalanceScorecardResult,
  type RebalanceSkipKind,
} from '@/lib/rebalance-score-api'

const SKIP_GROUP_LABEL: Record<RebalanceSkipKind, string> = {
  not_directional: '目标仓位与当时持仓一致，没有方向',
  not_due: '还不到评估时点',
  not_validated: '未通过校验，没有发生调仓',
  no_current_weight: '没有记录当时的持仓比例',
  no_entry_date: '没有记录生成日期，定位不到入场 bar',
  nav_unavailable: '净值取不到，本次无法评估',
}

const pct = (value: number | null, digits = 1) =>
  value == null ? '—' : `${value.toFixed(digits)}%`

/**
 * The denominator is rendered before any figure it qualifies. 「67% 准确率」 over
 * six targets and over sixty are different claims, and the reader has to see
 * which one this is first.
 */
function Headline({ result }: { result: RebalanceScorecardResult }) {
  const { scorecard } = result
  const isMobile = useIsMobile()
  const counts = `对 ${scorecard.correct_count} / 错 ${scorecard.wrong_count}${scorecard.flat_count > 0 ? ` / 持平 ${scorecard.flat_count}` : ''}`

  if (isMobile) {
    return (
      <section className="space-y-1">
        <h2 className="text-xs font-medium text-muted-foreground">调仓方向准确率</h2>
        <p className="text-xs text-muted-foreground">{scorecard.denominator_note}</p>
        <div>
          <StatRow label="方向判对的比例" value={pct(scorecard.accuracy_pct)} hints={[counts]} />
          <StatRow
            label="平均区间收益"
            value={scorecard.avg_return_pct == null ? '—' : <Delta value={scorecard.avg_return_pct} percent />}
            hints={[`已结算目标在 ${result.horizon_days} 个交易日窗口内的净值变化`]}
          />
          <StatRow
            label="同期大盘之上"
            value={scorecard.avg_excess_return_pct == null ? '—' : <Delta value={scorecard.avg_excess_return_pct} percent />}
            hints={[`扣掉同期沪深300 的涨跌后剩下的部分（${scorecard.excess_compared_count} 笔可比）`]}
          />
          <StatRow
            label="尚未结算"
            value={scorecard.pending_count}
            hints={['还不到评估时点，会自己变成结果']}
          />
        </div>
      </section>
    )
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>调仓方向准确率</CardTitle>
      </CardHeader>
      <CardContent>
        <p className="text-sm text-muted-foreground">{scorecard.denominator_note}</p>
        <div className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div>
            <p className="text-sm text-muted-foreground">方向判对的比例</p>
            <p className="mt-1 text-3xl font-bold tabular-nums">{pct(scorecard.accuracy_pct)}</p>
            <p className="mt-1 text-xs text-muted-foreground">{counts}</p>
          </div>
          <div>
            <p className="text-sm text-muted-foreground">平均区间收益</p>
            <p className="mt-1 text-3xl font-bold tabular-nums">
              {scorecard.avg_return_pct == null ? '—' : <Delta value={scorecard.avg_return_pct} percent />}
            </p>
            <p className="mt-1 text-xs text-muted-foreground">
              已结算目标在 {result.horizon_days} 个交易日窗口内的净值变化
            </p>
          </div>
          <div>
            <p className="text-sm text-muted-foreground">同期大盘之上</p>
            <p className="mt-1 text-3xl font-bold tabular-nums">
              {scorecard.avg_excess_return_pct == null ? '—' : <Delta value={scorecard.avg_excess_return_pct} percent />}
            </p>
            <p className="mt-1 text-xs text-muted-foreground">
              扣掉同期沪深300 的涨跌后剩下的部分（{scorecard.excess_compared_count} 笔可比）
            </p>
          </div>
          <div>
            <p className="text-sm text-muted-foreground">尚未结算</p>
            <p className="mt-1 text-3xl font-bold tabular-nums">{scorecard.pending_count}</p>
            <p className="mt-1 text-xs text-muted-foreground">还不到评估时点，会自己变成结果</p>
          </div>
        </div>
      </CardContent>
    </Card>
  )
}

/** The line that keeps unrated targets from silently shrinking the split. */
function unratedNote(count: number) {
  return count === 0
    ? null
    : `另有 ${count} 个目标没有置信度（模型当时没有给），它们不属于任何一档，但仍计入上面的总准确率。`
}

/**
 * The bucket table is the reason a confidence is recorded at all: if the high
 * band is less accurate than the low one, the advice is confidently wrong, and
 * one overall figure averages exactly that away.
 */
function ConfidenceSplit({ result }: { result: RebalanceScorecardResult }) {
  const isMobile = useIsMobile()
  const { confidence_buckets: buckets, no_confidence_count: unrated } = result.scorecard
  const hint = '如果高置信度一档反而更不准，说明这套建议在最有把握的时候错得最多——这比总准确率更值得看。样本不足 5 个的档位只给个数，不给比例。'
  const unrated_note = unratedNote(unrated)

  if (isMobile) {
    return (
      <div className="space-y-1.5">
        <p className="text-xs text-muted-foreground">{hint}</p>
        {unrated_note && <p className="text-xs text-muted-foreground">{unrated_note}</p>}
        <ConfidenceList buckets={buckets} />
      </div>
    )
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle>按置信度拆分</CardTitle>
      </CardHeader>
      <CardContent>
        <p className="mb-3 text-xs text-muted-foreground">{hint}</p>
        {unrated_note && <p className="mb-3 text-xs text-muted-foreground">{unrated_note}</p>}
        <DataTable minWidth={460}>
          <TableHeader>
            <TableRow className="text-left text-muted-foreground">
              <TableHead className="font-medium">置信度</TableHead>
              <TableHead className="text-right font-medium">已结算</TableHead>
              <TableHead className="text-right font-medium">对 / 错</TableHead>
              <TableHead className="text-right font-medium">准确率</TableHead>
              <TableHead className="text-right font-medium">平均收益</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {buckets.map((bucket) => (
              <TableRow key={bucket.label}>
                <TableCell>{bucket.label}</TableCell>
                <TableCell className="text-right tabular-nums">{bucket.scored}</TableCell>
                <TableCell className="text-right tabular-nums text-muted-foreground">
                  {bucket.correct_count} / {bucket.wrong_count}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {bucket.accuracy_pct == null ? (
                    <span className="text-muted-foreground">样本不足</span>
                  ) : (
                    pct(bucket.accuracy_pct)
                  )}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {bucket.avg_return_pct == null ? (
                    <span className="text-muted-foreground">—</span>
                  ) : (
                    <Delta value={bucket.avg_return_pct} percent />
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </DataTable>
      </CardContent>
    </Card>
  )
}

function DirectionSplit({ result }: { result: RebalanceScorecardResult }) {
  const isMobile = useIsMobile()
  const rows = result.scorecard.by_direction
  if (rows.length === 0) return null
  if (isMobile) return <DirectionList rows={rows} />
  return (
    <Card>
      <CardHeader>
        <CardTitle>按调仓方向拆分</CardTitle>
      </CardHeader>
      <CardContent>
        <DataTable minWidth={420}>
          <TableHeader>
            <TableRow className="text-left text-muted-foreground">
              <TableHead className="font-medium">方向</TableHead>
              <TableHead className="text-right font-medium">个数</TableHead>
              <TableHead className="text-right font-medium">已结算</TableHead>
              <TableHead className="text-right font-medium">准确率</TableHead>
              <TableHead className="text-right font-medium">平均收益</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((row) => (
              <TableRow key={row.direction}>
                <TableCell>{row.label || REBALANCE_DIRECTION_LABELS[row.direction]}</TableCell>
                <TableCell className="text-right tabular-nums">{row.total}</TableCell>
                <TableCell className="text-right tabular-nums">{row.scored}</TableCell>
                <TableCell className="text-right tabular-nums">
                  {row.accuracy_pct == null ? (
                    <span className="text-muted-foreground">不计方向</span>
                  ) : (
                    pct(row.accuracy_pct)
                  )}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {row.avg_return_pct == null ? (
                    <span className="text-muted-foreground">—</span>
                  ) : (
                    <Delta value={row.avg_return_pct} percent />
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </DataTable>
      </CardContent>
    </Card>
  )
}

function SettledTable({ result }: { result: RebalanceScorecardResult }) {
  const isMobile = useIsMobile()
  if (result.outcomes.length === 0) return null
  if (isMobile) return <SettledTargetList outcomes={result.outcomes} />
  return (
    <Card>
      <CardHeader>
        <CardTitle>已结算的目标</CardTitle>
      </CardHeader>
      <CardContent>
        <DataTable minWidth={760}>
          <TableHeader>
            <TableRow className="text-left text-muted-foreground">
              <TableHead className="font-medium">代码</TableHead>
              <TableHead className="font-medium">名称</TableHead>
              <TableHead className="font-medium">方向</TableHead>
              <TableHead className="text-right font-medium">仓位</TableHead>
              <TableHead className="text-right font-medium">置信度</TableHead>
              <TableHead className="font-medium">区间</TableHead>
              <TableHead className="text-right font-medium">涨跌</TableHead>
              <TableHead className="text-right font-medium">超额</TableHead>
              <TableHead className="text-right font-medium">结果</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {result.outcomes.map((outcome) => (
              <TableRow key={`${outcome.run_id}-${outcome.code}`}>
                <TableCell className="font-medium tabular-nums">
                  <Link className="underline underline-offset-2" to={`/assets/${outcome.code}`}>
                    {outcome.code}
                  </Link>
                </TableCell>
                <TableCell>{outcome.name || '—'}</TableCell>
                <TableCell>{REBALANCE_DIRECTION_LABELS[outcome.direction] ?? outcome.direction}</TableCell>
                <TableCell className="text-right tabular-nums text-muted-foreground">
                  {pct(outcome.current_weight * 100)} → {pct(outcome.target_weight * 100)}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {outcome.confidence == null ? (
                    <span className="text-muted-foreground">未评级</span>
                  ) : (
                    outcome.confidence
                  )}
                </TableCell>
                <TableCell className="text-xs tabular-nums text-muted-foreground">
                  {outcome.entry_trade_date} → {outcome.eval_trade_date}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  <Delta value={outcome.return_pct} percent />
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {outcome.excess_return_pct == null ? (
                    <span className="text-muted-foreground">—</span>
                  ) : (
                    <>
                      <Delta value={outcome.excess_return_pct} percent />
                      {/* The market's own move under the difference: without it
                          "超额 -4%" cannot be told from a fund that fell. */}
                      <span className="block text-xs text-muted-foreground">
                        大盘 {outcome.market_return_pct == null ? '—' : `${outcome.market_return_pct.toFixed(2)}%`}
                      </span>
                    </>
                  )}
                </TableCell>
                <TableCell className="text-right">
                  {outcome.correct == null ? (
                    <span className="text-muted-foreground">持平</span>
                  ) : outcome.correct ? (
                    <span className="text-(--up)">判对</span>
                  ) : (
                    <span className="text-(--down)">判错</span>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </DataTable>
      </CardContent>
    </Card>
  )
}

/**
 * Skipped targets are grouped and counted rather than dropped. A number that
 * silently excluded a third of its input looks identical to one that did not.
 */
function SkippedCard({ result }: { result: RebalanceScorecardResult }) {
  if (result.skipped.length === 0) return null
  const groups = new Map<RebalanceSkipKind, number>()
  for (const skip of result.skipped) {
    groups.set(skip.kind, (groups.get(skip.kind) ?? 0) + 1)
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle>没有进入统计的目标</CardTitle>
      </CardHeader>
      <CardContent>
        <ul className="space-y-1 text-sm">
          {[...groups.entries()].map(([kind, count]) => (
            <li key={kind} className="flex justify-between border-t border-border py-1.5 first:border-t-0 first:pt-0">
              <span>{SKIP_GROUP_LABEL[kind] ?? kind}</span>
              <span className="tabular-nums text-muted-foreground">{count} 个</span>
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  )
}

/**
 * 调仓建议记分卡: every target the rebalance advised in the window, settled
 * against the fund's own net value.
 *
 * Separate from the verdict scorecard because they answer different questions —
 * one is "was the report's read on this holding right", the other is "was the
 * weight it told me to move to right" — and a single blended accuracy would let
 * a good half carry a bad one.
 */
export function RebalanceScorecard({ windowDays }: { windowDays: number }) {
  const query = useQuery({
    queryKey: ['rebalance-scorecard', windowDays],
    queryFn: () => fetchRebalanceScorecard(windowDays),
    staleTime: 10 * 60 * 1000,
  })

  if (query.isLoading) {
    return (
      <div className="space-y-4" role="status" aria-label="正在结算调仓建议">
        <Skeleton label="" className="h-40 w-full" />
        <Skeleton label="" className="h-48 w-full" />
      </div>
    )
  }
  if (query.isError) {
    return <ErrorState hint="未能取到调仓建议记分卡" error={query.error} onRetry={() => query.refetch()} />
  }
  const result = query.data!
  if (result.scorecard.targets_total === 0) {
    return (
      <EmptyState
        title="这个窗口里还没有调仓建议"
        hint={`对组合生成一次调仓建议就会产生目标仓位；它们要满 ${result.horizon_days} 个交易日才会在这里结算出结果。`}
      />
    )
  }
  return (
    <>
      <Headline result={result} />
      <ConfidenceSplit result={result} />
      <DirectionSplit result={result} />
      <SettledTable result={result} />
      <SkippedCard result={result} />
      <Card>
        <CardHeader>
          <CardTitle>口径说明</CardTitle>
        </CardHeader>
        <CardContent>
          <ul className="list-disc space-y-1 pl-5 text-sm text-muted-foreground">
            {result.scorecard.caveats.map((caveat) => (
              <li key={caveat}>{caveat}</li>
            ))}
          </ul>
        </CardContent>
      </Card>
    </>
  )
}
