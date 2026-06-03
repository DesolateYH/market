import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 30_000,
})

export type AlertMetric = 'holding_price_abs' | 'holding_price_pct' | 'portfolio_price_pct' | 'portfolio_drawdown_pct'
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
  enabled: boolean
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
  enabled: boolean
}

export type AlertEvent = {
  id: string
  rule_id: string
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
}

export function metricRequiresCode(m: AlertMetric): boolean {
  return m === 'holding_price_abs' || m === 'holding_price_pct'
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
export async function listAlertEvents(portfolioId?: string, limit = 50): Promise<AlertEvent[]> {
  return (await client.get<AlertEvent[]>('/alert-events', { params: { portfolio_id: portfolioId, limit } })).data
}
