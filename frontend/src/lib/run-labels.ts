const STATUS: Record<string, string> = {
  queued: '排队中',
  running: '进行中',
  completed: '已完成',
  // A recommendation run gets this the moment the user clicks 标记已执行, and
  // the pass-through below then printed the raw English on an all-Chinese page.
  executed: '已执行',
  failed: '失败',
  canceled: '已取消',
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
