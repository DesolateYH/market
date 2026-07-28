/**
 * Timestamps render as `2026-07-28 15:06` in local time, everywhere.
 *
 * toLocaleString() follows the browser: 7/28/2026 in en-US, 28.7.2026 in
 * de-DE, 2026/7/28 in zh-CN. For a financial timestamp — when an alert fired,
 * when a report was generated, when someone signed in — the month/day order is
 * not something to leave to a system setting. Returns "—" for missing or
 * unparseable input so views never show the literal "Invalid Date".
 */
export function formatDateTime(value?: string | number | null): string {
  if (value == null || value === '') return '—'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return '—'
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}
