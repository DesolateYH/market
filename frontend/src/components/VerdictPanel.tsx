import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { InlineEmpty } from '@/components/states'
import { ConfidenceBar } from '@/components/ConfidenceBar'
import type { AssetDetail } from '@/lib/ask-api'
import {
  listRunVerdicts,
  VERDICT_ACTION_LABELS,
  type Verdict,
  type VerdictAction,
} from '@/lib/verdict-api'

// Buy-side actions take the up colour, sell-side the down colour, matching the
// 红涨绿跌 semantics used everywhere else. hold and watch are deliberately
// neutral: they are not weaker versions of a direction, they are the absence of
// one, and colouring them would imply a lean the verdict does not have.
const ACTION_CLASS: Record<VerdictAction, string> = {
  add: 'bg-[color-mix(in_srgb,var(--up)_15%,transparent)] text-(--up)',
  exit: 'bg-[color-mix(in_srgb,var(--down)_15%,transparent)] text-(--down)',
  trim: 'bg-[color-mix(in_srgb,var(--down)_15%,transparent)] text-(--down)',
  hold: 'bg-muted text-muted-foreground',
  watch: 'bg-muted text-muted-foreground',
}

function VerdictCard({ verdict }: { verdict: Verdict }) {
  return (
    <li className="rounded-lg border border-border p-3">
      <div className="flex flex-wrap items-center gap-2">
        <span className={`rounded px-1.5 py-0.5 text-xs font-medium ${ACTION_CLASS[verdict.action]}`}>
          {VERDICT_ACTION_LABELS[verdict.action] ?? verdict.action}
        </span>
        <span className="font-medium tabular-nums">{verdict.code}</span>
        <span className="text-sm text-muted-foreground">{verdict.name || '—'}</span>
        <span className="ml-auto text-xs text-muted-foreground">{verdict.horizon_days} 个交易日后评估</span>
      </div>
      <div className="mt-2">
        <ConfidenceBar value={verdict.confidence} />
      </div>
      {verdict.rationale ? <p className="mt-2 text-sm text-foreground">{verdict.rationale}</p> : null}
      {verdict.key_assumption ? (
        <p className="mt-1.5 text-sm text-muted-foreground">
          <span className="font-medium text-foreground">关键假设：</span>
          {verdict.key_assumption}
        </p>
      ) : (
        // Saying it is missing is the point: a judgement whose premise was never
        // stated cannot be reviewed for what it actually got wrong.
        <p className="mt-1.5 text-sm text-muted-foreground">未给出关键假设，事后无法复盘它错在哪</p>
      )}
    </li>
  )
}

/**
 * VerdictPanel shows the machine-readable half of one analysis, above the prose.
 *
 * It exists so the report can be scored later; showing it here is what makes the
 * scorecard's numbers traceable back to a specific claim.
 */
export function VerdictPanel({ runId }: { runId: string }) {
  const query = useQuery({
    queryKey: ['run-verdicts', runId],
    queryFn: () => listRunVerdicts(runId),
    staleTime: 5 * 60 * 1000,
  })

  if (query.isLoading) {
    return <Skeleton className="h-32 w-full" role="status" aria-label="正在加载结构化判断" />
  }
  // A missing verdict set is not an error worth a red panel: generation is a
  // second call that degrades to a warning on the run, and the report above is
  // unaffected.
  if (query.isError || (query.data ?? []).length === 0) {
    return null
  }

  const verdicts = query.data!
  return (
    <Card>
      <CardHeader>
        <CardTitle>结构化判断</CardTitle>
      </CardHeader>
      <CardContent>
        <p className="mb-3 text-xs text-muted-foreground">
          这些判断会在各自的评估窗口到期后与真实净值对账，汇总进
          <Link className="mx-1 underline underline-offset-2" to="/verdict-scorecard">判断记分卡</Link>。
          维持与观察没有方向，不计入方向准确率。
        </p>
        <ul className="space-y-2">
          {verdicts.map((verdict) => (
            <VerdictCard key={verdict.id} verdict={verdict} />
          ))}
        </ul>
      </CardContent>
    </Card>
  )
}

/** The per-code score, as the asset detail endpoint returns it. */
type VerdictCodeScore = NonNullable<AssetDetail['verdict_score']>

/** What one settled judgement turned out to be. */
type VerdictSettlement = { return_pct: number; correct: boolean | null }

