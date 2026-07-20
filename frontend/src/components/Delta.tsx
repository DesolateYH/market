import { cn } from '@/lib/utils'
import { gainLossClass } from '@/lib/gain-loss'

type DeltaProps = {
  value: number
  /** Render as a percentage (appends %). */
  percent?: boolean
  /** Number of fraction digits (default 2 for percent, 0 otherwise). */
  digits?: number
  /** Show a directional arrow. */
  arrow?: boolean
  className?: string
}

export function Delta({ value, percent = false, digits, arrow = false, className }: DeltaProps) {
  if (!Number.isFinite(value)) {
    return <span className={cn('font-semibold tabular-nums text-muted-foreground', className)}>—</span>
  }
  const fd = digits ?? (percent ? 2 : 0)
  const sign = value > 0 ? '+' : value < 0 ? '-' : ''
  const abs = Math.abs(value).toLocaleString('en-US', { minimumFractionDigits: fd, maximumFractionDigits: fd })
  const text = `${sign}${abs}${percent ? '%' : ''}`
  const arrowChar = arrow && value !== 0 ? (value > 0 ? ' ↑' : ' ↓') : ''
  return <span className={cn('font-semibold tabular-nums', gainLossClass(value), className)}>{text}{arrowChar}</span>
}
