import type { SourceConfig } from '@/types'
import { createClient } from './http'

export type AIProvider = 'openai_compatible' | 'acp'
export type ACPAgent = 'codex_cli' | 'claude_code_cli' | 'opencode_cli' | 'custom' | ''
export type OCRProvider = 'tencent_cloud'

export type ACPConfigView = {
  agent: ACPAgent
  command: string
  args: string[]
  cwd: string
  timeout_seconds: number
  auto_approve: boolean
  model: string
  thought_level: string
}

export type AIConfigView = {
  provider: AIProvider
  base_url: string
  api_key: string
  api_key_set: boolean
  model_name: string
  tushare_token: string
  tushare_token_set: boolean
  acp_config: ACPConfigView
}

export type SMTPConfigView = {
  host: string
  port: number
  username: string
  password: string
  password_set: boolean
  from: string
  to: string
  enabled: boolean
}

export type OCRConfigView = {
  provider: OCRProvider
  secret_id: string
  secret_id_set: boolean
  secret_key: string
  secret_key_set: boolean
  region: string
  allow_fallback: boolean
}

export type SettingsView = {
  source_config: SourceConfig
  smtp_config?: SMTPConfigView
  ocr_config?: OCRConfigView
  digest_ai_config?: AIConfigView
}

export type AIConfigUpdate = Partial<{
  provider: AIProvider
  base_url: string
  api_key: string
  model_name: string
  tushare_token: string
  acp_config: Partial<{
    agent: ACPAgent
    command: string
    args: string[]
    cwd: string
    timeout_seconds: number
    auto_approve: boolean
    model: string
    thought_level: string
  }>
}>

export type SettingsUpdate = {
  source_config?: SourceConfig
  smtp_config?: Partial<{
    host: string
    port: number
    username: string
    password: string
    from: string
    to: string
    enabled: boolean
  }>
  ocr_config?: Partial<{
    provider: OCRProvider
    secret_id: string
    secret_key: string
    region: string
    allow_fallback: boolean
  }>
  digest_ai_config?: AIConfigUpdate
}

export function isAIConfigReady(aiConfig: AIConfigView | undefined): boolean {
  if (!aiConfig) return false
  if (aiConfig.provider === 'acp') {
    if (aiConfig.acp_config.agent === 'custom') {
      return aiConfig.acp_config.command.trim() !== ''
    }
    return (
      aiConfig.acp_config.agent === 'codex_cli' ||
      aiConfig.acp_config.agent === 'claude_code_cli' ||
      aiConfig.acp_config.agent === 'opencode_cli'
    )
  }
  return aiConfig.api_key_set
}

const client = createClient(15_000)

export async function fetchSettings(): Promise<SettingsView> {
  const res = await client.get<SettingsView>('/settings')
  return res.data
}

export async function updateSettings(payload: SettingsUpdate): Promise<void> {
  await client.put('/settings', payload)
}

export type ACPProbedValue = { id: string; name: string }
export type ACPProbedOption = {
  id: string
  category: string
  name: string
  current_value: string
  values: ACPProbedValue[]
}
export type ACPProbeRequest = {
  agent: ACPAgent
  command?: string
  args?: string[]
  cwd?: string
}

/** Admin-only: send a fixed test message over the stored SMTP config. */
export async function sendTestEmail(): Promise<void> {
  await client.post('/settings/smtp/test')
}

export async function probeACPOptions(req: ACPProbeRequest): Promise<ACPProbedOption[]> {
  const res = await client.post<{ options: ACPProbedOption[] }>('/settings/acp/probe', req)
  return res.data.options ?? []
}

export type AITestResult = { ok: boolean; model: string; reply: string }

/** Admin-only: probe the global 资讯解读 AI config with a tiny completion. */
export async function testDigestAI(): Promise<AITestResult> {
  return (await client.post<AITestResult>('/settings/digest-ai/test')).data
}