/**
 * VerdictTimeline lists a code's judgements, each labelled with how it turned out
 * where that is known.
 *
 * A timeline of confident-sounding calls with no outcomes beside them is the least
 * useful shape this data can take: it reads as a record of insight whether or not
 * any of it was right.
 */
export function VerdictTimeline({
  verdicts,
  score,
}: {
  verdicts: Verdict[]
  score?: VerdictCodeScore
}) {
  if (verdicts.length === 0) {
    return <InlineEmpty hint="这只标的还没有被结构化判断过：对包含它的组合发起一次分析后就会出现。" />
  }
  const settled = new Map<string, VerdictSettlement>(
    (score?.outcomes ?? []).map((o) => [o.verdict_id, { return_pct: o.return_pct, correct: o.correct }]),
  )
  return (
    <>
      {score ? <ScoreLine score={score} /> : null}
      <ul className="space-y-2">
        {verdicts.map((verdict) => (
          <li key={verdict.id} className="rounded-lg border border-border p-3">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-xs tabular-nums text-muted-foreground">{verdict.verdict_date}</span>
              <span className={`rounded px-1.5 py-0.5 text-xs font-medium ${ACTION_CLASS[verdict.action]}`}>
                {VERDICT_ACTION_LABELS[verdict.action] ?? verdict.action}
              </span>
              <span className="text-xs text-muted-foreground">置信度 {verdict.confidence}</span>
              <Settlement settlement={settled.get(verdict.id)} />
              <span className="ml-auto text-xs text-muted-foreground">{verdict.horizon_days} 个交易日</span>
            </div>
            {verdict.rationale ? <p className="mt-1.5 text-sm">{verdict.rationale}</p> : null}
          </li>
        ))}
      </ul>
    </>
  )
}

/** The per-row label. Absent means unsettled, which is not a miss. */
function Settlement({ settlement }: { settlement?: VerdictSettlement }) {
  if (!settlement) return null
  const move = `${settlement.return_pct >= 0 ? '+' : ''}${settlement.return_pct.toFixed(1)}%`
  if (settlement.correct == null) {
    // A price that did not move at all is neither right nor wrong.
    return <span className="text-xs text-muted-foreground">持平 {move}</span>
  }
  return (
    <span className={settlement.correct ? 'text-xs text-up' : 'text-xs text-down'}>
      {settlement.correct ? '判对' : '判错'} {move}
    </span>
  )
}

/**
 * ScoreLine is the total under which the rows are read.
 *
 * Every excluded judgement is named rather than dropped: 维持/观察 have no direction
 * to be wrong about, a horizon that has not elapsed is a pending answer, and a
 * missing price history is nobody's fault. Silently shrinking the denominator would
 * make either a good or a bad record out of whatever survived.
 */
function ScoreLine({ score }: { score: VerdictCodeScore }) {
  const excluded: string[] = []
  if (score.not_directional > 0) excluded.push(`${score.not_directional} 次维持/观察不计方向`)
  if (score.pending_count > 0) excluded.push(`${score.pending_count} 次还没到评估时点`)
  if (score.unscorable_count > 0) excluded.push(`${score.unscorable_count} 次取不到净值无法评估`)

  return (
    <p className="mb-3 text-sm text-muted-foreground">
      {score.scored === 0 ? (
        `这只标的的 ${score.total} 次判断还没有一次可以评估。`
      ) : (
        <>
          已结算 {score.scored} 次：
          <span className="font-medium text-up">判对 {score.correct_count}</span>
          {' / '}
          <span className="font-medium text-down">判错 {score.wrong_count}</span>
          {score.flat_count > 0 ? ` / 持平 ${score.flat_count}` : ''}
          {/* Withheld below the sample floor: an average over two calls looks like
              a measurement and is an anecdote. */}
          {score.avg_return_pct != null ? `，平均 ${score.avg_return_pct.toFixed(1)}%` : ''}
          {/* The raw average cannot tell a good call from a good quarter: a run
              of adds through a rising market answers it on its own. */}
          {score.avg_excess_return_pct != null
            ? `（同期大盘之上 ${score.avg_excess_return_pct.toFixed(1)}%，${score.excess_compared_count} 次可比）`
            : ''}
        </>
      )}
      {excluded.length > 0 ? `另有 ${excluded.join('、')}。` : ''}
      {/* Past the cap `total` above is the rows that were read, not this code's
          whole history, and it is printed as if it were. */}
      {score.scan_truncated ? `只统计了最近 ${score.scan_limit} 次判断，更早的没有计入。` : ''}
    </p>
  )
}
