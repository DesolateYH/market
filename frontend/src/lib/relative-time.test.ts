import { describe, expect, it } from 'vitest'
import { relativeTime } from './relative-time'

const now = 1_000_000_000_000 // fixed "now" in ms
const secAgo = (ms: number) => Math.floor((now - ms) / 1000)

describe('relativeTime', () => {
  it('returns empty for a falsy timestamp', () => {
    expect(relativeTime(0, now)).toBe('')
  })
  it('shows 刚刚 under a minute', () => {
    expect(relativeTime(secAgo(30_000), now)).toBe('刚刚')
  })
  it('shows minutes under an hour', () => {
    expect(relativeTime(secAgo(5 * 60_000), now)).toBe('5 分钟前')
  })
  it('rolls over to hours at exactly 60 minutes', () => {
    expect(relativeTime(secAgo(60 * 60_000), now)).toBe('1 小时前')
  })
  it('shows hours under a day', () => {
    expect(relativeTime(secAgo(3 * 60 * 60_000), now)).toBe('3 小时前')
  })
  it('rolls over to days at exactly 24 hours', () => {
    expect(relativeTime(secAgo(24 * 60 * 60_000), now)).toBe('1 天前')
  })
  it('shows days under a week', () => {
    expect(relativeTime(secAgo(3 * 24 * 60 * 60_000), now)).toBe('3 天前')
  })
  it('falls back to a date string at a week or more', () => {
    const eightDays = secAgo(8 * 24 * 60 * 60_000)
    expect(relativeTime(eightDays, now)).toBe(new Date(eightDays * 1000).toLocaleDateString())
  })
})
