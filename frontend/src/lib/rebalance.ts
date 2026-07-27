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
