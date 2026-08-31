import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/**
 * The row a form ends with.
 *
 * On a desktop it is what it always was: buttons sized to their labels, side by
 * side. On a phone they go full width and stack, for two reasons that are not
 * about fitting — 保存 and 取消 both fit a 390px screen easily.
 *
 * The first is aim. Every field above is a full-width control, so a 72px button
 * floating at the left edge under a column of them reads as another field
 * rather than the end of the form, and it is the one thing on the page that has
 * to be found without looking.
 *
 * The second is that 取消 on these pages leaves the page, sometimes discarding
 * what was typed. Beside a same-sized 保存 that is a 4mm miss away from the
 * button that keeps it; stacked, they are two separate rows.
 *
 * Order is not reversed: the primary action stays first in the DOM and first on
 * screen, so keyboard order and reading order agree with what the eye sees.
 */
export function FormActions({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <div className={cn('flex gap-3 max-md:flex-col max-md:gap-2 max-md:[&>*]:w-full', className)}>
      {children}
    </div>
  )
}
