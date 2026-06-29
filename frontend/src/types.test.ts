import { describe, expect, it } from 'vitest'
import { isAnalysisStage } from './types'

describe('isAnalysisStage', () => {
  it('accepts the known analysis stages', () => {
    expect(isAnalysisStage('quotes')).toBe(true)
    expect(isAnalysisStage('sources')).toBe(true)
    expect(isAnalysisStage('ai')).toBe(true)
  })

  it('rejects unknown or non-string values', () => {
    expect(isAnalysisStage('done')).toBe(false)
    expect(isAnalysisStage('')).toBe(false)
    expect(isAnalysisStage(undefined)).toBe(false)
    expect(isAnalysisStage(null)).toBe(false)
    expect(isAnalysisStage(42)).toBe(false)
  })
})
