import { describe, expect, it } from 'vitest'
import { runStatusLabel, triggerLabel } from './run-labels'

describe('runStatusLabel', () => {
  it('translates the three run states shared by analyses, jobs and reports', () => {
    expect(runStatusLabel('running')).toBe('进行中')
    expect(runStatusLabel('completed')).toBe('已完成')
    expect(runStatusLabel('failed')).toBe('失败')
  })

  it('passes a genuinely unknown status through instead of blanking it', () => {
    // 'queued' used to be the example here; it is a real status and now has a
    // label, so use something the backend cannot send.
    expect(runStatusLabel('some_future_status')).toBe('some_future_status')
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

  it('translates every status the backend can send', () => {
    // executed is set by 标记已执行 and used to print as "executed · 3 个动作".
    for (const [status, label] of [
      ['queued', '排队中'], ['running', '进行中'], ['completed', '已完成'],
      ['executed', '已执行'], ['failed', '失败'], ['canceled', '已取消'],
    ]) {
      expect(runStatusLabel(status)).toBe(label)
    }
  })
})
