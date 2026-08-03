import { describe, expect, it } from 'vitest'
import {
  buildAlertPreview,
  comparatorLabel,
  comparatorOptionLabel,
  metricIsPercent,
  type AlertPreviewInput,
} from './alert-preview'

const base: AlertPreviewInput = {
  portfolioName: '稳健组合',
  metric: 'holding_price_pct',
  comparator: 'lt',
  threshold: '-3',
  code: '600519',
  cooldown: '60',
}

describe('metricIsPercent', () => {
  it('is false only for the absolute price metric', () => {
    expect(metricIsPercent('holding_price_abs')).toBe(false)
    expect(metricIsPercent('holding_price_pct')).toBe(true)
    expect(metricIsPercent('portfolio_price_pct')).toBe(true)
    expect(metricIsPercent('portfolio_drawdown_pct')).toBe(true)
    expect(metricIsPercent('holding_gain_pct')).toBe(true)
    expect(metricIsPercent('portfolio_gain_pct')).toBe(true)
  })
})

describe('comparatorLabel', () => {
  it('reads as a direction for signed change metrics', () => {
    expect(comparatorLabel('holding_price_pct', 'lt')).toBe('跌破')
    expect(comparatorLabel('holding_price_pct', 'gt')).toBe('涨过')
    expect(comparatorLabel('holding_gain_pct', 'lt')).toBe('跌破')
    expect(comparatorLabel('portfolio_gain_pct', 'gt')).toBe('涨过')
  })

  // 回撤 is a positive magnitude: 「涨过 10%」 would describe the wrong thing.
  it('stays plain for the price and drawdown metrics', () => {
    expect(comparatorLabel('holding_price_abs', 'lt')).toBe('低于')
    expect(comparatorLabel('holding_price_abs', 'gt')).toBe('高于')
    expect(comparatorLabel('portfolio_drawdown_pct', 'gt')).toBe('高于')
  })

  it('keeps the raw 低于/高于 in the select option so the mapping is visible', () => {
    expect(comparatorOptionLabel('holding_price_pct', 'lt')).toBe('跌破（低于）')
    expect(comparatorOptionLabel('holding_price_pct', 'gt')).toBe('涨过（高于）')
    expect(comparatorOptionLabel('holding_price_abs', 'lt')).toBe('低于')
    expect(comparatorOptionLabel('portfolio_drawdown_pct', 'gt')).toBe('高于')
  })
})

describe('buildAlertPreview', () => {
  it('spells out a holding percentage rule with a negative threshold', () => {
    expect(buildAlertPreview(base)).toBe('当「稳健组合」的 600519 持仓涨跌幅 跌破 -3% 时提醒我（冷却 60 分钟）')
  })

  it('spells out an upward rule', () => {
    expect(buildAlertPreview({ ...base, comparator: 'gt', threshold: '5' })).toBe(
      '当「稳健组合」的 600519 持仓涨跌幅 涨过 5% 时提醒我（冷却 60 分钟）',
    )
  })

  it('drops the percent sign for the absolute price metric', () => {
    expect(buildAlertPreview({ ...base, metric: 'holding_price_abs', threshold: '1600' })).toBe(
      '当「稳健组合」的 600519 持仓价格阈值 低于 1600 时提醒我（冷却 60 分钟）',
    )
  })

  it('omits the code for portfolio-wide metrics', () => {
    expect(buildAlertPreview({ ...base, metric: 'portfolio_drawdown_pct', comparator: 'gt', threshold: '10' })).toBe(
      '当「稳健组合」的 组合最大回撤 高于 10% 时提醒我（冷却 60 分钟）',
    )
  })

  it('marks the parts the user has not filled in yet', () => {
    expect(buildAlertPreview({ ...base, portfolioName: '', code: '', threshold: '' })).toBe(
      '当「未选择组合」的 （未填代码） 持仓涨跌幅 跌破 （未填阈值） 时提醒我（冷却 60 分钟）',
    )
  })

  it('says a zero cooldown means every hit notifies', () => {
    expect(buildAlertPreview({ ...base, cooldown: '0' })).toBe(
      '当「稳健组合」的 600519 持仓涨跌幅 跌破 -3% 时提醒我（每次命中都提醒）',
    )
  })

  it('flags a cooldown that is not a whole number of minutes', () => {
    for (const cooldown of ['', 'abc', '-1', '1.5']) {
      expect(buildAlertPreview({ ...base, cooldown })).toContain('（冷却时间无效）')
    }
  })

  it('appends the quiet window when there is one', () => {
    expect(buildAlertPreview({ ...base, quietFrom: '22:00', quietTo: '08:00' })).toBe(
      '当「稳健组合」的 600519 持仓涨跌幅 跌破 -3% 时提醒我（冷却 60 分钟，22:00–08:00 免打扰）',
    )
  })

  it('ignores a half-filled quiet window', () => {
    expect(buildAlertPreview({ ...base, quietFrom: '22:00', quietTo: '' })).toBe(
      '当「稳健组合」的 600519 持仓涨跌幅 跌破 -3% 时提醒我（冷却 60 分钟）',
    )
  })

  it('normalises a padded threshold instead of echoing it', () => {
    expect(buildAlertPreview({ ...base, threshold: ' -3.50 ' })).toContain('跌破 -3.5%')
  })
})
