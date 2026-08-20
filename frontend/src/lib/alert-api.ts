import { createClient } from './http'
import { withAccessToken } from './auth-token'

const client = createClient(30_000)

export type AlertMetric =
  | 'holding_price_abs'
  | 'holding_price_pct'
  | 'portfolio_price_pct'
  | 'portfolio_drawdown_pct'
  | 'holding_gain_pct'
  | 'portfolio_gain_pct'
  | 'industry_top_weight_pct'
export type Comparator = 'gt' | 'lt'
export type AlertSeverity = 'info' | 'warning' | 'critical'

export type AlertRule = {
  id: string
  portfolio_id: string
  name: string
  metric: AlertMetric
  comparator: Comparator
  threshold: number
  code: string
  severity: AlertSeverity
  channels: string[]
  cooldown_minutes: number
  /** "HH:MM"; both empty = no quiet window. */
  quiet_from?: string
  quiet_to?: string
  enabled: boolean
  /**
   * The owning book is archived, so this rule cannot fire however enabled it
   * says it is — an archived book leaves the background sweep. Derived by the
   * server at read time; it is not stored and not part of a backup.
   */
  portfolio_archived?: boolean
  /**
   * Firings in the last ALERT_FIRED_WINDOW_DAYS. Derived at read time.
   *
   * A real 0 is the signal for "this threshold may never be reachable", so it is
   * only trustworthy when fired_count_unknown is absent — a count that could not
   * be read must not read as a rule that has never gone off.
   */
  recent_fired_count?: number
  fired_count_unknown?: boolean
  /**
   * The window recent_fired_count actually covers: the standard window, or the
   * rule's own age when it is younger.
   *
   * From the server because it needs a clock, and reading one during render is an
   * impure call that re-runs on every re-render and can disagree with itself.
   */
  fired_window_days?: number
  last_triggered_at?: string
  created_at: string
  updated_at: string
}

export type AlertRuleInput = {
  portfolio_id: string
  name: string
  metric: AlertMetric
  comparator: Comparator
  threshold: number
  code: string
  severity: AlertSeverity
  channels: string[]
  cooldown_minutes: number
  /** "HH:MM"; both empty = no quiet window. */
  quiet_from?: string
  quiet_to?: string
  enabled: boolean
}

export type AlertEvent = {
  id: string
  rule_id: string
  /**
   * The name the rule had when this fired, captured at the time.
   *
   * Absent for rows written before the column existed, which fall back to a join
   * against the rule list. A rule deleted since keeps its events, so this is the
   * only thing that keeps that history readable.
   */
  rule_name?: string
  portfolio_id: string
  fired_at: string
  severity: AlertSeverity
  message: string
  observed_value: number
  threshold: number
}

export type TestResult = {
  would_trigger: boolean
  observed_value: number
  message: string
}

export const METRIC_LABELS: Record<AlertMetric, string> = {
  holding_price_abs: '持仓价格阈值',
  holding_price_pct: '持仓涨跌幅',
  portfolio_price_pct: '组合加权涨跌幅',
  portfolio_drawdown_pct: '组合最大回撤',
  holding_gain_pct: '持仓持有收益率（止盈止损）',
  portfolio_gain_pct: '组合持有收益率',
  industry_top_weight_pct: '最大行业占比（穿透后）',
}

// What each metric actually measures, and how to sign the threshold. The names
// alone left the baseline and the sign to guesswork.
export const METRIC_HINTS: Record<AlertMetric, string> = {
  holding_price_abs: '标的最新价格，阈值为价格本身（如「低于 1600」）。',
  holding_price_pct: '标的今日涨跌幅（%）。下跌用负数：跌超 3% 请选「低于」并填 -3。',
  portfolio_price_pct: '按持仓金额加权的今日涨跌幅（%）。下跌用负数，如「低于 -2」。',
  portfolio_drawdown_pct: '组合当前距历史峰值的回撤（%）。回撤为正数，如「高于 10」表示已回撤超过 10%。',
  holding_gain_pct: '该持仓相对成本的累计盈亏（%），与今日涨跌无关。止损填负数，如「低于 -15」；止盈如「高于 30」。需要该持仓已记录成本。',
  portfolio_gain_pct: '整个组合相对总成本的累计盈亏（%）。未记录成本的持仓不计入。亏损用负数，如「低于 -10」。',
  industry_top_weight_pct:
    '穿透基金后最大单一行业占比（%），分母是全部持仓（不含现金）。如「高于 25」表示某个行业已占超过四分之一。能归到行业的持仓不足 60% 时这条规则不判断，也不会误报为 0。',
}

export function metricRequiresCode(m: AlertMetric): boolean {
  return m === 'holding_price_abs' || m === 'holding_price_pct' || m === 'holding_gain_pct'
}

export async function listAlerts(portfolioId?: string): Promise<AlertRule[]> {
  return (await client.get<AlertRule[]>('/alerts', { params: portfolioId ? { portfolio_id: portfolioId } : {} })).data
}
export async function getAlert(id: string): Promise<AlertRule> {
  return (await client.get<AlertRule>(`/alerts/${id}`)).data
}
export async function createAlert(input: AlertRuleInput): Promise<{ id: string }> {
  return (await client.post<{ id: string }>('/alerts', input)).data
}
export async function updateAlert(id: string, input: AlertRuleInput): Promise<void> {
  await client.put(`/alerts/${id}`, input)
}
export async function deleteAlert(id: string): Promise<void> {
  await client.delete(`/alerts/${id}`)
}
export async function testAlert(id: string): Promise<TestResult> {
  return (await client.post<TestResult>(`/alerts/${id}/test`)).data
}
export async function listAlertEvents(
  portfolioId?: string,
  limit = 50,
  severity?: string,
  ruleId?: string,
): Promise<AlertEvent[]> {
  return (
    await client.get<AlertEvent[]>('/alert-events', {
      params: { portfolio_id: portfolioId, limit, severity, rule_id: ruleId },
    })
  ).data
}

/**
 * How many events one download carries. Must match application.AlertExportCap —
 * the number is shown to the user, so a cap the UI understates is worse than no
 * cap at all.
 */
export const ALERT_EXPORT_CAP = 20000

/** The window recent_fired_count covers. Must match application.AlertFiredWindowDays. */
export const ALERT_FIRED_WINDOW_DAYS = 30

/**
 * Direct download URL for the fired-event history behind the given filters.
 *
 * The file names the rule and the portfolio rather than repeating their ids, so
 * it stays readable long after either has been deleted.
 */
export function alertEventsExportUrl(portfolioId?: string, severity?: string, ruleId?: string): string {
  const base = import.meta.env.VITE_API_BASE_URL ?? '/api'
  const params = new URLSearchParams()
  if (portfolioId) params.set('portfolio_id', portfolioId)
  if (severity) params.set('severity', severity)
  if (ruleId) params.set('rule_id', ruleId)
  const query = params.toString()
  // 直链下载无法设请求头，token 走 access_token 查询参数（与流水导出一致）。
  return withAccessToken(`${base}/alert-events/export${query ? `?${query}` : ''}`)
}
