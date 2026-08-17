import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { ToggleButton } from '@/components/ui/toggle'
import { EmptyState, ErrorState, PageHeader } from '@/components/states'
import { Delta } from '@/components/Delta'
import {
  fetchVerdictScorecard,
  VERDICT_ACTION_LABELS,
  type VerdictScorecardResult,
  type VerdictSkipKind,
} from '@/lib/verdict-api'

const WINDOWS = [90, 180, 365] as const

const SKIP_GROUP_LABEL: Record<VerdictSkipKind, string> = {
  not_directional: '维持/观察，没有方向',
  not_due: '还不到评估时点',
  no_entry_nav: '判断时未留痕，无法评估',
  nav_unavailable: '净值取不到，本次无法评估',
}

const pct = (value: number | null, digits = 1) =>
  value == null ? '—' : `${value.toFixed(digits)}%`

/**
 * Denominator is rendered before any figure it qualifies, on purpose. "62% 准确率"
 * over eight judgements and over eighty are different claims, and the reader has
 * to see which one this is first.
 */
function Headline({ result }: { result: VerdictScorecardResult }) {
  const { scorecard } = result
  return (
    <Card>
      <CardHeader>
        <CardTitle>方向准确率</CardTitle>
      </CardHeader>
      <CardContent>
        <p className="text-sm text-muted-foreground">{scorecard.denominator_note}</p>
        <div className="mt-4 grid gap-4 sm:grid-cols-3">
          <div>
            <p className="text-sm text-muted-foreground">方向判对的比例</p>
            <p className="mt-1 text-3xl font-bold tabular-nums">{pct(scorecard.accuracy_pct)}</p>
            <p className="mt-1 text-xs text-muted-foreground">
              对 {scorecard.correct_count} / 错 {scorecard.wrong_count}
              {scorecard.flat_count > 0 ? ` / 持平 ${scorecard.flat_count}` : null}
            </p>
          </div>
          <div>
            <p className="text-sm text-muted-foreground">平均区间收益</p>
            <p className="mt-1 text-3xl font-bold tabular-nums">
              {scorecard.avg_return_pct == null ? '—' : <Delta value={scorecard.avg_return_pct} percent />}
            </p>
            <p className="mt-1 text-xs text-muted-foreground">已结算判断在各自窗口内的净值变化</p>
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

/**
 * The bucket table is the reason confidence is recorded at all: if the high band
 * is less accurate than the low one, the model is confidently wrong, and an
 * overall figure averages exactly that away.
 */
function ConfidenceTable({ result }: { result: VerdictScorecardResult }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>按置信度拆分</CardTitle>
      </CardHeader>
      <CardContent>
        <p className="mb-3 text-xs text-muted-foreground">
          如果高置信度一档反而更不准，说明这套分析在最有把握的时候错得最多——这比总准确率更值得看。
          样本不足 5 条的档位只给条数，不给比例。
        </p>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[460px] text-sm">
            <thead>
              <tr className="text-left text-muted-foreground">
                <th className="py-1.5 font-medium">置信度</th>
                <th className="py-1.5 text-right font-medium">已结算</th>
                <th className="py-1.5 text-right font-medium">对 / 错</th>
                <th className="py-1.5 text-right font-medium">准确率</th>
                <th className="py-1.5 text-right font-medium">平均收益</th>
              </tr>
            </thead>
            <tbody>
              {result.scorecard.confidence_buckets.map((bucket) => (
                <tr key={bucket.label} className="border-t border-border">
                  <td className="py-1.5">{bucket.label}</td>
                  <td className="py-1.5 text-right tabular-nums">{bucket.scored}</td>
                  <td className="py-1.5 text-right tabular-nums text-muted-foreground">
                    {bucket.correct_count} / {bucket.wrong_count}
                  </td>
                  <td className="py-1.5 text-right tabular-nums">
                    {bucket.accuracy_pct == null ? (
                      <span className="text-muted-foreground">样本不足</span>
                    ) : (
                      pct(bucket.accuracy_pct)
                    )}
                  </td>
                  <td className="py-1.5 text-right tabular-nums">
                    {bucket.avg_return_pct == null ? (
                      <span className="text-muted-foreground">—</span>
                    ) : (
                      <Delta value={bucket.avg_return_pct} percent />
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </CardContent>
    </Card>
  )
}

function ActionTable({ result }: { result: VerdictScorecardResult }) {
  if (result.scorecard.by_action.length === 0) return null
  return (
    <Card>
      <CardHeader>
        <CardTitle>按判断类型拆分</CardTitle>
      </CardHeader>
      <CardContent>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[420px] text-sm">
            <thead>
              <tr className="text-left text-muted-foreground">
                <th className="py-1.5 font-medium">判断</th>
                <th className="py-1.5 text-right font-medium">条数</th>
                <th className="py-1.5 text-right font-medium">已结算</th>
                <th className="py-1.5 text-right font-medium">准确率</th>
                <th className="py-1.5 text-right font-medium">平均收益</th>
              </tr>
            </thead>
            <tbody>
              {result.scorecard.by_action.map((row) => (
                <tr key={row.action} className="border-t border-border">
                  <td className="py-1.5">{row.label || VERDICT_ACTION_LABELS[row.action]}</td>
                  <td className="py-1.5 text-right tabular-nums">{row.total}</td>
                  <td className="py-1.5 text-right tabular-nums">{row.scored}</td>
                  <td className="py-1.5 text-right tabular-nums">
                    {row.accuracy_pct == null ? (
                      <span className="text-muted-foreground">不计方向</span>
                    ) : (
                      pct(row.accuracy_pct)
                    )}
                  </td>
                  <td className="py-1.5 text-right tabular-nums">
                    {row.avg_return_pct == null ? (
                      <span className="text-muted-foreground">—</span>
                    ) : (
                      <Delta value={row.avg_return_pct} percent />
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </CardContent>
    </Card>
  )
}

function SettledTable({ result }: { result: VerdictScorecardResult }) {
  if (result.outcomes.length === 0) return null
  return (
    <Card>
      <CardHeader>
        <CardTitle>已结算的判断</CardTitle>
      </CardHeader>
      <CardContent>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[620px] text-sm">
            <thead>
              <tr className="text-left text-muted-foreground">
                <th className="py-1.5 font-medium">代码</th>
                <th className="py-1.5 font-medium">名称</th>
                <th className="py-1.5 font-medium">判断</th>
                <th className="py-1.5 text-right font-medium">置信度</th>
                <th className="py-1.5 font-medium">区间</th>
                <th className="py-1.5 text-right font-medium">涨跌</th>
                <th className="py-1.5 text-right font-medium">结果</th>
              </tr>
            </thead>
            <tbody>
              {result.outcomes.map((outcome) => (
                <tr key={outcome.verdict_id} className="border-t border-border">
                  <td className="py-1.5 font-medium tabular-nums">
                    <Link className="underline underline-offset-2" to={`/assets/${outcome.code}`}>
                      {outcome.code}
                    </Link>
                  </td>
                  <td className="py-1.5">{outcome.name || '—'}</td>
                  <td className="py-1.5">{VERDICT_ACTION_LABELS[outcome.action] ?? outcome.action}</td>
                  <td className="py-1.5 text-right tabular-nums">{outcome.confidence}</td>
                  <td className="py-1.5 text-xs tabular-nums text-muted-foreground">
                    {outcome.entry_trade_date} → {outcome.eval_trade_date}
                  </td>
                  <td className="py-1.5 text-right tabular-nums">
                    <Delta value={outcome.return_pct} percent />
                  </td>
                  <td className="py-1.5 text-right">
                    {outcome.correct == null ? (
                      <span className="text-muted-foreground">持平</span>
                    ) : outcome.correct ? (
                      <span className="text-[var(--up)]">判对</span>
                    ) : (
                      <span className="text-[var(--down)]">判错</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </CardContent>
    </Card>
  )
}

/**
 * Skipped judgements are grouped and counted rather than dropped. A number that
 * silently excluded a third of its input looks identical to one that did not.
 */
function SkippedCard({ result }: { result: VerdictScorecardResult }) {
  if (result.skipped.length === 0) return null
  const groups = new Map<VerdictSkipKind, number>()
  for (const skip of result.skipped) {
    groups.set(skip.kind, (groups.get(skip.kind) ?? 0) + 1)
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle>没有进入统计的判断</CardTitle>
      </CardHeader>
      <CardContent>
        <ul className="space-y-1 text-sm">
          {[...groups.entries()].map(([kind, count]) => (
            <li key={kind} className="flex justify-between border-t border-border py-1.5 first:border-t-0 first:pt-0">
              <span>{SKIP_GROUP_LABEL[kind] ?? kind}</span>
              <span className="tabular-nums text-muted-foreground">{count} 条</span>
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  )
}

export function VerdictScorecardPage() {
  const [windowDays, setWindowDays] = useState<number>(180)
  const query = useQuery({
    queryKey: ['verdict-scorecard', windowDays],
    queryFn: () => fetchVerdictScorecard(windowDays),
    staleTime: 10 * 60 * 1000,
  })

  return (
    <div className="space-y-4">
      <PageHeader
        title="判断记分卡"
        subtitle="每次分析给出的结构化判断，在各自的评估窗口到期后与真实净值对账的结果。"
      />

      <div className="flex flex-wrap gap-2">
        {WINDOWS.map((days) => (
          <ToggleButton
            key={days}
            pressed={windowDays === days}
            onClick={() => setWindowDays(days)}
          >
            近 {days} 天
          </ToggleButton>
        ))}
      </div>

      {query.isLoading ? (
        <div className="space-y-4" role="status" aria-label="正在结算判断">
          <Skeleton label="" className="h-40 w-full" />
          <Skeleton label="" className="h-48 w-full" />
        </div>
      ) : query.isError ? (
        <ErrorState hint="未能取到判断记分卡" onRetry={() => query.refetch()} />
      ) : query.data!.scorecard.verdicts_total === 0 ? (
        <EmptyState
          title="这个窗口里还没有结构化判断"
          hint="对组合发起一次分析就会产生判断；它们要在各自的评估窗口（默认 20 个交易日）到期后才会出现在这里。"
        />
      ) : (
        <>
          <Headline result={query.data!} />
          <ConfidenceTable result={query.data!} />
          <ActionTable result={query.data!} />
          <SettledTable result={query.data!} />
          <SkippedCard result={query.data!} />
          <Card>
            <CardHeader>
              <CardTitle>口径说明</CardTitle>
            </CardHeader>
            <CardContent>
              <ul className="list-disc space-y-1 pl-5 text-sm text-muted-foreground">
                {query.data!.scorecard.caveats.map((caveat) => (
                  <li key={caveat}>{caveat}</li>
                ))}
              </ul>
            </CardContent>
          </Card>
        </>
      )}
    </div>
  )
}
