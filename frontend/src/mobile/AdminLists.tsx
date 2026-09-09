import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { KeyRound, MoreHorizontal, Settings2, Trash2 } from 'lucide-react'
import { formatDateTime } from '@/lib/format-date'
import type { LoginEvent } from '@/lib/login-events-api'
import { runStatusClass, runStatusLabel, triggerLabel } from '@/lib/run-labels'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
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

/**
 * 已有账号, as rows with their three actions behind one control.
 *
 * On a desktop the row is a name opposite 「AI 与数据源配置」「重置口令」「删除」.
 * Those three labels alone are wider than a 390px screen, so on a phone they
 * overflowed the card — and the one that ran off the edge was 删除, which takes
 * the account's portfolios, trades, alerts and reports with it.
 *
 * A menu also lets the destructive item say what it destroys: 删除账号 rather
 * than 删除, which in a row of three buttons could have meant any of them.
 */
export function AccountList({ accounts, onConfigure, onResetPassphrase, onDelete }: {
  accounts: { id: string; name: string; role: string }[]
  onConfigure: (id: string) => void
  onResetPassphrase: (id: string) => void
  onDelete: (id: string) => void
}) {
  return (
    <ListSection>
      {accounts.map((account) => (
        <div key={account.id} className="flex items-center gap-3 px-4 py-2.5">
          <div className="min-w-0 flex-1">
            <div className="truncate text-sm font-medium">{account.name}</div>
            <div className="mt-0.5 text-xs text-muted-foreground">
              {account.role === 'admin' ? '管理员' : '普通用户'}
            </div>
          </div>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                aria-label={`${account.name} 的操作`}
                className="inline-flex size-11 shrink-0 items-center justify-center rounded-md text-muted-foreground active:bg-accent"
              >
                <MoreHorizontal className="size-4" />
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-44">
              <DropdownMenuItem onSelect={() => onConfigure(account.id)}>
                <Settings2 className="size-4" /> AI 与数据源配置
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => onResetPassphrase(account.id)}>
                <KeyRound className="size-4" /> 重置口令
              </DropdownMenuItem>
              {/* The only irreversible item in the menu, and the only one
                  coloured: the other two are recoverable mistakes. */}
              <DropdownMenuItem className="text-destructive focus:text-destructive" onSelect={() => onDelete(account.id)}>
                <Trash2 className="size-4" /> 删除账号
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      ))}
    </ListSection>
  )
}
