import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { ChevronRight } from 'lucide-react'
import { cn } from '@/lib/utils'

type ListRowProps = {
  /** The name. Truncates rather than wraps — two rows of one fund read as two funds. */
  title: string
  /** Code, share count, date: whatever identifies the row under its name. */
  subtitle?: ReactNode
  /** The figure the reader came for, right-aligned. */
  value?: ReactNode
  /** Under the value. Usually a Delta. */
  meta?: ReactNode
  /** Before the name: a checkbox, an avatar, a colour swatch. */
  leading?: ReactNode
  /**
   * Set on a row that toggles rather than goes somewhere. It becomes a
   * `aria-pressed` button and drops the chevron, which promises a destination.
   */
  pressed?: boolean
  to?: string
  onClick?: () => void
  className?: string
}

function Body({ title, subtitle, value, meta, leading }: Pick<ListRowProps, 'title' | 'subtitle' | 'value' | 'meta' | 'leading'>) {
  return (
    <>
      {leading}
      <div className="min-w-0 flex-1">
        <div className="truncate text-sm font-medium">{title}</div>
        {subtitle != null && (
          <div className="mt-0.5 truncate text-xs text-muted-foreground">{subtitle}</div>
        )}
      </div>
      {(value != null || meta != null) && (
        <div className="shrink-0 text-right">
          {value != null && <div className="text-sm tabular-nums">{value}</div>}
          {meta != null && <div className="mt-0.5 text-xs tabular-nums">{meta}</div>}
        </div>
      )}
    </>
  )
}

/**
 * One row of a phone list: name and identifier on the left, figure and change on
 * the right.
 *
 * This is the shape every Chinese fund app uses for a holdings list, and the
 * reason is density. A card per row shows every field but fits two or three on a
 * screen; the desktop table's six columns fit none of them without a sideways
 * swipe. Two lines and a right-aligned number fit eight to ten, which is the
 * number that makes a list feel like a list.
 *
 * The fields a row cannot show live on the detail page `to` points at.
 */
export function ListRow({ to, onClick, className, pressed, ...body }: ListRowProps) {
  const shell = cn(
    'flex w-full items-center gap-3 px-4 py-3 text-left',
    (to || onClick) && 'active:bg-accent',
    className,
  )

  if (to) {
    return (
      <Link to={to} className={shell}>
        <Body {...body} />
        <ChevronRight className="size-4 shrink-0 text-muted-foreground/60" />
      </Link>
    )
  }

  if (onClick) {
    return (
      <button type="button" onClick={onClick} aria-pressed={pressed} className={shell}>
        <Body {...body} />
        {/* A toggle has no destination, and a chevron promises one. */}
        {pressed == null && <ChevronRight className="size-4 shrink-0 text-muted-foreground/60" />}
      </button>
    )
  }

  return (
    <div className={shell}>
      <Body {...body} />
    </div>
  )
}
