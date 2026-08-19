import { describe, expect, it } from 'vitest'
import { runStatusClass, runStatusLabel, triggerLabel } from './run-labels'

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

// The task centre reports a finished analysis as 'succeeded' while every other
// surface calls the same thing 'completed'; both must read 已完成, or the same
// run looks like two records.
describe('runStatusLabel across surfaces', () => {
  it('gives succeeded and completed the same words', () => {
    expect(runStatusLabel('succeeded')).toBe('已完成')
    expect(runStatusLabel('completed')).toBe('已完成')
  })
})

// In a column of identical black text, a failed run has to be read line by
// line to be found.
describe('runStatusClass', () => {
  it('marks a failure so it can be spotted at a glance', () => {
    expect(runStatusClass('failed')).toContain('destructive')
  })

  it('plays down the states that are merely in progress', () => {
    expect(runStatusClass('running')).toContain('muted')
    expect(runStatusClass('queued')).toContain('muted')
  })

  it('leaves a finished run in the normal text colour', () => {
    expect(runStatusClass('completed')).toBe('')
    expect(runStatusClass(undefined)).toBe('')
  })
})

// A scheduled job whose book is archived records a skip: nothing ran, and nothing
// is wrong. Without a label the raw English printed on an all-Chinese page; with
// the wrong colour it would read as a failure in a column of 180 runs.
describe('skipped runs', () => {
  it('names the status in Chinese', () => {
    expect(runStatusLabel('skipped')).toBe('已跳过')
  })

  it('does not colour it as a failure', () => {
    expect(runStatusClass('skipped')).not.toBe('text-destructive')
    expect(runStatusClass('skipped')).toBe('text-muted-foreground')
  })
})
