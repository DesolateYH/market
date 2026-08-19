import { createClient } from './http'

const client = createClient(30_000)

export type JobKind =
  | 'run_portfolio_analysis'
  | 'evaluate_alerts'
  | 'generate_report'
  | 'generate_recommendation'
  | 'refresh_backtest'

export const JOB_KIND_LABELS: Record<JobKind, string> = {
  run_portfolio_analysis: '组合分析',
  evaluate_alerts: '告警检查（可选）',
  generate_report: '生成报表',
  generate_recommendation: '生成调仓建议',
  refresh_backtest: '刷新推荐回测',
}

/**
 * What a kind needs pointed at. 'none' is not an oversight: refreshing the
 * backtest covers the whole account, so asking which portfolio would be asking a
 * question with no answer.
 */
export const JOB_KIND_TARGET: Record<JobKind, 'portfolio' | 'template' | 'none'> = {
  run_portfolio_analysis: 'portfolio',
  evaluate_alerts: 'portfolio',
  generate_report: 'template',
  generate_recommendation: 'portfolio',
  refresh_backtest: 'none',
}

/** What each kind does, and when it is worth scheduling at all. */
export const JOB_KIND_HINTS: Record<JobKind, string> = {
  run_portfolio_analysis: '按计划让 AI 分析该组合，结果进入分析历史。',
  evaluate_alerts: '告警规则本身已经每 15 分钟自动检查一次，这个调度只在你想按固定时间额外检查一次时才需要。',
  generate_report: '按计划生成报表；模板里填了收件人就会同时发邮件。',
  generate_recommendation: '按计划生成调仓建议，仍需你手动确认执行。',
  refresh_backtest: '回测是打开页面时才算的，所以刚满评估周期的推荐要等到有人去看才会更新。这个调度按计划把最近几轮推荐重算一遍并落库，覆盖整个账号，不用选组合。',
}

export type ScheduledJob = {
  id: string
  name: string
  kind: JobKind
  cron_expr: string
  payload: { portfolio_id?: string; template_id?: string } | Record<string, unknown>
  enabled: boolean
  last_run_at?: string
  /**
   * How the last finished run went. Absent when the job has never run — which is
   * not the same as having failed.
   *
   * A list showing only last_run_at cannot tell a job that has failed every night
   * for a month from one that works: both read 上次运行 <昨天 03:00>.
   */
  last_run_status?: string
  /** Consecutive runs ending in that status. Capped, so a large value means "at least". */
  last_run_streak?: number
  next_run_at?: string
  created_at: string
  updated_at: string
}

export type ScheduleInput = {
  name: string
  kind: JobKind
  cron_expr: string
  payload: Record<string, unknown>
  enabled: boolean
}

export type JobRun = {
  id: string
  job_id: string
  started_at: string
  completed_at?: string
  status: 'running' | 'completed' | 'failed'
  log: string
}

export async function listSchedules(): Promise<ScheduledJob[]> {
  return (await client.get<ScheduledJob[]>('/schedules')).data
}
export async function getSchedule(id: string): Promise<ScheduledJob> {
  return (await client.get<ScheduledJob>(`/schedules/${id}`)).data
}
export async function createSchedule(input: ScheduleInput): Promise<{ id: string }> {
  return (await client.post<{ id: string }>('/schedules', input)).data
}
export async function updateSchedule(id: string, input: ScheduleInput): Promise<void> {
  await client.put(`/schedules/${id}`, input)
}
export async function deleteSchedule(id: string): Promise<void> {
  await client.delete(`/schedules/${id}`)
}
export async function enableSchedule(id: string): Promise<void> {
  await client.post(`/schedules/${id}/enable`)
}
export async function disableSchedule(id: string): Promise<void> {
  await client.post(`/schedules/${id}/disable`)
}
/** Queue one immediate execution; the outcome lands in the job's run history. */
export async function runScheduleNow(id: string): Promise<void> {
  await client.post(`/schedules/${id}/run`)
}
export async function listJobRuns(id: string, limit = 10): Promise<JobRun[]> {
  return (await client.get<JobRun[]>(`/schedules/${id}/runs`, { params: { limit } })).data
}

/**
 * Ordered cheapest-to-reason-about first. There is deliberately no per-minute
 * preset: every job kind here calls the AI, so one stray click used to mean an
 * analysis a minute until the token bill showed up.
 */
export const CRON_PRESETS: { label: string; value: string }[] = [
  { label: '每工作日 15:30（收盘后）', value: '30 15 * * 1-5' },
  { label: '每日 16:00', value: '0 16 * * *' },
  { label: '每周一 9:00', value: '0 9 * * 1' },
  { label: '每小时', value: '0 * * * *' },
]
