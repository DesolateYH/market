export type ConcentrationLevel = 'high' | 'medium' | 'low'

export type Concentration = {
  /** Largest holding and its weight in percent. */
  top: { code: string; weight: number }
  /** Combined weight of the three largest holdings, in percent. */
  topThreeWeight: number
  /** 1 / HHI — how many equally-sized holdings the book behaves like. */
  effectiveCount: number
  level: ConcentrationLevel
}

/**
 * Weight-based concentration of a holdings book. Amounts that are not positive
 * finite numbers are ignored; returns null when nothing is left to weigh.
 */
export function concentration(holdings: { code: string; amount: number }[]): Concentration | null {
  const valid = holdings.filter((h) => Number.isFinite(h.amount) && h.amount > 0)
  const total = valid.reduce((sum, h) => sum + h.amount, 0)
  if (total <= 0) return null

  const sorted = [...valid].sort((a, b) => b.amount - a.amount)
  const weights = sorted.map((h) => (h.amount / total) * 100)
  const topThreeWeight = weights.slice(0, 3).reduce((sum, w) => sum + w, 0)
  const hhi = weights.reduce((sum, w) => sum + (w / 100) ** 2, 0)

  return {
    top: { code: sorted[0].code, weight: weights[0] },
    topThreeWeight,
    effectiveCount: 1 / hhi,
    level: weights[0] >= 50 ? 'high' : weights[0] >= 30 ? 'medium' : 'low',
  }
}
