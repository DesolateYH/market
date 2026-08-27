import { describe, expect, it } from 'vitest'

import { splitReport } from './report-sections'

const NEW_FORMAT = [
  '科技链穿透后占 42%，已超 30% 阀值，是这本组合现在最大的单一风险。',
  '',
  '- 科技链占 42%（阀值 30%，穿透覆盖率 58%）',
  '- 3 只基金未能穿透，是看不见而非没有暴露',
  '',
  '## 持仓结构与集中度',
  '',
  '前三大基金重仓重叠 61%。',
  '',
  '## 主要风险',
  '',
  '数据截至上一交易日。',
].join('\n')

describe('splitReport', () => {
  it('keeps the lead-in above the first heading and folds the rest', () => {
    const { lead, sections } = splitReport(NEW_FORMAT)
    expect(lead).toContain('最大的单一风险')
    expect(lead).toContain('- 科技链占 42%')
    expect(lead).not.toContain('持仓结构')
    expect(sections.map((s) => s.title)).toEqual(['持仓结构与集中度', '主要风险'])
    expect(sections[0].body).toBe('前三大基金重仓重叠 61%。')
    expect(sections[1].body).toBe('数据截至上一交易日。')
  })

  // Reports written before the lead-in was asked for open straight into a
  // heading. They get no conclusion line, which is honest — there isn't one —
  // and everything else folds exactly as it does for a new report.
  it('leaves the lead empty for a report that opens with a heading', () => {
    const md = ['## 当前持仓结构与集中度', '', '持仓集中在科技。', '', '## 主要风险', '', '回撤风险。'].join('\n')
    const { lead, sections } = splitReport(md)
    expect(lead).toBe('')
    expect(sections.map((s) => s.title)).toEqual(['当前持仓结构与集中度', '主要风险'])
  })

  // The fallback that matters: a model that ignored the format must not have its
  // report hidden. No headings means nothing to fold, so show all of it.
  it('puts a report with no headings entirely in the lead', () => {
    const { lead, sections } = splitReport('一段没有任何标题的报告。')
    expect(lead).toBe('一段没有任何标题的报告。')
    expect(sections).toEqual([])
  })

  it('keeps h3 subheadings inside the h2 section they belong to', () => {
    const md = ['## 主要风险', '', '### 集中度', '', '科技链占 42%。', '', '## 观察清单', '', '盯住 019005。'].join('\n')
    const { sections } = splitReport(md)
    expect(sections).toHaveLength(2)
    expect(sections[0].body).toContain('### 集中度')
    expect(sections[0].body).toContain('科技链占 42%。')
  })

  // Only a line that starts a heading starts a section: '##' inside a table cell
  // or mid-sentence is text.
  it('ignores a ## that is not at the start of a line', () => {
    const md = ['开头一句。', '', '| 代码 | 备注 |', '| --- | --- |', '| 019005 | 见 ## 附注 |'].join('\n')
    const { lead, sections } = splitReport(md)
    expect(sections).toEqual([])
    expect(lead).toContain('见 ## 附注')
  })

  it('drops a heading that has no body of its own', () => {
    const md = ['## 空段', '', '## 有内容', '', '正文。'].join('\n')
    const { sections } = splitReport(md)
    expect(sections.map((s) => s.title)).toEqual(['空段', '有内容'])
    expect(sections[0].body).toBe('')
  })

  it('returns nothing at all for an empty report', () => {
    expect(splitReport('')).toEqual({ lead: '', sections: [] })
  })
})
