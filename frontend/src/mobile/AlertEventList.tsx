import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import type { AlertEvent } from '@/lib/alert-api'
import { formatDateTime } from '@/lib/format-date'
import { formatMetricValue } from '@/lib/format-number'
import { severityStyle } from '@/lib/severity'
import { cn } from '@/lib/utils'
import { ListSection } from './ListSection'

/**
 * A fired alert, on a phone.
 *
 * Not a `ListRow`: that shape truncates its title, and here the title is the
 * message — the one field the reader opened the page for. Truncating 「组合回撤
 * -12.3%，超过阈值 -10%」 to 「组合回撤 -12.3%，超过…」 throws away the half that
 * says how bad it is. So the message gets its own line and is allowed to wrap.
 *
 * The desktop table's seven columns become three lines: who and how bad, what
 * happened, and when with the two numbers behind it. 观测/阈值 stay because
 * without them the message is an assertion and with them it is a measurement.
 */
function EventRow({ event, portfolioName, ruleName, ruleExists }: {
  event: AlertEvent
  portfolioName?: string
  ruleName?: string
  /** False for a deleted rule: it still names its own events, but has no page. */
  ruleExists: boolean
}) {
  const severity = severityStyle(event.severity)
  const body = (
    <>
      <div className="flex items-center gap-2">
        <span className={cn('shrink-0 rounded-full border px-1.5 py-0.5 text-[11px] leading-none', severity.cls)}>
          {severity.label}
        </span>
        <span className="min-w-0 truncate text-xs text-muted-foreground">
          {portfolioName ?? '—'}
          {ruleName ? ` · ${ruleName}` : ''}
          {ruleName && !ruleExists ? '（规则已删除）' : ''}
        </span>
      </div>
      {/* Two lines at most: past that a single noisy rule pushes the rest of the
          history off the screen, and the first two lines carry the figure. */}
      <p className="mt-1 line-clamp-2 text-sm text-foreground">{event.message}</p>
      <p className="mt-1 text-xs tabular-nums text-muted-foreground">
        {formatDateTime(event.fired_at)} · 观测 {formatMetricValue(event.observed_value)} / 阈值{' '}
        {formatMetricValue(event.threshold)}
      </p>
    </>
  )

  // The row goes where the reader is going next: the book that fired it. The
  // rule is named above but is not the destination — you open an alert to see
  // what happened to your money, not to edit the rule that noticed.
  return portfolioName ? (
    <Link to={`/portfolios/${event.portfolio_id}?tab=overview`} className="block px-4 py-3 active:bg-accent">
      {body}
    </Link>
  ) : (
    <div className="px-4 py-3">{body}</div>
  )
}

export function AlertEventList({ events, portfolioNameOf, ruleNameOf, ruleExists, footer }: {
  events: AlertEvent[]
  portfolioNameOf: (id: string) => string | undefined
  ruleNameOf: (event: AlertEvent) => string | undefined
  ruleExists: (ruleId: string) => boolean
  /** 加载更多 and the export block, inside the same surface as the rows. */
  footer?: ReactNode
}) {
  return (
    <>
      <ListSection title="最近触发">
        {events.map((event) => (
          <EventRow
            key={event.id}
            event={event}
            portfolioName={portfolioNameOf(event.portfolio_id)}
            ruleName={ruleNameOf(event)}
            ruleExists={ruleExists(event.rule_id)}
          />
        ))}
        {events.length === 0 && (
          <p className="px-4 py-3 text-sm text-muted-foreground">没有匹配的记录。</p>
        )}
      </ListSection>
      {footer}
    </>
  )
}
