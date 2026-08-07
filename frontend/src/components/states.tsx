import type { ReactNode } from 'react'
import { AlertCircle, Inbox } from 'lucide-react'
import { Button } from '@/components/ui/button'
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

export function ErrorState({ title = '加载失败', hint, onRetry, className }: {
  title?: string
  hint?: string
  onRetry?: () => void
  className?: string
}) {
  return (
    <div className={cn('flex flex-col items-center justify-center rounded-lg border border-destructive/30 bg-destructive/5 px-6 py-12 text-center', className)}>
      <AlertCircle className="mb-3 h-8 w-8 text-destructive" />
      <p className="text-sm font-medium text-foreground">{title}</p>
      {hint && <p className="mt-1 text-sm text-muted-foreground">{hint}</p>}
      {onRetry && <Button variant="outline" size="sm" className="mt-4" onClick={onRetry}>重试</Button>}
    </div>
  )
}
