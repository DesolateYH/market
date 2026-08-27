import type { ReactNode } from 'react'

/**
 * A figure and its name, as one row of a phone list.
 *
 * A `Card` per figure is 110px of box for one number: six of them is 660px of
 * scrolling before the reader reaches anything they came for. A row is 40px, and
 * the label/value pairing is what a phone reads fastest.
 *
 * The hints survive the shrink. Every one of them exists because the bare number
 * misleads — a return the engine refused to annualise, a drawdown measured over a
 * window the reader did not choose. A compact row is worth two lines; a confident
 * wrong number is not worth any.
 */
export function StatRow({ label, value, hints = [] }: {
  label: string
  value: ReactNode
  hints?: ReactNode[]
}) {
  return (
    <div data-testid={`stat-${label}`} className="border-t border-border py-2.5">
      <div className="flex items-baseline justify-between gap-3">
        <span className="shrink-0 text-xs text-muted-foreground">{label}</span>
        <span className="min-w-0 text-right text-base font-medium tabular-nums text-foreground">{value}</span>
      </div>
      {hints.map((hint, i) => (
        <p key={i} className="mt-1 text-xs leading-relaxed text-muted-foreground">{hint}</p>
      ))}
    </div>
  )
}
