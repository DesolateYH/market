import { createClient } from './http'

const client = createClient(60_000)

export type ReportFormat = 'markdown' | 'html' | 'xlsx'
export type ReportSection = 'portfolio_overview' | 'ai_summary' | 'performance' | 'alerts' | 'industry_mix' | 'position_changes'

export type ReportTemplate = {
  id: string
  name: string
  output_format: ReportFormat
  sections: string[]
  portfolio_ids: string[]
  email_recipients: string[]
  created_at: string
  updated_at: string
}

export type ReportTemplateInput = {
  name: string
  output_format: ReportFormat
  sections: string[]
  portfolio_ids: string[]
  email_recipients: string[]
}

export type ReportRun = {
  id: string
  template_id: string
  triggered_by: string
  status: 'running' | 'completed' | 'failed'
  generated_at: string
  completed_at?: string
  output_format: ReportFormat
  error_message: string
}

export const FORMAT_LABELS: Record<ReportFormat, string> = {
  markdown: 'Markdown',
  html: 'HTML',
  xlsx: 'Excel (XLSX)',
}

export const SECTION_LABELS: Record<ReportSection, string> = {
  portfolio_overview: '持仓概览',
  ai_summary: 'AI 分析摘要',
  performance: '绩效指标',
  alerts: '近期告警',
  industry_mix: '持仓行业分布',
  position_changes: '持仓变动（近 30 天）',
}

const apiBase = import.meta.env.VITE_API_BASE_URL ?? '/api'
/**
 * API path for the generated file (served as an attachment).
 *
 * Pass it to openDownload, which attaches a short-lived ticket. The session token must
 * not appear in a URL: nginx writes the full request line into its access log.
 */
export function downloadUrl(runId: string): string {
  return `${apiBase}/report-runs/${runId}/download`
}

export async function listTemplates(): Promise<ReportTemplate[]> {
  return (await client.get<ReportTemplate[]>('/report-templates')).data
}
export async function getTemplate(id: string): Promise<ReportTemplate> {
  return (await client.get<ReportTemplate>(`/report-templates/${id}`)).data
}
export async function createTemplate(input: ReportTemplateInput): Promise<{ id: string }> {
  return (await client.post<{ id: string }>('/report-templates', input)).data
}
export async function updateTemplate(id: string, input: ReportTemplateInput): Promise<void> {
  await client.put(`/report-templates/${id}`, input)
}
export async function deleteTemplate(id: string): Promise<void> {
  await client.delete(`/report-templates/${id}`)
}
export async function renderTemplate(id: string): Promise<{ run_id: string }> {
  return (await client.post<{ run_id: string }>(`/report-templates/${id}/render`)).data
}
export async function listRuns(templateId?: string, limit = 50): Promise<ReportRun[]> {
  return (await client.get<ReportRun[]>('/report-runs', { params: { template_id: templateId, limit } })).data
}

/** Deletes one generated report and its file on the server. */
export async function deleteReportRun(runId: string): Promise<void> {
  await client.delete(`/report-runs/${runId}`)
}
