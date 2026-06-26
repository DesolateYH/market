import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('settings-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => {
    vi.clearAllMocks()
  })

  it('GET /settings returns the parsed view', async () => {
    mockedAxios.get.mockResolvedValueOnce({
      data: {
        ai_config: { base_url: 'x', api_key: '', api_key_set: true, model_name: 'm', tushare_token: '', tushare_token_set: false },
        source_config: { market_quotes_enabled: true, information_sources: [] },
      },
    })
    const { fetchSettings } = await import('./settings-api')
    const result = await fetchSettings()
    expect(result.ai_config.api_key_set).toBe(true)
    expect(result.source_config.market_quotes_enabled).toBe(true)
  })

  it('PUT /settings sends partial ai_config', async () => {
    mockedAxios.put.mockResolvedValueOnce({})
    const { updateSettings } = await import('./settings-api')
    await updateSettings({ ai_config: { base_url: 'b', api_key: 'k' } })
    expect(mockedAxios.put).toHaveBeenCalledWith('/settings', { ai_config: { base_url: 'b', api_key: 'k' } })
  })

  it('PUT /settings sends partial ocr_config', async () => {
    mockedAxios.put.mockResolvedValueOnce({})
    const { updateSettings } = await import('./settings-api')
    await updateSettings({
      ocr_config: { provider: 'tencent_cloud', secret_id: 'sid', secret_key: 'skey', region: 'ap-guangzhou' },
    })
    expect(mockedAxios.put).toHaveBeenCalledWith('/settings', {
      ocr_config: { provider: 'tencent_cloud', secret_id: 'sid', secret_key: 'skey', region: 'ap-guangzhou' },
    })
  })

  it('treats ACP presets as configured without API key', async () => {
    const { isAIConfigReady } = await import('./settings-api')
    expect(isAIConfigReady({
      provider: 'acp',
      base_url: '',
      api_key: '',
      api_key_set: false,
      model_name: '',
      tushare_token: '',
      tushare_token_set: false,
      acp_config: {
        agent: 'codex_cli',
        command: '',
        args: [],
        cwd: '',
        timeout_seconds: 120,
        auto_approve: false,
        model: '',
        thought_level: '',
      },
    })).toBe(true)
  })

  it('requires API key for OpenAI-compatible provider', async () => {
    const { isAIConfigReady } = await import('./settings-api')
    expect(isAIConfigReady({
      provider: 'openai_compatible',
      base_url: 'https://api.openai.com/v1',
      api_key: '',
      api_key_set: false,
      model_name: 'gpt-4o-mini',
      tushare_token: '',
      tushare_token_set: false,
      acp_config: {
        agent: '',
        command: '',
        args: [],
        cwd: '',
        timeout_seconds: 120,
        auto_approve: false,
        model: '',
        thought_level: '',
      },
    })).toBe(false)
  })
})
