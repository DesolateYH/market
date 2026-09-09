import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))
import { toast } from 'sonner'
import { copyTradeList, tradeListText } from './recommendation-export'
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

describe('copyTradeList', () => {
  const actions = [action({ type: 'buy', code: '510300', name: '沪深300ETF', amount: 1500 })]

  const setClipboard = (value: unknown) =>
    Object.defineProperty(navigator, 'clipboard', { value, configurable: true })

  // What the fallback actually handed to the copy command. The staging field
  // only exists for the length of that call, so it has to be read from inside.
  function stubExecCommand(result = true) {
    const staged: string[] = []
    Object.defineProperty(document, 'execCommand', {
      value: vi.fn(() => {
        staged.push(document.querySelector('textarea')?.value ?? '')
        return result
      }),
      configurable: true,
    })
    return staged
  }

  beforeEach(() => vi.clearAllMocks())
  afterEach(() => {
    Reflect.deleteProperty(document, 'execCommand')
    Reflect.deleteProperty(navigator, 'clipboard')
  })

  it('copies and confirms', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    setClipboard({ writeText })
    await copyTradeList(actions)
    expect(writeText).toHaveBeenCalledWith(tradeListText(actions))
    expect(vi.mocked(toast.success)).toHaveBeenCalled()
  })

  // The Android shell loads the app over plain http, which is not a secure
  // context, so in the shell there is no clipboard object to write to at all.
  it('still copies when the shell has no clipboard', async () => {
    setClipboard(undefined)
    const staged = stubExecCommand()
    await copyTradeList(actions)
    expect(staged).toEqual([tradeListText(actions)])
    expect(vi.mocked(toast.success)).toHaveBeenCalled()
    expect(vi.mocked(toast.error)).not.toHaveBeenCalled()
  })

  it('still copies when the clipboard write is refused', async () => {
    setClipboard({ writeText: vi.fn().mockRejectedValue(new Error('denied')) })
    const staged = stubExecCommand()
    await copyTradeList(actions)
    expect(staged).toEqual([tradeListText(actions)])
    expect(vi.mocked(toast.error)).not.toHaveBeenCalled()
  })

  it('tells the user to copy by hand only once the fallback has failed too', async () => {
    setClipboard(undefined)
    stubExecCommand(false)
    await copyTradeList(actions)
    expect(vi.mocked(toast.error)).toHaveBeenCalled()
  })
})
