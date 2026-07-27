type SeverityStyle = { label: string; cls: string }

const STYLES: Record<string, SeverityStyle> = {
  info: { label: '信息', cls: 'border-border bg-muted text-muted-foreground' },
  warning: { label: '警告', cls: 'border-amber-500/40 bg-amber-500/10 text-amber-600 dark:text-amber-400' },
  critical: { label: '严重', cls: 'border-red-500/40 bg-red-500/10 text-red-600 dark:text-red-400' },
}

/** Badge label and colour classes for an alert/notification severity. */
export function severityStyle(severity?: string): SeverityStyle {
  return STYLES[severity ?? ''] ?? STYLES.info
}
