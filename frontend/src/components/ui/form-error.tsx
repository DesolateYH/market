import { cn } from '@/lib/utils'

/**
 * FormError is the line that says why a submit did not go through.
 *
 * Sixteen places wrote this by hand, and twelve of them rendered a bare
 * paragraph with no role at all. Pressing 保存 and getting nothing is what a
 * screen reader user got — the same nothing as a button that does not work.
 * It is worst on a phone, where the reader is being spoken to rather than
 * scanning, and where the form is one column long enough that the line may not
 * even be the thing under their thumb.
 *
 * Always mounted, empty when there is nothing to say. This is the rule
 * `FormStatus` documents for the same reason: a live region that appears
 * together with its text is announced by nothing, because assistive technology
 * watches regions that already exist. `empty:hidden` keeps the placeholder from
 * taking a line's worth of space in the layout.
 *
 * role="alert" rather than the polite status FormStatus uses: this is the answer
 * to a button the reader just pressed, and by the time a polite queue drains
 * they have moved on believing it saved.
 */
export function FormError({ error, className }: { error?: string | null; className?: string }) {
  return (
    <p role="alert" className={cn('text-sm text-destructive empty:hidden', className)}>
      {error || null}
    </p>
  )
}
