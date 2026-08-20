import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { ASSISTANT_HISTORY_TURNS, clearHistory, loadHistory, saveHistory, type ChatMessage } from './assistant-history'

describe('assistant history', () => {
  beforeEach(() => localStorage.clear())
  afterEach(() => localStorage.clear())

  it('round-trips a conversation', () => {
    saveHistory([{ role: 'user', content: '买了 1000 块 110022' }, { role: 'assistant', content: '好' }])
    expect(loadHistory()).toEqual([
      { role: 'user', content: '买了 1000 块 110022' },
      { role: 'assistant', content: '好' },
    ])
  })

  it('starts empty', () => {
    expect(loadHistory()).toEqual([])
  })

  // 会话不落库，所以这里是它的全部存储；无上限地长下去会把 prompt 挤爆，也会把
  // localStorage 填满。
  it('keeps only the last few exchanges', () => {
    const messages: ChatMessage[] = Array.from({ length: ASSISTANT_HISTORY_TURNS * 4 }, (_, i) => ({
      role: i % 2 === 0 ? 'user' : 'assistant',
      content: `第 ${i} 条`,
    }))
    saveHistory(messages)

    const loaded = loadHistory()
    expect(loaded.length).toBe(ASSISTANT_HISTORY_TURNS * 2)
    // 保留的是最后几轮，不是最前面几轮。
    expect(loaded.at(-1)?.content).toBe(`第 ${messages.length - 1} 条`)
  })

  // 隐私模式下 localStorage 会抛异常。聊天窗口不该因此打不开。
  it('survives unusable storage', () => {
    const original = Storage.prototype.setItem
    Storage.prototype.setItem = () => {
      throw new Error('QuotaExceeded')
    }
    expect(() => saveHistory([{ role: 'user', content: 'x' }])).not.toThrow()
    Storage.prototype.setItem = original
  })

  // 存进去的东西被别的东西改坏了，要当作没有历史，而不是把整个抽屉搞崩。
  it('ignores unreadable stored data', () => {
    localStorage.setItem('assistant-history', 'not json')
    expect(loadHistory()).toEqual([])
  })

  it('ignores stored data of the wrong shape', () => {
    localStorage.setItem('assistant-history', JSON.stringify([{ role: 'system', content: 1 }]))
    expect(loadHistory()).toEqual([])
  })

  it('clears', () => {
    saveHistory([{ role: 'user', content: 'x' }])
    clearHistory()
    expect(loadHistory()).toEqual([])
  })
})
