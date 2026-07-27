import { describe, expect, it } from 'vitest'
import { severityStyle } from './severity'

describe('severityStyle', () => {
  it('labels the three known severities', () => {
    expect(severityStyle('info').label).toBe('信息')
    expect(severityStyle('warning').label).toBe('警告')
    expect(severityStyle('critical').label).toBe('严重')
  })

  it('falls back to the info style for an unknown or missing severity', () => {
    expect(severityStyle('bogus')).toEqual(severityStyle('info'))
    expect(severityStyle(undefined)).toEqual(severityStyle('info'))
  })

  it('gives each severity its own colour classes', () => {
    expect(severityStyle('warning').cls).not.toBe(severityStyle('critical').cls)
  })
})
