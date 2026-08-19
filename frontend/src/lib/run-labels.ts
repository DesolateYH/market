const STATUS: Record<string, string> = {
  queued: '排队中',
  running: '进行中',
  completed: '已完成',
  // The task centre's own tasks report 'succeeded' for what every other surface
  // calls 'completed'. Same words for the same thing, or one analysis reads as
  // two different records depending on where you look at it.
  succeeded: '已完成',
  // A recommendation run gets this the moment the user clicks 标记已执行, and
  // the pass-through below then printed the raw English on an all-Chinese page.
  executed: '已执行',
  failed: '失败',
  canceled: '已取消',
  // A job whose target is archived: nothing ran, and nothing is wrong. Without
  // this the raw English would print on an all-Chinese page.
  skipped: '已跳过',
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

/**
 * Text colour for a run status. Every list rendered these as identical black
 * text, so finding the failed runs in a column of 180 scheduled analyses meant
 * reading it line by line. Returns '' for the ordinary case so callers can
 * concatenate it without a conditional.
 */
export function runStatusClass(status?: string): string {
  if (status === 'failed') return 'text-destructive'
  // Cancelled is something the user did, and skipped is something the schedule
  // decided — neither is something that went wrong.
  if (status === 'running' || status === 'queued' || status === 'canceled' || status === 'skipped') return 'text-muted-foreground'
  return ''
}

/** How a run was started, in Chinese; unknown values pass through. */
export function triggerLabel(trigger?: string): string {
  if (!trigger) return '—'
  return TRIGGER[trigger] ?? trigger
}
