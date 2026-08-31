import * as React from 'react'
import { cn } from '@/lib/utils'

/**
 * A checkbox and its label, as one tappable row.
 *
 * A browser's default checkbox is 13×13 CSS pixels with about 16px of hit area.
 * Every button and input in this app grew to `max-md:h-11` for a finger about
 * 9mm across; the sixteen checkboxes did not, and several of them decide
 * something that matters — 启用邮件通知, 启用（这条告警）, 深度分析, and which
 * sections a report template renders. Missing one of those by 15px reads as a
 * tap that did nothing at all.
 *
 * The fix is the row, not the box: a `<label>` wrapping the input is itself a
 * toggle target, so giving the label 44px of height and the full column width
 * makes the target 44px tall without drawing a 44px box. The box itself only
 * goes from 16 to 20px, which is what a finger aims at.
 *
 * Still a native `<input type="checkbox">` rather than a Radix control, for two
 * reasons: `react-hook-form`'s `register()` spreads straight onto it (four of
 * these are registered fields), and a native checkbox is the one the platform
 * draws — on iOS and Android that is the shape people already recognise.
 */
export const CheckboxField = React.forwardRef<
  HTMLInputElement,
  Omit<React.ComponentPropsWithoutRef<'input'>, 'type' | 'children'> & {
    /** The text beside the box. Tapping it toggles, because it is in the label. */
    label: React.ReactNode
    /**
     * A second line under the label, for what ticking it will cause.
     *
     * Inside the label, so it is part of the 44px target rather than prose the
     * finger has to avoid — but named through `aria-describedby` rather than
     * left to swell the accessible name, which would make a screen reader read
     * three sentences before saying 「复选框」.
     */
    hint?: React.ReactNode
    /** Goes on the <label>, so a caller can override the row's own layout. */
    className?: string
  }
>(({ label, hint, className, ...props }, ref) => {
  const id = React.useId()
  return (
    <label
      className={cn(
        'flex cursor-pointer items-start gap-2 text-sm',
        // 44px of row on a phone, with the box centred in it. On a desktop the
        // row is only as tall as its text and the box aligns to the first line.
        'max-md:min-h-11 max-md:items-center',
        className,
      )}
    >
      <input
        ref={ref}
        type="checkbox"
        // Only when there is a hint: the label element alone would otherwise
        // name the box correctly, and two call sites pass a longer `aria-label`
        // than the visible text on purpose (「对比 招商中证白酒」 tells one row's
        // box from the next), which aria-labelledby would override.
        aria-labelledby={hint ? `${id}-label` : undefined}
        aria-describedby={hint ? `${id}-hint` : undefined}
        className="mt-0.5 size-4 shrink-0 accent-primary max-md:mt-0 max-md:size-5"
        {...props}
      />
      <span className="min-w-0">
        <span id={`${id}-label`}>{label}</span>
        {hint ? (
          <span id={`${id}-hint`} className="mt-0.5 block text-xs text-muted-foreground">{hint}</span>
        ) : null}
      </span>
    </label>
  )
})
CheckboxField.displayName = 'CheckboxField'
