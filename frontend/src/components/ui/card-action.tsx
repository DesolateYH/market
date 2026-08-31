import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { cn } from '@/lib/utils'

/**
 * The 「查看全部 →」 at the foot of a card — the card's own way forward.
 *
 * These were bare `text-xs` links: 12px of text with no padding, so about 16px
 * of tappable height. On the dashboard there are ten of them and each one is the
 * only exit from the card it closes — 查看全部通知, 管理告警规则, 报表中心 — so on
 * a phone the least reachable control on the screen was also the only one.
 *
 * The row grows rather than the text: 12px stays 12px on a desktop, goes to 14px
 * on a phone, and the padding takes the target to 44px. Full width there too, so
 * the target is the row rather than the seven characters in it.
 *
 * Renders a `Link`, an `<a>` or a `<button>` depending on which of `to` / `href`
 * / `onClick` it is given, because those three shapes all existed and all had
 * the same 16px problem.
 */
export function CardAction({ to, href, onClick, children, className }: {
  to?: string
  href?: string
  onClick?: () => void
  children: ReactNode
  className?: string
}) {
  const classes = cn(
    'inline-flex items-center text-xs text-primary hover:underline',
    'max-md:min-h-11 max-md:w-full max-md:text-sm',
    className,
  )
  if (to) return <Link to={to} className={classes}>{children}</Link>
  if (href) {
    return (
      <a href={href} target="_blank" rel="noreferrer" className={classes}>{children}</a>
    )
  }
  return <button type="button" onClick={onClick} className={classes}>{children}</button>
}
