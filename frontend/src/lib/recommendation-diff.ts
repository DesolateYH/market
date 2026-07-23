import type { RecommendationAction, RecommendationActionType } from './recommendation-api'

export type RecoDiffEntry = {
  code: string
  name: string
  /** Action in the older run; null when the code was newly introduced. */
  prev: RecommendationActionType | null
  /** Action in the newer run; null when the code was dropped. */
  curr: RecommendationActionType | null
}

/**
 * diffRecommendationRuns compares two runs' actions by code and returns only the
 * codes whose recommended action changed, was added, or was dropped — sorted by
 * code for stable rendering. Unchanged codes are omitted.
 */
export function diffRecommendationRuns(
  prev: RecommendationAction[],
  curr: RecommendationAction[],
): RecoDiffEntry[] {
  const prevByCode = new Map(prev.map((a) => [a.code, a]))
  const currByCode = new Map(curr.map((a) => [a.code, a]))
  const codes = Array.from(new Set([...prevByCode.keys(), ...currByCode.keys()])).sort()
  const out: RecoDiffEntry[] = []
  for (const code of codes) {
    const p = prevByCode.get(code)
    const c = currByCode.get(code)
    if ((p?.type ?? null) === (c?.type ?? null)) continue
    out.push({
      code,
      name: c?.name || p?.name || code,
      prev: p?.type ?? null,
      curr: c?.type ?? null,
    })
  }
  return out
}
