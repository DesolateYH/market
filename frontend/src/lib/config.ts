import type { AIConfig, SourceConfig } from '../types'

const STORAGE_KEY = 'ai_fund_config'
const SOURCE_STORAGE_KEY = 'ai_fund_source_config'

export const DEFAULT_AI_CONFIG: AIConfig = {
  base_url: 'https://api.openai.com/v1',
  api_key: '',
  model_name: 'gpt-4o',
  tushare_token: '',
}

export const DEFAULT_SOURCE_CONFIG: SourceConfig = {
  market_quotes_enabled: true,
  information_sources: [
    {
      id: 'macro-news',
      name: '宏观新闻',
      type: 'web_url',
      enabled: false,
      url: 'https://www.reuters.com/markets/',
      priority: 10,
      max_items: 3,
      timeout_seconds: 8,
    },
    {
      id: 'openai-web-search',
      name: 'OpenAI Web Search',
      type: 'openai_web_search',
      enabled: false,
      query: 'latest market news for portfolio holdings',
      priority: 20,
      max_items: 5,
      timeout_seconds: 15,
    },
  ],
}

type LoadSavedConfigResult = {
  config: AIConfig
  sourceConfig: SourceConfig
  hasSavedConfig: boolean
}

export function loadSavedConfig(storage: Storage): LoadSavedConfigResult {
  const savedConfig = storage.getItem(STORAGE_KEY)
  const savedSourceConfig = storage.getItem(SOURCE_STORAGE_KEY)
  const sourceConfig = parseSourceConfig(savedSourceConfig)
  if (!savedConfig) {
    return { config: DEFAULT_AI_CONFIG, sourceConfig, hasSavedConfig: false }
  }

  try {
    return {
      config: { ...DEFAULT_AI_CONFIG, ...JSON.parse(savedConfig) },
      sourceConfig,
      hasSavedConfig: true,
    }
  } catch {
    return { config: DEFAULT_AI_CONFIG, sourceConfig, hasSavedConfig: false }
  }
}

export function saveConfig(storage: Storage, config: AIConfig, sourceConfig?: SourceConfig) {
  storage.setItem(STORAGE_KEY, JSON.stringify(config))
  if (sourceConfig) {
    storage.setItem(SOURCE_STORAGE_KEY, JSON.stringify(sourceConfig))
  }
}

function parseSourceConfig(savedSourceConfig: string | null): SourceConfig {
  if (!savedSourceConfig) {
    return DEFAULT_SOURCE_CONFIG
  }
  try {
    return { ...DEFAULT_SOURCE_CONFIG, ...JSON.parse(savedSourceConfig) }
  } catch {
    return DEFAULT_SOURCE_CONFIG
  }
}
