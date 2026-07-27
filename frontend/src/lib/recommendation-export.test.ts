import { describe, expect, it } from 'vitest'
import { tradeListText } from './recommendation-export'
import type { RecommendationAction } from './recommendation-api'

const action = (partial: Partial<RecommendationAction>): RecommendationAction => ({
  type: 'buy',
  code: '000001',
  name: '',
  amount: 0,
  current_weight: 0,
  target_weight: 0,
  reason: '',
  executable: true,
  ...partial,
}) as RecommendationAction

describe('tradeListText', () => {
  it('lists buys first, then sells, one trade per line', () => {
    const text = tradeListText([
      action({ type: 'sell', code: '110011', name: 'Fund A', amount: 2000 }),
      action({ type: 'buy', code: '510300', name: '沪深300ETF', amount: 1500 }),
    ])
    expect(text).toBe('买入 沪深300ETF(510300) ¥1,500\n卖出 Fund A(110011) ¥2,000')
  })

  it('ignores hold and watch actions', () => {
    const text = tradeListText([
      action({ type: 'hold', code: 'H', name: '持有的', amount: 100 }),
      action({ type: 'watch', code: 'W', name: '观察的', amount: 100 }),
      action({ type: 'buy', code: 'B', name: '买的', amount: 100 }),
    ])
    expect(text).toBe('买入 买的(B) ¥100')
  })

  it('falls back to the code when a name is missing and rounds the amount', () => {
    expect(tradeListText([action({ type: 'buy', code: '510300', name: '', amount: 1500.6 })]))
      .toBe('买入 510300 ¥1,501')
  })

  it('is empty when there is nothing to trade', () => {
    expect(tradeListText([])).toBe('')
    expect(tradeListText([action({ type: 'hold', amount: 100 })])).toBe('')
  })
})
