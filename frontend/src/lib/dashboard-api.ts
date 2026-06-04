import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 30_000,
})

export type DashNotification = { id: string; title: string; severity: string; created_at: string }
export type DashAlertEvent = { id: string; message: string; severity: string; fired_at: string }
export type DashJob = { id: string; name: string; cron_expr: string; next_run_at?: string }
export type DashReport = { id: string; status: string; output_format: string; generated_at: string }

export type Overview = {
  portfolio_count: number
  total_invested: number
  recent_analysis_count: number
  unread_notifications: number
  latest_notifications: DashNotification[]
  active_alert_count: number
  recent_alert_events: DashAlertEvent[]
  upcoming_jobs: DashJob[]
  recent_reports: DashReport[]
}

export async function getOverview(): Promise<Overview> {
  return (await client.get<Overview>('/dashboard/overview')).data
}
