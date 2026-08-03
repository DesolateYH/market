export type RebalanceRow = {
  code: string
  current: number
  /** Share of the current book, in percent. */
  currentWeight: number
  /** Requested share, in percent. */
  targetWeight: number
  targetAmount: number
  /** targetAmount − current: positive means buy, negative means sell. */
  delta: number
}

/**
 * Deterministic rebalance maths: what each holding would be worth at the given
 * target weights, and the trade needed to get there. `investable` defaults to
 * the current book value; pass a larger number to deploy idle cash too.
 */
export function rebalance(
  holdings: { code: string; amount: number }[],
  targets: Record<string, number>,
  investable?: number,
): { rows: RebalanceRow[]; totalTargetWeight: number } {
  const total = holdings.reduce((sum, h) => sum + (Number.isFinite(h.amount) ? h.amount : 0), 0)
  const base = investable != null && Number.isFinite(investable) ? investable : total
  let totalTargetWeight = 0
  const rows = holdings.map((h) => {
    const current = Number.isFinite(h.amount) ? h.amount : 0
    const raw = targets[h.code]
    const targetWeight = Number.isFinite(raw) ? raw : 0
    totalTargetWeight += targetWeight
    const targetAmount = (base * targetWeight) / 100
    return {
      code: h.code,
      current,
      currentWeight: total > 0 ? (current * 100) / total : 0,
      targetWeight,
      targetAmount,
      delta: targetAmount - current,
    }
  })
  return { rows, totalTargetWeight }
}

/** Target weights matching the book as it stands today (the no-op plan). */
export function currentWeights(holdings: { code: string; amount: number }[]): Record<string, string> {
  const total = holdings.reduce((sum, h) => sum + h.amount, 0)
  const weights: Record<string, string> = {}
  for (const h of holdings) {
    weights[h.code] = total > 0 ? String(Number(((h.amount * 100) / total).toFixed(2))) : '0'
  }
  return weights
}

/**
 * Reconcile a saved plan with the book as it stands now. A plan made before a
 * purchase leaves the new code at 0% — a "sell all of it" row that still adds up
 * to a reassuring 100%, because only held codes are summed — so unplanned codes
 * are seeded with their current weight and reported back for the caller to flag.
 * Codes that are no longer held simply drop out.
 */
export function alignTargets(
  holdings: { code: string; amount: number }[],
  saved: Record<string, string>,
): { targets: Record<string, string>; unset: string[] } {
  const current = currentWeights(holdings)
  // No saved plan at all means nothing is stale; flagging every code as new
  // would be noise rather than a warning.
  const planned = Object.keys(saved).length > 0
  const targets: Record<string, string> = {}
  const unset: string[] = []
  for (const h of holdings) {
    const value = saved[h.code]
    if (typeof value === 'string') {
      targets[h.code] = value
    } else {
      targets[h.code] = current[h.code]
      if (planned) unset.push(h.code)
    }
  }
  return { targets, unset }
}

/** Equal target weights summing to exactly 100%, rounding absorbed by the last leg. */
export function equalWeights(codes: string[]): Record<string, number> {
  const weights: Record<string, number> = {}
  if (codes.length === 0) return weights
  const each = Number((100 / codes.length).toFixed(2))
  codes.forEach((code, i) => {
    weights[code] = i === codes.length - 1 ? Number((100 - each * (codes.length - 1)).toFixed(2)) : each
  })
  return weights
}
