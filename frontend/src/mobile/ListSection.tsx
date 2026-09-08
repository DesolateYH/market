import { Children, type ReactNode } from 'react'
import { cn } from '@/lib/utils'

/**
 * The container a run of `ListRow`s sits in.
 *
 * Full-bleed: `-mx-4` cancels the shell's page padding so the dividers reach both
 * edges, which is what makes a list read as one surface rather than a stack of
 * boxes. The rows keep their own `px-4`, so the text still lines up with
 * everything else on the page.
 */
export function ListSection({ title, action, children, className }: {
  title?: string
  /** A sort control or a "see all" link, right of the title. */
  action?: ReactNode
  children: ReactNode
  className?: string
}) {
  // A list with no rows in it is not a list. The row container carries
  // `border-y`, so an empty array painted two full-width hairlines with nothing
  // between them — and the phone branch of six pages renders this beside, not
  // instead of, the page's own loading / error / empty state. The desktop branch
  // maps the same rows into a grid, which is simply invisible when empty, so
  // this only ever showed on a phone.
  //
  // `Children.toArray` drops null, undefined and booleans, which is what makes
  // `{cond && <Row/>}` count as nothing rather than as one child.
  if (Children.toArray(children).length === 0) return null

  return (
    <section className={cn('-mx-4', className)}>
      {(title || action) && (
        <div className="flex items-center justify-between gap-2 px-4 pb-1.5">
          {title && <h2 className="text-xs font-medium text-muted-foreground">{title}</h2>}
          {action}
        </div>
      )}
      <div className="divide-y divide-border border-y border-border bg-card">{children}</div>
    </section>
  )
}
