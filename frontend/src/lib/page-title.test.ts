import { describe, expect, it } from 'vitest'
import { APP_NAME, formatPageTitle } from './page-title'

describe('formatPageTitle', () => {
  it('uses the deepest matched route title', () => {
    const matches = [{ handle: { title: '组合' } }, { handle: { title: '编辑组合' } }]
    expect(formatPageTitle(matches)).toBe(`编辑组合 · ${APP_NAME}`)
  })

  it('falls back to a parent title when the leaf has none', () => {
    expect(formatPageTitle([{ handle: { title: '组合' } }, {}])).toBe(`组合 · ${APP_NAME}`)
  })

  it('is just the app name when nothing declares a title', () => {
    expect(formatPageTitle([{}, { handle: {} }])).toBe(APP_NAME)
    expect(formatPageTitle([])).toBe(APP_NAME)
  })

  it('ignores a non-string title', () => {
    expect(formatPageTitle([{ handle: { title: 42 } }])).toBe(APP_NAME)
  })
})
