const STATUS: Record<string, string> = {
  running: '进行中',
  completed: '已完成',
  failed: '失败',
}

const TRIGGER: Record<string, string> = {
  manual: '手动',
  scheduled: '定时',
  alert_check: '告警检查',
}

/** Analysis / job / report run status in Chinese; unknown values pass through. */
export function runStatusLabel(status?: string): string {
  if (!status) return '—'
  return STATUS[status] ?? status
}

/** How a run was started, in Chinese; unknown values pass through. */
export function triggerLabel(trigger?: string): string {
  if (!trigger) return '—'
  return TRIGGER[trigger] ?? trigger
}
