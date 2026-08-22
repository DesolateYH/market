import type { ReactNode } from 'react'
import axios from 'axios'
import { AlertCircle, Inbox } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { getApiErrorMessage } from '@/lib/api'
import { cn } from '@/lib/utils'

export function PageHeader({ title, subtitle, actions, className }: {
  title: string
  subtitle?: string
  actions?: ReactNode
  className?: string
}) {
  return (
    <div className={cn('flex flex-wrap items-start justify-between gap-3', className)}>
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-foreground">{title}</h1>
        {subtitle && <p className="mt-1 text-sm text-muted-foreground">{subtitle}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  )
}

export function EmptyState({ icon, title, hint, action, className }: {
  icon?: ReactNode
  title: string
  hint?: string
  action?: ReactNode
  className?: string
}) {
  return (
    <div className={cn('flex flex-col items-center justify-center rounded-lg border border-dashed border-border px-6 py-12 text-center', className)}>
      <div className="mb-3 text-muted-foreground">{icon ?? <Inbox className="h-8 w-8" />}</div>
      <p className="text-sm font-medium text-foreground">{title}</p>
      {hint && <p className="mt-1 text-sm text-muted-foreground">{hint}</p>}
      {action && <div className="mt-4">{action}</div>}
    </div>
  )
}

/**
 * The empty case for a list living inside a card, where the full EmptyState's
 * dashed box and 3rem of padding would dwarf the card it sits in.
 *
 * `hint` is required rather than optional, which is the point of the component.
 * Four dashboard cards each rendered a bare 「暂无」, and scanning the page you
 * could not tell whether that meant "nothing has happened", "nothing is
 * configured" or "the thing is off" — three states with different next actions.
 */
export function InlineEmpty({ hint, action, className }: {
  hint: string
  action?: ReactNode
  className?: string
}) {
  return (
    <div className={cn('py-1 text-sm text-muted-foreground', className)}>
      <p>{hint}</p>
      {action && <div className="mt-2">{action}</div>}
    </div>
  )
}

/**
 * Statuses where asking again can plausibly get a different answer: no response
 * at all (the request never landed), the server admitting a fault, and the two
 * "come back later" codes. Every other 4xx is a verdict on the request itself —
 * 404 组合不存在, 403 权限不足 — and answers the same way however many times it is
 * asked, so offering 重试 for it is a button that cannot work on the one screen
 * where the user is already stuck.
 */
function isWorthRetrying(error: unknown): boolean {
  if (!axios.isAxiosError(error)) return true
  const status = error.response?.status
  if (status == null) return true
  if (status >= 500) return true
  return status === 408 || status === 425 || status === 429
}

export function ErrorState({ title = '加载失败', error, hint, onRetry, className }: {
  title?: string
  /**
   * The failed request. The backend writes its messages for this audience
   * ("组合不存在", "行情数据源暂时不可用，请稍后重试"), and without it all of that is
   * thrown away: the toast that carried it is gone by the time the user reads
   * the page, and a reload never raises it again.
   */
  error?: unknown
  /** Static context — which thing failed to load, when the URL alone won't say. */
  hint?: string
  onRetry?: () => void
  className?: string
}) {
  const reason = error == null ? undefined : getApiErrorMessage(error)
  const retriable = error == null || isWorthRetrying(error)
  return (
    <div className={cn('flex flex-col items-center justify-center rounded-lg border border-destructive/30 bg-destructive/5 px-6 py-12 text-center', className)}>
      <AlertCircle className="mb-3 h-8 w-8 text-destructive" />
      <p className="text-sm font-medium text-foreground">{title}</p>
      {hint && <p className="mt-1 text-sm text-muted-foreground">{hint}</p>}
      {/* Skipped when it repeats the hint: several callers name the very thing
          the server named. */}
      {reason && reason !== hint && <p className="mt-1 text-sm text-muted-foreground">{reason}</p>}
      {onRetry && retriable && <Button variant="outline" size="sm" className="mt-4" onClick={onRetry}>重试</Button>}
    </div>
  )
}
