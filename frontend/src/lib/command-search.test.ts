import { describe, expect, it } from 'vitest'
import { assetCommand, filterCommands, type Command } from './command-search'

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

describe('assetCommand', () => {
  // The detail page is the richest single view in the app — quote, positions,
  // disclosure, ledger, judgements, news — and the palette could not reach it at
  // all: every route to it went through finding the code in some table first.
  it('把看起来像代码的输入变成一个跳转项', () => {
    expect(assetCommand('600519')).toEqual({
      id: 'asset-600519', label: '标的详情 600519', to: '/assets/600519', group: '标的',
    })
  })

  it('认带交易所前缀和后缀的写法，并统一大写', () => {
    expect(assetCommand('sh600519')?.to).toBe('/assets/SH600519')
    expect(assetCommand('600519.ss')?.to).toBe('/assets/600519.SS')
    expect(assetCommand(' nvda ')?.to).toBe('/assets/NVDA')
  })

  // Otherwise every page name typed into the box would grow a bogus "标的详情
  // 组合" row underneath it.
  it('不把中文或含空格的搜索词当代码', () => {
    expect(assetCommand('组合')).toBeNull()
    expect(assetCommand('report runs')).toBeNull()
    expect(assetCommand('')).toBeNull()
  })

  // A one-character query matches half the app; offering it as a code is noise.
  it('太短的输入不当代码', () => {
    expect(assetCommand('6')).toBeNull()
  })
})
