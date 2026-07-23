import { describe, expect, it } from 'vitest'
import { diffRecommendationRuns } from './recommendation-diff'
import type { RecommendationAction } from './recommendation-api'

function act(code: string, type: RecommendationAction['type'], name = code): RecommendationAction {
  return { type, code, name, amount: 0, current_weight: 0, target_weight: 0, reason: '', executable: true }
}

describe('diffRecommendationRuns', () => {
  it('reports codes whose action type changed', () => {
    const prev = [act('600519', 'hold', '茅台')]
    const curr = [act('600519', 'sell', '茅台')]
    const diff = diffRecommendationRuns(prev, curr)
    expect(diff).toEqual([{ code: '600519', name: '茅台', prev: 'hold', curr: 'sell' }])
  })

  it('reports newly added and dropped codes', () => {
    const prev = [act('AAPL', 'buy')]
    const curr = [act('NVDA', 'buy')]
    const diff = diffRecommendationRuns(prev, curr)
    expect(diff).toContainEqual({ code: 'NVDA', name: 'NVDA', prev: null, curr: 'buy' })
    expect(diff).toContainEqual({ code: 'AAPL', name: 'AAPL', prev: 'buy', curr: null })
  })

  it('omits codes whose action is unchanged', () => {
    const prev = [act('600519', 'hold'), act('AAPL', 'buy')]
    const curr = [act('600519', 'hold'), act('AAPL', 'sell')]
    const diff = diffRecommendationRuns(prev, curr)
    expect(diff).toEqual([{ code: 'AAPL', name: 'AAPL', prev: 'buy', curr: 'sell' }])
  })

  it('returns an empty array when the two runs match', () => {
    const same = [act('600519', 'hold')]
    expect(diffRecommendationRuns(same, same)).toEqual([])
  })

  it('sorts entries by code for stable rendering', () => {
    const prev: RecommendationAction[] = []
    const curr = [act('TSM', 'buy'), act('AAPL', 'buy')]
    expect(diffRecommendationRuns(prev, curr).map((d) => d.code)).toEqual(['AAPL', 'TSM'])
  })
})
