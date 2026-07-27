import { describe, expect, it } from 'vitest'
import { runStatusLabel, triggerLabel } from './run-labels'

describe('runStatusLabel', () => {
  it('translates the three run states shared by analyses, jobs and reports', () => {
    expect(runStatusLabel('running')).toBe('进行中')
    expect(runStatusLabel('completed')).toBe('已完成')
    expect(runStatusLabel('failed')).toBe('失败')
  })

  it('passes an unknown status through instead of blanking it', () => {
    expect(runStatusLabel('queued')).toBe('queued')
    expect(runStatusLabel(undefined)).toBe('—')
  })
})

describe('triggerLabel', () => {
  it('translates how a run was started', () => {
    expect(triggerLabel('manual')).toBe('手动')
    expect(triggerLabel('scheduled')).toBe('定时')
    expect(triggerLabel('alert_check')).toBe('告警检查')
  })

  it('passes an unknown trigger through', () => {
    expect(triggerLabel('webhook')).toBe('webhook')
    expect(triggerLabel(undefined)).toBe('—')
  })
})
