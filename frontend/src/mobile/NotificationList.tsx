import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { Trash2 } from 'lucide-react'
import type { Notification } from '@/lib/notification-api'
import { formatDateTime } from '@/lib/format-date'
import { severityStyle } from '@/lib/severity'
import { cn } from '@/lib/utils'
import { ListSection } from './ListSection'

/**
 * The inbox, on a phone.
 *
 * A `Card` per notification is about 150px — two and a half of them to a screen
 * for what is a list of one-line events. Worse, the card's header put the title
 * between a 「标记已读」 button and a delete button, which on a 390px screen left
 * the title about 120px: 「核心组合回撤超过…」 truncated before it said what
 * happened.
 *
 * The row drops that button rather than the title. The page already marks rows
 * read as they are rendered — that is what the bell's count means — so the
 * button was a second way to do something that had already happened, paid for in
 * the width of the sentence the reader came to read.
 *
 * Delete keeps a control of its own: it is the one thing here that cannot be
 * undone, and it must not be reachable by mis-tapping the row.
 */
function NotificationRow({ notification, to, onDelete }: {
  notification: Notification
  /** Where this came from. Absent for a notification with nothing to open. */
  to: string | null
  onDelete: (notification: Notification) => void
}) {
  const severity = severityStyle(notification.severity)
  const unread = !notification.read_at
  const body: ReactNode = (
    <>
      <div className="flex items-center gap-2">
        <span className={cn('shrink-0 rounded-full border px-1.5 py-0.5 text-[11px] leading-none', severity.cls)}>
          {severity.label}
        </span>
        <span className="min-w-0 flex-1 truncate text-sm font-medium">{notification.title}</span>
        {unread && <span aria-label="未读" className="size-2 shrink-0 rounded-full bg-indigo-500" />}
      </div>
      <p className="mt-1 line-clamp-2 text-sm text-muted-foreground">{notification.body_md}</p>
      {/* The in-app copy always succeeds, so an email that never arrived looks
          exactly like one that did. This is the only place anyone finds out. */}
      {notification.delivery_error ? (
        <p className="mt-1 text-xs text-amber-700 dark:text-amber-400">
          这条只到了站内：{notification.delivery_error}
        </p>
      ) : null}
      <p className="mt-1 text-xs tabular-nums text-muted-foreground">{formatDateTime(notification.created_at)}</p>
    </>
  )

  return (
    <div className={cn('flex items-start gap-1 pr-2', notification.read_at && 'opacity-60')}>
      {to ? (
        <Link to={to} className="min-w-0 flex-1 py-3 pl-4 active:bg-accent">{body}</Link>
      ) : (
        <div className="min-w-0 flex-1 py-3 pl-4">{body}</div>
      )}
      <button
        type="button"
        aria-label={`删除通知 ${notification.title}`}
        onClick={() => onDelete(notification)}
        className="mt-2 inline-flex size-9 shrink-0 items-center justify-center rounded-md text-muted-foreground active:bg-accent"
      >
        <Trash2 className="size-4" />
      </button>
    </div>
  )
}

export function NotificationList({ notifications, linkOf, onDelete }: {
  notifications: Notification[]
  linkOf: (notification: Notification) => string | null
  onDelete: (notification: Notification) => void
}) {
  return (
    <ListSection>
      {notifications.map((notification) => (
        <NotificationRow
          key={notification.id}
          notification={notification}
          to={linkOf(notification)}
          onDelete={onDelete}
        />
      ))}
    </ListSection>
  )
}
