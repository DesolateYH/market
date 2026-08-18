import { describe, expect, it } from 'vitest'
import { parseWatchlistPaste } from './watchlist-paste'

describe('parseWatchlistPaste', () => {
  // Pasting a screener's output was 20 separate submits.
  it('读入多行代码', () => {
    const got = parseWatchlistPaste('110022\n005827\n159915')
    expect(got.items.map((i) => i.code)).toEqual(['110022', '005827', '159915'])
  })

  it('也认逗号、分号、全角标点和制表符', () => {
    const got = parseWatchlistPaste('110022,005827；159915，600519\t000001')
    expect(got.items.map((i) => i.code)).toEqual(['110022', '005827', '159915', '600519', '000001'])
  })

  // A space separates a code from its note — that is what makes notes pasteable
  // at all, and it is why one entry per line is the way to paste them.
  it('一行里空格后面的内容当备注', () => {
    const got = parseWatchlistPaste('110022 消费白马 长期观察\n005827')
    expect(got.items[0]).toEqual({ code: '110022', note: '消费白马 长期观察' })
    expect(got.items[1]).toEqual({ code: '005827', note: '' })
  })

  // A known, deliberate limit: commas separate entries, so a note containing one
  // is cut there. Guessing instead — "a comma inside a line is punctuation, a
  // comma between lines is a separator" — would be unpredictable, and a truncated
  // note is visible on the item while a dropped code is not.
  it('备注里的逗号会被当成分隔符（已知限制）', () => {
    const got = parseWatchlistPaste('110022 消费白马，长期观察')
    expect(got.items).toEqual([{ code: '110022', note: '消费白马' }, { code: '长期观察', note: '' }])
  })

  // Clearing the box silently looks exactly like a successful add.
  it('点出已经在名单里的代码', () => {
    const got = parseWatchlistPaste('110022\n005827', ['110022'])
    expect(got.items.map((i) => i.code)).toEqual(['005827'])
    expect(got.duplicates).toEqual(['110022'])
  })

  it('同一份粘贴里重复的只取第一个', () => {
    const got = parseWatchlistPaste('110022 第一次\n110022 第二次')
    expect(got.items).toEqual([{ code: '110022', note: '第一次' }])
    expect(got.repeated).toEqual(['110022'])
  })

  // domain.NormalizeCode upper-cases, so sh600519 and SH600519 are one code.
  it('大写代码，避免同一个标的加两遍', () => {
    const got = parseWatchlistPaste('sh600519\nSH600519', [])
    expect(got.items.map((i) => i.code)).toEqual(['SH600519'])
    expect(got.repeated).toEqual(['SH600519'])
  })

  it('空白与空行不产生条目', () => {
    expect(parseWatchlistPaste('  \n\n , ; \n').items).toEqual([])
  })
})
