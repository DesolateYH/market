import axios from 'axios'
import type { SourceConfig } from '@/types'

export type AIConfigView = {
  base_url: string
  api_key: string
  api_key_set: boolean
  model_name: string
  tushare_token: string
  tushare_token_set: boolean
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
  base_url: string
  api_key: string
  model_name: string
  tushare_token: string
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
