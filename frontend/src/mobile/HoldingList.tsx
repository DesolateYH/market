import { useState } from 'react'
import { Delta } from '@/components/Delta'
import { concentration } from '@/lib/concentration'
import { holdingDayPnL } from '@/lib/day-pnl'
import { formatAmount, formatMoney } from '@/lib/format-number'
import { todayChangePct } from '@/lib/quote-display'
import { cn } from '@/lib/utils'
import type { AssetQuote } from '@/types'
import { ListRow } from './ListRow'
import { ListSection } from './ListSection'

export type Holding = {
  code: string
  name?: string
  amount: number
  cost_amount?: number
  holding_gain?: number
}

/** Which figure the right-hand column carries. */
type Column = 'day' | 'gain'

const COLUMN_LABEL: Record<Column, string> = { day: '今日', gain: '持有收益' }

/**
 * The right column is one figure, and there are two worth having.
 *
 * 今日 answers "what happened while I wasn't looking"; 持有收益 answers "was
 * buying this a good idea". The desktop table prints both because it has eight
 * columns to spend. A phone row has one, so the reader picks — which is exactly
 * what every CN fund app does with the same two figures.
 */
function ColumnToggle({ options, value, onChange }: {
  options: Column[]
  value: Column
  onChange: (next: Column) => void
}) {
  return (
    <div className="flex items-center gap-0.5 rounded-md bg-muted p-0.5">
      {options.map((option) => (
        <button
          key={option}
          type="button"
          aria-pressed={value === option}
          onClick={() => onChange(option)}
          className={cn(
            'rounded px-2 py-0.5 text-xs transition-colors',
            value === option
              ? 'bg-background font-medium text-foreground shadow-sm'
              : 'text-muted-foreground',
          )}
        >
          {COLUMN_LABEL[option]}
        </button>
      ))}
    </div>
  )
}

/**
 * The holdings of one book, one row each.
 *
 * The desktop table is eight columns wide and carries `minWidth={720}`, so on a
 * 390px phone the page you open most often opened onto a sideways swipe — and
 * the two columns worth swiping for (金额 and 今日) were the ones off-screen.
 *
 * A row keeps the name, the code and its weight, the amount, and one changing
 * figure the reader chooses. 代码/名称/金额/占比 are the four that identify a
 * position; the rest of the table's fields are on the code's own page, which the
 * row links to.
 *
 * Sorted by amount, largest first, rather than in entry order: on a phone the
 * first eight rows are the whole list as far as the eye is concerned, and the
 * eight that matter are the eight biggest.
 */
