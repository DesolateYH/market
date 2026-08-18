import { METRIC_LABELS, metricRequiresCode, type AlertMetric, type Comparator } from './alert-api'

export type AlertPreviewInput = {
  portfolioName: string
  metric: AlertMetric
  comparator: Comparator
  /** Raw form values: the preview has to describe what is typed, not a parsed rule. */
  threshold: string
  code: string
  cooldown: string
  quietFrom?: string
  quietTo?: string
}

/** Every metric but the absolute price threshold is expressed in percent. */
export function metricIsPercent(metric: AlertMetric): boolean {
  return metric !== 'holding_price_abs'
}

// 跌破/涨过 only reads right for signed change metrics. 回撤 is a positive
// magnitude, so 「涨过 10%」 would describe the opposite of what it means.
// 最大行业占比 is a share, not a change, so it belongs with 回撤 rather than here:
// 「涨过 25%」 would describe an industry that grew by a quarter instead of one
// that is a quarter of the book.
const DIRECTIONAL_METRICS: AlertMetric[] = [
  'holding_price_pct',
  'portfolio_price_pct',
  'holding_gain_pct',
  'portfolio_gain_pct',
]

/** How the comparator reads inside the preview sentence. */
export function comparatorLabel(metric: AlertMetric, comparator: Comparator): string {
  if (DIRECTIONAL_METRICS.includes(metric)) return comparator === 'lt' ? '跌破' : '涨过'
  return comparator === 'lt' ? '低于' : '高于'
}

/** Same label for the select, keeping 低于/高于 visible so the mapping is learnable. */
export function comparatorOptionLabel(metric: AlertMetric, comparator: Comparator): string {
  const plain = comparator === 'lt' ? '低于' : '高于'
  const label = comparatorLabel(metric, comparator)
  return label === plain ? plain : `${label}（${plain}）`
}

function thresholdText(metric: AlertMetric, threshold: string): string {
  const value = Number(threshold)
  if (!threshold.trim() || !Number.isFinite(value)) return '（未填阈值）'
  return `${value}${metricIsPercent(metric) ? '%' : ''}`
}

function cooldownText(cooldown: string): string {
  const minutes = Number(cooldown)
  if (!cooldown.trim() || !Number.isInteger(minutes) || minutes < 0) return '冷却时间无效'
  return minutes === 0 ? '每次命中都提醒' : `冷却 ${minutes} 分钟`
}

/**
 * The rule as one Chinese sentence. Six separate controls made it easy to save
 * the opposite of what was meant (跌超 3% is 低于 -3, not 高于 3); reading the
 * sentence back is the only check the user can actually perform before saving.
 */
export function buildAlertPreview(input: AlertPreviewInput): string {
  const parts = [`当「${input.portfolioName.trim() || '未选择组合'}」的`]
  if (metricRequiresCode(input.metric)) parts.push(input.code.trim() || '（未填代码）')
  parts.push(
    METRIC_LABELS[input.metric],
    comparatorLabel(input.metric, input.comparator),
    thresholdText(input.metric, input.threshold),
    '时提醒我',
  )
  const tail = [cooldownText(input.cooldown)]
  if (input.quietFrom?.trim() && input.quietTo?.trim()) {
    tail.push(`${input.quietFrom.trim()}–${input.quietTo.trim()} 免打扰`)
  }
  return `${parts.join(' ')}（${tail.join('，')}）`
}
