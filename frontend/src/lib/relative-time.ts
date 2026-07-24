/** Human "x 分钟前" style relative time for a unix-seconds timestamp; falls
 * back to a locale date after a week. `now` is injectable for testing. */
export function relativeTime(unixSeconds: number, now: number = Date.now()): string {
  if (!unixSeconds) return ''
  const diffMs = now - unixSeconds * 1000
  const mins = Math.floor(diffMs / 60_000)
  if (mins < 1) return '刚刚'
  if (mins < 60) return `${mins} 分钟前`
  const hours = Math.floor(mins / 60)
  if (hours < 24) return `${hours} 小时前`
  const days = Math.floor(hours / 24)
  if (days < 7) return `${days} 天前`
  return new Date(unixSeconds * 1000).toLocaleDateString()
}
