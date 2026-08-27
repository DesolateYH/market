import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { formatDateTime } from '@/lib/format-date'
import type { LoginEvent } from '@/lib/login-events-api'
import { runStatusClass, runStatusLabel, triggerLabel } from '@/lib/run-labels'
import { ListSection } from './ListSection'

/**
 * 报表运行, as rows.
 *
 * Six columns at `minWidth={640}`, and the sixth is the actions — 下载,
 * 重新生成, 删除. On a phone every one of them was off the right edge, which
 * left a list whose only purpose is getting at a file with no way to get at it.
 *
 * The actions get their own line under the run rather than a cramped column,
 * because a failed run has two of them and a completed one has two different
 * ones.
 */
export function ReportRunList({ runs, templateNameOf, actionsOf }: {
  runs: {
    id: string
    template_id: string
    generated_at: string
    output_format: string
    status: string
    triggered_by: string
    error_message?: string
  }[]
  /** Undefined for a template deleted since; the run keeps its own history. */
  templateNameOf: (templateId: string) => string | undefined
  actionsOf: (run: { id: string; template_id: string; status: string; generated_at: string }) => ReactNode
}) {
  return (
    <ListSection>
      {runs.map((run) => {
        const template = templateNameOf(run.template_id)
        return (
          <div key={run.id} className="px-4 py-3">
            <div className="flex items-baseline gap-3">
              <span className="min-w-0 flex-1 truncate text-sm font-medium">
                {/* A template deleted since stays plain text rather than a dead link. */}
                {template ? (
                  <Link to={`/reports/${run.template_id}/edit`} className="underline underline-offset-2">{template}</Link>
                ) : '—'}
              </span>
              <span className={`shrink-0 text-xs ${runStatusClass(run.status)}`}>{runStatusLabel(run.status)}</span>
            </div>
            <p className="mt-0.5 truncate text-xs tabular-nums text-muted-foreground">
              {formatDateTime(run.generated_at)} · {run.output_format.toUpperCase()} · {triggerLabel(run.triggered_by)}
            </p>
            {/* The reason a run failed is the only thing that makes the row
                actionable, so it wraps rather than truncating. */}
            {run.error_message ? (
              <p className="mt-0.5 text-xs text-destructive">{run.error_message}</p>
            ) : null}
            <div className="mt-1.5 flex flex-wrap items-center gap-4">{actionsOf(run)}</div>
          </div>
        )
      })}
    </ListSection>
  )
}

/** 调度的最近运行, as rows. The log line is the content, so it wraps. */
export function ScheduleRunList({ runs, linkOf }: {
  runs: { id: string; started_at: string; status: string; log: string }[]
  linkOf: (run: { log: string }) => { to: string; label: string } | null
}) {
  return (
    <ListSection>
      {runs.map((run) => {
        const link = linkOf(run)
        return (
          <div key={run.id} className="px-4 py-3">
            <div className="flex items-baseline gap-3">
              <span className="min-w-0 flex-1 truncate text-sm font-medium tabular-nums">
                {formatDateTime(run.started_at)}
              </span>
              <span className={`shrink-0 text-xs ${runStatusClass(run.status)}`}>{runStatusLabel(run.status)}</span>
            </div>
            <p className="mt-0.5 text-xs text-muted-foreground">
              {run.log}
              {link && (
                <Link to={link.to} className="ml-2 whitespace-nowrap text-primary underline underline-offset-2">
                  {link.label}
                </Link>
              )}
            </p>
          </div>
        )
      })}
    </ListSection>
  )
}

/**
 * 访问记录, as rows.
 *
 * The user agent is the widest field and the least often read, so it goes last
 * and wraps to two lines. It is not dropped: for an audit log, 「哪台设备」 is
 * half of what a row is for, and the desktop's `title` attribute holding the
 * full string is a tooltip no phone can open.
 */
export function LoginEventList({ events, typeLabel, typeClass }: {
  events: LoginEvent[]
  typeLabel: (type: LoginEvent['eventType']) => string
  typeClass: (type: LoginEvent['eventType']) => string
}) {
  return (
    <ListSection>
      {events.map((event) => (
        <div key={event.id} className="px-4 py-3">
          <div className="flex items-baseline gap-3">
            <span className="min-w-0 flex-1 truncate text-sm font-medium">
              {event.userName ?? <span className="text-muted-foreground">匿名</span>}
            </span>
            <span className={`shrink-0 text-xs ${typeClass(event.eventType)}`}>{typeLabel(event.eventType)}</span>
          </div>
          <p className="mt-0.5 truncate text-xs tabular-nums text-muted-foreground">
            {formatDateTime(event.createdAt)} · {event.ip}
          </p>
          <p className="mt-0.5 line-clamp-2 text-xs text-muted-foreground">{event.userAgent}</p>
        </div>
      ))}
    </ListSection>
  )
}
