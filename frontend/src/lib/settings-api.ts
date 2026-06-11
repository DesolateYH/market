import axios from 'axios'
import type { SourceConfig } from '@/types'

export type AIProvider = 'openai_compatible' | 'acp'
export type ACPAgent = 'codex_cli' | 'claude_code_cli' | 'custom' | ''

export type ACPConfigView = {
  agent: ACPAgent
  command: string
  args: string[]
  cwd: string
  timeout_seconds: number
  auto_approve: boolean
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

export type SettingsView = {
  ai_config: AIConfigView
  source_config: SourceConfig
  smtp_config?: SMTPConfigView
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
  }>
}>

export type SettingsUpdate = {
  ai_config?: AIConfigUpdate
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
}

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 15_000,
})

export async function fetchSettings(): Promise<SettingsView> {
  const res = await client.get<SettingsView>('/settings')
  return res.data
}

export async function updateSettings(payload: SettingsUpdate): Promise<void> {
  await client.put('/settings', payload)
}
