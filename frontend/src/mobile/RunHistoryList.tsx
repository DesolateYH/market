import { Link } from 'react-router-dom'
import { Trash2 } from 'lucide-react'
import type { RunSummary } from '@/lib/portfolio-api'
import { formatDateTime } from '@/lib/format-date'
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
            className="mt-2 inline-flex size-9 shrink-0 items-center justify-center rounded-md text-muted-foreground active:bg-accent disabled:opacity-50"
          >
            <Trash2 className="size-4" />
          </button>
        </div>
      ))}
    </ListSection>
  )
}
