import { describe, expect, it, vi } from 'vitest'
import axios from 'axios'

import { analyzePortfolio } from './api'
import type { AnalyzeRequest } from '../types'

vi.mock('axios', () => ({
  default: {
    create: vi.fn(() => ({
      post: vi.fn(async (_url: string, body: AnalyzeRequest) => ({ data: body })),
    })),
    isAxiosError: vi.fn(() => false),
  },
}))

describe('analyzePortfolio', () => {
  it('posts source configuration with the analyze request', async () => {
    const request: AnalyzeRequest = {
      holdings: [{ code: 'AAPL', amount: 1000 }],
      ai_config: {
        base_url: 'https://api.openai.com/v1',
        api_key: 'key',
        model_name: 'gpt-4o',
        tushare_token: '',
      },
      source_config: {
        market_quotes_enabled: true,
        information_sources: [
          {
            id: 'openai-web-search',
            name: 'OpenAI Web Search',
            type: 'openai_web_search',
            enabled: true,
            query: 'latest AAPL news',
            priority: 20,
            max_items: 5,
            timeout_seconds: 15,
          },
        ],
      },
    }

    const result = await analyzePortfolio(request)

    expect(result).toEqual(request)
    expect(axios.create).toHaveBeenCalled()
  })
})
