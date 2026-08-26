import * as React from 'react'
import { cn } from '@/lib/utils'

// The native `size` attribute is omitted rather than merged: on a select it turns
// the control into a multi-row list box, which nothing here wants, and leaving it in
// makes the union `number & 'sm'` — i.e. never, so the prop silently stops working.
export type SelectProps = Omit<React.SelectHTMLAttributes<HTMLSelectElement>, 'size'> & {
  /** 'sm' matches Button size="sm" (h-9), for selects that sit in a toolbar row. */
  size?: 'default' | 'sm'
}

/**
 * A styled native `<select>`.
 *
 * Native rather than a listbox widget: the options here are short lists of labels,
 * and a native select gets keyboard support, mobile pickers and the platform's own
 * open behaviour for free.
 *
 * The reason this exists at all is the focus ring. The app had 25 hand-styled
 * selects across 8 different class strings, and 15 of them had copied Input's base
 * classes while dropping the `focus-visible:ring-*` half — so keyboard users had no
 * idea which control they were on. Centralising it makes that unfixable-by-accident.
 */
export const Select = React.forwardRef<HTMLSelectElement, SelectProps>(
  ({ className, size = 'default', ...props }, ref) => {
    return (
      <select
        ref={ref}
        className={cn(
          'flex w-full rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background',
          'focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2',
          'disabled:cursor-not-allowed disabled:opacity-50',
          // In step with Input: 16px keeps iOS from zooming the page on focus.
          'max-md:text-base',
          size === 'sm' ? 'h-9 px-2 max-md:h-10' : 'h-10 max-md:h-11',
          className,
        )}
        {...props}
      />
    )
  },
)
Select.displayName = 'Select'
