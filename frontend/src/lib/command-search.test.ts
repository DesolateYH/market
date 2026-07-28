import { describe, expect, it } from 'vitest'
import { filterCommands, type Command } from './command-search'

const commands: Command[] = [
  { id: '1', label: '仪表盘', to: '/', keywords: 'dashboard yibiaopan' },
  { id: '2', label: '组合', to: '/portfolios', keywords: 'portfolio zuhe' },
  { id: '3', label: '财经资讯', to: '/news', keywords: 'news zixun' },
  { id: '4', label: '核心组合', to: '/portfolios/p1', group: '我的组合' },
]

describe('filterCommands', () => {
  it('returns everything for an empty query', () => {
    expect(filterCommands('', commands)).toHaveLength(4)
  })

  it('matches on the visible label', () => {
    expect(filterCommands('资讯', commands).map((c) => c.id)).toEqual(['3'])
  })

  it('matches on latin keywords, so pinyin works without an IME', () => {
    expect(filterCommands('zuhe', commands).map((c) => c.id)).toEqual(['2'])
    expect(filterCommands('NEWS', commands).map((c) => c.id)).toEqual(['3'])
  })

  it('ranks a prefix match above a mid-string one', () => {
    const ranked = filterCommands('组合', commands).map((c) => c.id)
    expect(ranked).toEqual(['2', '4']) // 组合 before 核心组合
  })

  it('is empty when nothing matches', () => {
    expect(filterCommands('zzzz', commands)).toEqual([])
  })

  it('ignores surrounding whitespace', () => {
    expect(filterCommands('  资讯 ', commands).map((c) => c.id)).toEqual(['3'])
  })
})
