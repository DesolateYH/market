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
  it('formats a valid ISO timestamp identically to toLocaleString', () => {
    const iso = '2026-01-02T03:04:05Z'
    expect(formatDateTime(iso)).toBe(new Date(iso).toLocaleString())
  })
})
