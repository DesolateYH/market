import { describe, expect, it } from 'vitest'
import { describeCron } from './cron-describe'

describe('describeCron', () => {
  it('describes plain frequencies', () => {
    expect(describeCron('* * * * *')).toBe('每分钟')
    expect(describeCron('*/5 * * * *')).toBe('每 5 分钟')
    expect(describeCron('0 * * * *')).toBe('每小时整点')
    expect(describeCron('30 * * * *')).toBe('每小时第 30 分钟')
  })

  it('describes a daily clock time with a padded hour', () => {
    expect(describeCron('0 16 * * *')).toBe('每天 16:00')
    expect(describeCron('30 9 * * *')).toBe('每天 09:30')
  })

  it('describes weekday ranges and lists', () => {
    expect(describeCron('0 16 * * 1-5')).toBe('每周一至周五 16:00')
    expect(describeCron('30 15 * * 1-5')).toBe('每周一至周五 15:30')
    expect(describeCron('0 9 * * 1')).toBe('每周一 09:00')
    expect(describeCron('0 9 * * 0')).toBe('每周日 09:00')
    expect(describeCron('0 9 * * 7')).toBe('每周日 09:00')
    expect(describeCron('0 8 * * 1,3,5')).toBe('每周一、周三、周五 08:00')
  })

  it('describes monthly and yearly days', () => {
    expect(describeCron('0 16 1 * *')).toBe('每月 1 日 16:00')
    expect(describeCron('0 16 1 1 *')).toBe('每年 1 月 1 日 16:00')
  })

  it('joins a date prefix with a frequency', () => {
    expect(describeCron('0 * * * 1-5')).toBe('每周一至周五的每小时整点')
    expect(describeCron('*/10 * 1 * *')).toBe('每月 1 日的每 10 分钟')
  })

  it('tolerates surrounding and repeated whitespace', () => {
    expect(describeCron('  0   16 * * *  ')).toBe('每天 16:00')
  })

  it('returns null when the field count is wrong', () => {
    expect(describeCron('')).toBeNull()
    expect(describeCron('   ')).toBeNull()
    expect(describeCron('0 16 * *')).toBeNull()
    expect(describeCron('0 16 * * 1-5 2026')).toBeNull()
  })

  it('returns null on illegal characters', () => {
    expect(describeCron('0 16 * * 1~5')).toBeNull()
    expect(describeCron('abc')).toBeNull()
    expect(describeCron('0 16 * * MON')).toBeNull()
    expect(describeCron('0 16 ? * *')).toBeNull()
  })

  it('returns null when a field is out of range', () => {
    expect(describeCron('60 16 * * *')).toBeNull()
    expect(describeCron('0 24 * * *')).toBeNull()
    expect(describeCron('0 16 32 * *')).toBeNull()
    expect(describeCron('0 16 0 * *')).toBeNull()
    expect(describeCron('0 16 * 13 *')).toBeNull()
    expect(describeCron('0 16 * * 8')).toBeNull()
    expect(describeCron('*/0 * * * *')).toBeNull()
    expect(describeCron('0 16 * * 5-1')).toBeNull()
  })

  it('returns null for shapes it deliberately does not read', () => {
    // A wildcard minute under a fixed hour, weekday combined with day-of-month,
    // and stepped hours all have readings that are easy to get subtly wrong —
    // callers fall back to the raw expression instead.
    expect(describeCron('* 16 * * *')).toBeNull()
    expect(describeCron('0 16 1 * 1')).toBeNull()
    expect(describeCron('0 */2 * * *')).toBeNull()
  })
})
