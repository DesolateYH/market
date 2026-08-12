import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { InlineEmpty } from '@/components/states'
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
  add: 'bg-[color-mix(in_srgb,var(--up)_15%,transparent)] text-[var(--up)]',
  exit: 'bg-[color-mix(in_srgb,var(--down)_15%,transparent)] text-[var(--down)]',
  trim: 'bg-[color-mix(in_srgb,var(--down)_15%,transparent)] text-[var(--down)]',
  hold: 'bg-muted text-muted-foreground',
  watch: 'bg-muted text-muted-foreground',
}

function ConfidenceBar({ value }: { value: number }) {
  return (
    <div className="flex items-center gap-2">
      <div className="h-1.5 w-16 overflow-hidden rounded-full bg-muted" aria-hidden>
        <div className="h-full rounded-full bg-foreground/60" style={{ width: `${Math.min(100, Math.max(0, value))}%` }} />
      </div>
      <span className="text-xs tabular-nums text-muted-foreground">置信度 {value}</span>
    </div>
  )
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

export function VerdictTimeline({ verdicts }: { verdicts: Verdict[] }) {
  if (verdicts.length === 0) {
    return <InlineEmpty hint="这只标的还没有被结构化判断过：对包含它的组合发起一次分析后就会出现。" />
  }
  return (
    <ul className="space-y-2">
      {verdicts.map((verdict) => (
        <li key={verdict.id} className="rounded-lg border border-border p-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs tabular-nums text-muted-foreground">{verdict.verdict_date}</span>
            <span className={`rounded px-1.5 py-0.5 text-xs font-medium ${ACTION_CLASS[verdict.action]}`}>
              {VERDICT_ACTION_LABELS[verdict.action] ?? verdict.action}
            </span>
            <span className="text-xs text-muted-foreground">置信度 {verdict.confidence}</span>
            <span className="ml-auto text-xs text-muted-foreground">{verdict.horizon_days} 个交易日</span>
          </div>
          {verdict.rationale ? <p className="mt-1.5 text-sm">{verdict.rationale}</p> : null}
        </li>
      ))}
    </ul>
  )
}
