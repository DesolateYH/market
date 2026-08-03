/**
 * Turns a five-field cron expression into a Chinese sentence.
 *
 * A schedule list that only shows `0 16 * * 1-5` is unreadable three months
 * later, so every view that prints a cron runs it through here first. Only the
 * shapes we can read *unambiguously* are covered; anything else returns null
 * and the caller falls back to the raw expression. Guessing would be worse
 * than not translating: a wrong reading is a schedule that silently burns
 * tokens at the wrong cadence.
 */

const WEEKDAYS = ['日', '一', '二', '三', '四', '五', '六']

const pad = (n: number) => String(n).padStart(2, '0')

/** Parses a plain integer field, returning null outside [min, max]. */
function parseNumber(field: string, min: number, max: number): number | null {
  if (!/^\d{1,2}$/.test(field)) return null
  const n = Number(field)
  return n >= min && n <= max ? n : null
}

function weekdayName(n: number): string {
  // Both 0 and 7 mean Sunday in cron.
  return `周${WEEKDAYS[n % 7]}`
}

/** "每周一至周五" / "每周一、周三" / "每周一", or null if unreadable. */
function describeWeekday(field: string): string | null {
  const range = /^(\d)-(\d)$/.exec(field)
  if (range) {
    const from = parseNumber(range[1], 0, 7)
    const to = parseNumber(range[2], 0, 7)
    if (from === null || to === null || from >= to) return null
    return `每${weekdayName(from)}至${weekdayName(to)}`
  }
  const parts = field.split(',')
  const days: number[] = []
  for (const part of parts) {
    const n = parseNumber(part, 0, 7)
    if (n === null) return null
    days.push(n)
  }
  return `每${days.map(weekdayName).join('、')}`
}

type TimePhrase = { text: string; isClock: boolean }

/** The minute+hour half of the sentence. */
function describeTime(minute: string, hour: string): TimePhrase | null {
  if (minute === '*' || minute.startsWith('*/')) {
    // A wildcard minute under a fixed hour ("* 16 * * *") reads as a whole hour
    // of firings; too easy to misread, so leave it to the raw expression.
    if (hour !== '*') return null
    if (minute === '*') return { text: '每分钟', isClock: false }
    const step = parseNumber(minute.slice(2), 1, 59)
    return step === null ? null : { text: `每 ${step} 分钟`, isClock: false }
  }

  const min = parseNumber(minute, 0, 59)
  if (min === null) return null
  if (hour === '*') {
    return { text: min === 0 ? '每小时整点' : `每小时第 ${min} 分钟`, isClock: false }
  }
  const h = parseNumber(hour, 0, 23)
  if (h === null) return null
  return { text: `${pad(h)}:${pad(min)}`, isClock: true }
}

/** The day/month/weekday prefix, or '' for "every day". */
function describeDate(dom: string, month: string, dow: string): string | null {
  if (dow !== '*') {
    // Cron ORs day-of-month with day-of-week; spelling that out is a trap.
    if (dom !== '*' || month !== '*') return null
    return describeWeekday(dow)
  }
  let monthPrefix = ''
  if (month !== '*') {
    const m = parseNumber(month, 1, 12)
    if (m === null) return null
    monthPrefix = `每年 ${m} 月`
  }
  if (dom === '*') return monthPrefix === '' ? '' : `${monthPrefix}每天`
  const day = parseNumber(dom, 1, 31)
  if (day === null) return null
  return monthPrefix === '' ? `每月 ${day} 日` : `${monthPrefix} ${day} 日`
}

export function describeCron(expr: string): string | null {
  const fields = expr.trim().split(/\s+/)
  if (fields.length !== 5 || fields.some((f) => f === '')) return null

  const [minute, hour, dom, month, dow] = fields
  const time = describeTime(minute, hour)
  if (!time) return null
  const date = describeDate(dom, month, dow)
  if (date === null) return null

  if (date === '') return time.isClock ? `每天 ${time.text}` : time.text
  return time.isClock ? `${date} ${time.text}` : `${date}的${time.text}`
}
