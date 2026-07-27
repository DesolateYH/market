type HoldingLike = { code: string; name?: string; amount: number }

export type HoldingChange = {
  code: string
  name: string
  prev: number
  curr: number
  delta: number
}

/**
 * What moved between two holdings snapshots: positions that were opened, closed
 * or resized, biggest move first. Unchanged positions are left out — the point
 * is to read the change, not re-read the book.
 */
export function diffHoldings(prev: HoldingLike[], curr: HoldingLike[]): HoldingChange[] {
  const before = new Map(prev.map((h) => [h.code, h]))
  const after = new Map(curr.map((h) => [h.code, h]))
  const codes = [...new Set([...curr.map((h) => h.code), ...prev.map((h) => h.code)])]

  const rows: HoldingChange[] = []
  for (const code of codes) {
    const p = before.get(code)?.amount ?? 0
    const c = after.get(code)?.amount ?? 0
    if (p === c) continue
    rows.push({
      code,
      name: after.get(code)?.name?.trim() || before.get(code)?.name?.trim() || code,
      prev: p,
      curr: c,
      delta: c - p,
    })
  }
  return rows.sort((a, b) => Math.abs(b.delta) - Math.abs(a.delta))
}
