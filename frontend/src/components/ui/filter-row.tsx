import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/**
 * One labelled row of filter chips.
 *
 * Wrapping is right on a desktop, where a row of pills costs a line. On a phone
 * it is not: 范围, 来源 and 分类 stacked, each wrapping to two or three lines of
 * 44px pills, put 300px of filters above the first article on a 390px screen —
 * so the page opened on its own controls.
 *
 * One scrolling row each instead, full-bleed so the swipe starts at the screen
 * edge. `-mx-4` cancels exactly the shell's own `px-4`, which is the same trick
 * `PageHeader` uses for a page's action buttons, and `overscroll-contain` stops
 * the swipe from being handed to the page once the strip ends.
 *
 * The trade is that a filter can be off-screen. That is the better failure: an
 * off-screen chip is one swipe away, whereas 300px of filters pushes the content
 * off-screen for everyone, every time.
 */
export function FilterRow({ label, children, className }: {
  label?: string
  children: ReactNode
  className?: string
}) {
  return (
    <div
      className={cn(
        'flex items-center gap-2 md:flex-wrap',
        'max-md:-mx-4 max-md:overflow-x-auto max-md:overscroll-x-contain max-md:px-4 max-md:[&>*]:shrink-0',
        className,
      )}
    >
      {label ? <span className="shrink-0 text-xs text-muted-foreground">{label}</span> : null}
      {children}
    </div>
  )
}
