import { cn } from '@/lib/utils'

/**
 * A loading placeholder.
 *
 * It announces itself. A pulsing grey box is a purely visual cue: to a screen
 * reader the page was simply empty and then, some seconds later, had content in
 * it, with nothing in between to say it was working. `role="status"` with an
 * off-screen label makes "加载中" the announcement, and `aria-busy` marks the
 * region so a reader can skip past it rather than walk an empty box.
 *
 * `label` overrides the wording where the page has several regions loading
 * independently and "加载中" three times would say nothing useful.
 */
export function Skeleton({ className, label = '加载中', ...props }: React.HTMLAttributes<HTMLDivElement> & { label?: string }) {
  return (
    <div
      role="status"
      aria-busy="true"
      className={cn('animate-pulse rounded-md bg-muted', className)}
      {...props}
    >
      <span className="sr-only">{label}</span>
    </div>
  )
}
