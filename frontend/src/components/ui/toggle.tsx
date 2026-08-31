import * as React from 'react'
import { Button, type ButtonProps } from '@/components/ui/button'
import { cn } from '@/lib/utils'

export type ToggleButtonProps = Omit<ButtonProps, 'variant'> & {
  pressed: boolean
  /** The variant used while pressed; unpressed is always `outline`. */
  pressedVariant?: 'secondary' | 'default'
}

/**
 * A button whose on/off state is announced, not just coloured.
 *
 * The app had five of these written as `variant={on ? 'secondary' : 'outline'}`.
 * That renders correctly and conveys nothing to a screen reader: the control reads
 * as an ordinary button, so "只看未读" gives no clue whether the filter is on. The
 * `aria-pressed` cannot be forgotten here.
 */
export const ToggleButton = React.forwardRef<HTMLButtonElement, ToggleButtonProps>(
  ({ pressed, pressedVariant = 'secondary', className, ...props }, ref) => {
    return (
      <Button
        ref={ref}
        type="button"
        aria-pressed={pressed}
        variant={pressed ? pressedVariant : 'outline'}
        className={className}
        {...props}
      />
    )
  },
)
ToggleButton.displayName = 'ToggleButton'

export type FilterChipProps = React.ButtonHTMLAttributes<HTMLButtonElement> & {
  active: boolean
}

/**
 * A pill-shaped filter toggle.
 *
 * Two pages had byte-identical copies of this markup — the industry picker and the
 * news filters — and neither announced its state. One of them had already drifted
 * to a different active background.
 *
 * `px-3 py-1 text-sm` is a 28px pill, and both places that use it are a wrapped
 * row of them: twenty industries, or the news scope filters. Missing one by 8px
 * there does not do nothing — it selects the neighbouring industry and starts a
 * model run on it. 44px on a phone, for the same reason every button in this app
 * grew to `h-11`.
 */
export const FilterChip = React.forwardRef<HTMLButtonElement, FilterChipProps>(
  ({ active, className, ...props }, ref) => {
    return (
      <button
        ref={ref}
        type="button"
        aria-pressed={active}
        className={cn(
          'inline-flex items-center rounded-full border px-3 py-1 text-sm transition-colors',
          'max-md:min-h-11 max-md:px-4',
          'focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2',
          active
            ? 'border-primary bg-primary/10 text-primary'
            : 'border-border text-foreground/70 hover:bg-accent',
          className,
        )}
        {...props}
      />
    )
  },
)
FilterChip.displayName = 'FilterChip'
