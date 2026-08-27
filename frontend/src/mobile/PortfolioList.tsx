import { Check } from 'lucide-react'
import { Delta } from '@/components/Delta'
import { RISK_LABELS, type PortfolioListItem } from '@/lib/portfolio-api'
import { formatMoney } from '@/lib/format-number'
import { cn } from '@/lib/utils'
import { ListRow } from './ListRow'
import { ListSection } from './ListSection'

/**
 * The books, one row each.
 *
 * The desktop card carries six lines of small print per book — description, risk
 * label, holdings count, invested, cash, day P&L, banked P&L, unrealised, total.
 * Stacked one per row on a phone that is a screen and a half per book, and the
 * figure you actually opened the app for is somewhere in the middle of it.
 *
 * A row keeps the three that answer "how is this book doing": total assets, day
 * P&L, and how many positions it holds. Everything else is one tap away on the
 * book's own page, which is where you were going anyway.
 */
export function PortfolioList({ portfolios, dayPnLOf, comparing, onToggleCompare }: {
  portfolios: PortfolioListItem[]
  dayPnLOf: (p: PortfolioListItem) => number | null
  /**
   * The ids picked for comparison, or null when not comparing.
   *
   * The desktop puts a permanent checkbox on every card. A phone row has no
   * corner to hide one in, and a checkbox on every row costs the reading view
   * 28px per book for something used occasionally — so selection is a mode:
   * while it is on, a row toggles instead of navigating.
   */
  comparing?: string[] | null
  onToggleCompare?: (id: string) => void
}) {
  const selecting = comparing != null
  return (
    <ListSection>
      {portfolios.map((p) => {
        const dayPnL = dayPnLOf(p)
        const risk = RISK_LABELS[p.risk_profile]
        const picked = selecting && comparing.includes(p.id)
        return (
          <ListRow
            key={p.id}
            to={selecting ? undefined : `/portfolios/${p.id}`}
            onClick={selecting ? () => onToggleCompare?.(p.id) : undefined}
            pressed={selecting ? picked : undefined}
            className={cn(p.archived_at && 'opacity-60', picked && 'bg-accent')}
            leading={selecting ? (
              <span
                aria-hidden
                className={cn(
                  'flex size-5 shrink-0 items-center justify-center rounded border',
                  picked ? 'border-primary bg-primary text-primary-foreground' : 'border-input',
                )}
              >
                {picked ? <Check className="size-3.5" /> : null}
              </span>
            ) : undefined}
            title={p.name}
            subtitle={
              <>
                {p.holdings_count} 个持仓
                {risk ? ` · ${risk}` : ''}
                {p.archived_at ? ` · ${p.archived_at.slice(0, 10)} 归档` : ''}
              </>
            }
            value={formatMoney(p.invested_amount + p.cash_amount)}
            meta={
              dayPnL == null ? (
                <span className="text-muted-foreground">今日 —</span>
              ) : (
                <Delta value={dayPnL} digits={0} />
              )
            }
          />
        )
      })}
    </ListSection>
  )
}
