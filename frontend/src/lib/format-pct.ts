/** Format a percentage value; returns "—" for missing or non-finite input. */
export function fmtPct(value?: number | null): string {
  if (value == null || !Number.isFinite(value)) return '—'
  return `${value.toFixed(2)}%`
}