export function HoldingList({ holdings, quoteByCode, cash }: {
  holdings: Holding[]
  quoteByCode?: Map<string, AssetQuote>
  cash?: number
}) {
  const [filter, setFilter] = useState('')

  const total = holdings.reduce((sum, h) => sum + h.amount, 0)
  const dayPnLOf = (h: Holding) => holdingDayPnL(h.amount, quoteByCode?.get(h.code))
  // "Some holding produced a day P&L", not "quotes arrived" — an all-funds book
  // whose NAVs are still yesterday's has a quote for every code and a day P&L
  // for none. Same gate as the desktop table's `hasDayPnL`.
  const hasDay = holdings.some((h) => dayPnLOf(h) != null)
  const hasCost = holdings.some((h) => h.cost_amount != null && h.cost_amount > 0)
  const options: Column[] = [...(hasDay ? ['day' as const] : []), ...(hasCost ? ['gain' as const] : [])]
  // Defaults to whichever exists; 今日 wins when both do, because that is the
  // figure the app gets opened for.
  const [column, setColumn] = useState<Column | null>(null)
  const active: Column | null = column && options.includes(column) ? column : (options[0] ?? null)

  const gainPct = (h: Holding) =>
    h.cost_amount != null && h.cost_amount > 0 && h.holding_gain != null
      ? (h.holding_gain / h.cost_amount) * 100
      : null

  const meta = (h: Holding) => {
    if (active === 'day') {
      const pnl = dayPnLOf(h)
      if (pnl == null) return <span className="text-muted-foreground">—</span>
      const pct = quoteByCode?.get(h.code) ? todayChangePct(quoteByCode.get(h.code)!) : null
      return (
        <span className="flex items-center justify-end gap-1.5">
          <Delta value={pnl} digits={0} />
          {pct != null && <Delta value={pct} percent className="text-[11px] font-normal" />}
        </span>
      )
    }
    if (active === 'gain') {
      if (h.holding_gain == null) return <span className="text-muted-foreground">—</span>
      const pct = gainPct(h)
      return (
        <span className="flex items-center justify-end gap-1.5">
          <Delta value={h.holding_gain} digits={0} />
          {pct != null && <Delta value={pct} percent digits={1} className="text-[11px] font-normal" />}
        </span>
      )
    }
    return null
  }

  // The totals below describe the whole book; the filter only narrows what is
  // listed. Same rule as the desktop table.
  const needle = filter.trim().toLowerCase()
  const visible = needle
    ? holdings.filter((h) => h.code.toLowerCase().includes(needle) || (h.name ?? '').toLowerCase().includes(needle))
    : holdings
  const rows = [...visible].sort((a, b) => b.amount - a.amount)
  // Below ~8 positions the eye is faster than a filter box.
  const showFilter = holdings.length >= 8

  const totalDay = holdings.reduce((sum, h) => sum + (dayPnLOf(h) ?? 0), 0)
  const totalGain = holdings.reduce((sum, h) => sum + (h.holding_gain ?? 0), 0)
  // Pair each gain with its own cost: a book where only some rows carry cost is
  // normal, and a cost-less row's gain would otherwise inflate the blend.
  const costedGain = holdings.reduce(
    (sum, h) => (h.cost_amount != null && h.cost_amount > 0 ? sum + (h.holding_gain ?? 0) : sum),
    0,
  )
  const totalCost = holdings.reduce((sum, h) => sum + (h.cost_amount ?? 0), 0)
  const totalMeta =
    active === 'day' && hasDay ? <Delta value={totalDay} digits={0} />
      : active === 'gain' && hasCost ? (
        <span className="flex items-center justify-end gap-1.5">
          <Delta value={totalGain} digits={0} />
          {totalCost > 0 && <Delta value={(costedGain / totalCost) * 100} percent digits={1} className="text-[11px] font-normal" />}
        </span>
      ) : null

  const conc = holdings.length >= 2 ? concentration(holdings) : null

  return (
    <div className="space-y-2">
      {showFilter && (
        <input
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder="筛选代码或名称"
          aria-label="筛选持仓"
          // A code is not prose, and 16px is what iOS needs not to zoom the page
          // on focus — this is a phone-only component and it had neither.
          autoCapitalize="characters"
          autoCorrect="off"
          spellCheck={false}
          className="h-11 w-full rounded-md border border-input bg-background px-3 text-sm max-md:text-base"
        />
      )}
      <ListSection
        title={`持仓 (${holdings.length})`}
        action={options.length > 1 ? <ColumnToggle options={options} value={active!} onChange={setColumn} /> : undefined}
      >
        {rows.map((h) => (
          <ListRow
            key={h.code}
            to={`/assets/${h.code}`}
            title={h.name?.trim() || h.code}
            subtitle={
              <>
                {h.code}
                {total > 0 ? ` · ${((h.amount / total) * 100).toFixed(1)}%` : ''}
              </>
            }
            value={formatAmount(h.amount)}
            meta={meta(h)}
          />
        ))}
        {rows.length === 0 && (
          <p className="px-4 py-3 text-sm text-muted-foreground">没有匹配的持仓。</p>
        )}
        {/* Inert: a total is not somewhere to go. Kept inside the section so it
            sits on the same dividers as the rows it adds up. */}
        <ListRow
          className="bg-muted/40 font-medium"
          title="总额"
          subtitle={cash != null ? `现金 ${formatMoney(cash)}` : undefined}
          value={formatAmount(total)}
          meta={totalMeta}
        />
      </ListSection>
      {conc && (
        <p className="text-xs text-muted-foreground">
          {`集中度 最大持仓 ${conc.top.code} ${conc.top.weight.toFixed(1)}% · 前三大 ${conc.topThreeWeight.toFixed(1)}%`}
          {conc.level === 'high' ? <span className="ml-1.5 text-destructive">偏高</span> : null}
        </p>
      )}
      {cash != null && (
        <p className="text-xs text-muted-foreground">
          含现金总资产 {formatMoney(total + cash)}
          {total + cash > 0 ? ` · 现金占比 ${((cash / (total + cash)) * 100).toFixed(1)}%` : ''}
        </p>
      )}
    </div>
  )
}
