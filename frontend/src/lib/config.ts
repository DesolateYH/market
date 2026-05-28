import type { AIConfig } from '../types'

const STORAGE_KEY = 'ai_fund_config'

export const DEFAULT_AI_CONFIG: AIConfig = {
  base_url: 'https://api.openai.com/v1',
  api_key: '',
  model_name: 'gpt-4o',
  tushare_token: '',
}

type LoadSavedConfigResult = {
  config: AIConfig
  hasSavedConfig: boolean
}

export function loadSavedConfig(storage: Storage): LoadSavedConfigResult {
  const savedConfig = storage.getItem(STORAGE_KEY)
  if (!savedConfig) {
    return { config: DEFAULT_AI_CONFIG, hasSavedConfig: false }
  }

  try {
    return {
      config: { ...DEFAULT_AI_CONFIG, ...JSON.parse(savedConfig) },
      hasSavedConfig: true,
    }
  } catch {
    return { config: DEFAULT_AI_CONFIG, hasSavedConfig: false }
  }
}

export function saveConfig(storage: Storage, config: AIConfig) {
  storage.setItem(STORAGE_KEY, JSON.stringify(config))
}
