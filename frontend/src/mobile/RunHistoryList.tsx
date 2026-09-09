import { Link } from 'react-router-dom'
import { Trash2 } from 'lucide-react'
import type { RunSummary } from '@/lib/portfolio-api'
import { Delta } from '@/components/Delta'
import { formatDateTime } from '@/lib/format-date'
import { formatAmount } from '@/lib/format-number'
import { runStatusClass, runStatusLabel, triggerLabel } from '@/lib/run-labels'
import { ListSection } from './ListSection'

/**
 * 分析历史, as rows.
 *
 * A daily schedule turns this into hundreds of near-identical rows, so the two
 * fields that tell one run from the next — how many positions it covered and how
 * many warnings it raised — have to be on the row. On the desktop they are
 * columns five and six of six, i.e. off a 390px screen; so was the delete, which
 * is the only way in the UI to clear a failed run out.
 */
export function RunHistoryList({ runs, hrefOf, onDelete, deleteDisabled }: {
  runs: RunSummary[]
  hrefOf: (run: RunSummary) => string
  onDelete: (run: RunSummary) => void
  deleteDisabled: boolean
}) {
  return (
    <ListSection>
      {runs.map((run) => (
        <div key={run.id} className="flex items-start gap-1 pr-2">
          <Link to={hrefOf(run)} className="min-w-0 flex-1 py-3 pl-4 active:bg-accent">
            <div className="flex items-baseline gap-2">
              <span className="min-w-0 flex-1 truncate text-sm font-medium tabular-nums">
                {formatDateTime(run.started_at)}
              </span>
              <span className={`shrink-0 text-xs ${runStatusClass(run.status)}`}>{runStatusLabel(run.status)}</span>
            </div>
            <div className="mt-0.5 truncate text-xs text-muted-foreground">
              {triggerLabel(run.triggered_by)} · 持仓 {run.holdings_count}
              {run.warnings_count > 0 ? ` · 警告 ${run.warnings_count}` : ''}
            </div>
          </Link>
          <button
            type="button"
            aria-label={`删除 ${formatDateTime(run.started_at)} 的分析记录`}
            disabled={deleteDisabled}
            onClick={() => onDelete(run)}
            className="mt-2 inline-flex size-11 shrink-0 items-center justify-center rounded-md text-muted-foreground active:bg-accent disabled:opacity-50"
          >
            <Trash2 className="size-4" />
          </button>
        </div>
      ))}
    </ListSection>
  )
}

/**
 * 与上次分析对比, as rows.
 *
 * The desktop row is a name opposite 「¥12,000 → ¥15,000」 and a delta. Those two
 * are about 150px of a 390px screen, which leaves a fund name three characters
 * wide — and the name is how you know which position moved. Two lines instead:
 * the name gets the width, the movement gets its own row under it.
 */
export function HoldingChangeList({ changes }: {
  changes: { code: string; name?: string; prev: number; curr: number; delta: number }[]
}) {
  return (
    <ListSection>
      {changes.map((c) => (
        <div key={c.code} className="px-4 py-2.5">
          <div className="truncate text-sm font-medium">
            {c.name || c.code}
            {c.name ? <span className="ml-1 text-xs font-normal text-muted-foreground">{c.code}</span> : null}
          </div>
          <div className="mt-0.5 flex items-baseline justify-between gap-3 text-xs tabular-nums">
            <span className="text-muted-foreground">{formatAmount(c.prev)} → {formatAmount(c.curr)}</span>
            <Delta value={c.delta} digits={0} />
          </div>
        </div>
      ))}
    </ListSection>
  )
}
