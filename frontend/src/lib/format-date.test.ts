import { describe, expect, it } from 'vitest'
import { formatDateTime } from './format-date'

describe('formatDateTime', () => {
  it('returns a dash for empty/missing input', () => {
    expect(formatDateTime('')).toBe('—')
    expect(formatDateTime(undefined)).toBe('—')
    expect(formatDateTime(null)).toBe('—')
  })

  it('returns a dash for an unparseable date', () => {
    expect(formatDateTime('not-a-date')).toBe('—')
  })

  it('renders one unambiguous shape regardless of the browser locale', () => {
    // toLocaleString() gives 7/28/2026 in en-US, 28.7.2026 in de-DE and
    // 2026/7/28 in zh-CN — for a financial timestamp the month/day order is
    // not a detail you want the browser deciding.
    expect(formatDateTime('2026-07-28T15:06:42+08:00')).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/)
  })

  it('shows the timestamp in local time, zero-padded', () => {
    // Constructed from local parts so the assertion holds in any TZ.
    const local = new Date(2026, 6, 8, 9, 5, 0) // 2026-07-08 09:05 local
    expect(formatDateTime(local.toISOString())) .toBe('2026-07-08 09:05')
  })

  it('accepts a unix-millisecond number as well as a string', () => {
    const local = new Date(2026, 11, 31, 23, 59, 0)
    expect(formatDateTime(local.getTime())).toBe('2026-12-31 23:59')
  })
})
