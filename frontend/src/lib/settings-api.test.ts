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
})
