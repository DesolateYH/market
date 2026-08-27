/**
 * How sure the model was, 0-100.
 *
 * Shared between the analysis verdicts and the rebalance targets rather than
 * copied: the two surfaces mean the same thing by 「置信度」, and two slightly
 * different renderings would invite the reader to think they do not.
 *
 * Callers decide whether to render it at all — an absent confidence must show
 * nothing, not a zero, because zero is a claim the model would have had to make.
 * Zero itself is legitimate and does render, which is why callers test
 * `!= null` rather than truthiness.
 */
export function ConfidenceBar({ value }: { value: number }) {
  return (
    <div className="flex items-center gap-2">
      <div className="h-1.5 w-16 overflow-hidden rounded-full bg-muted" aria-hidden>
        <div className="h-full rounded-full bg-foreground/60" style={{ width: `${Math.min(100, Math.max(0, value))}%` }} />
      </div>
      <span className="text-xs tabular-nums text-muted-foreground">置信度 {value}</span>
    </div>
  )
}
