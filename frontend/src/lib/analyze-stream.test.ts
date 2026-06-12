import { afterEach, describe, expect, it, vi } from 'vitest'

import { analyzePortfolioByIdStream, analyzePortfolioStream } from './analyze-stream'
import type { AnalysisProgress, AnalyzeRequest } from '../types'

const request: AnalyzeRequest = {
  holdings: [{ code: 'AAPL', amount: 1000 }],
  ai_config: { base_url: 'https://x', api_key: 'k', model_name: 'm', tushare_token: '' },
  source_config: { market_quotes_enabled: true, information_sources: [] },
}

function sseResponse(frames: string[]): Response {
  const encoder = new TextEncoder()
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const frame of frames) controller.enqueue(encoder.encode(frame))
      controller.close()
    },
  })
  return {
    ok: true,
    status: 200,
    headers: new Headers({ 'content-type': 'text/event-stream; charset=utf-8' }),
    body: stream,
  } as unknown as Response
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('analyzePortfolioStream', () => {
  it('reports progress events and resolves with the result', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        sseResponse([
          'event: progress\ndata: {"stage":"quotes","message":"获取行情 AAPL (1/2)","current":1,"total":2}\n\n',
          'event: progress\ndata: {"stage":"ai","message":"AI 生成分析报告"}\n\n',
          'event: result\ndata: {"report":"# 报告"}\n\n',
        ]),
      ),
    )

    const events: AnalysisProgress[] = []
    const result = await analyzePortfolioStream(request, (p) => events.push(p))

    expect(result.report).toBe('# 报告')
    expect(events).toHaveLength(2)
    expect(events[0]).toMatchObject({ stage: 'quotes', current: 1, total: 2 })
    expect(events[1].stage).toBe('ai')
  })

  it('handles frames split across chunks', async () => {
    const full = 'event: progress\ndata: {"stage":"ai","message":"x"}\n\nevent: result\ndata: {"report":"r"}\n\n'
    vi.stubGlobal('fetch', vi.fn(async () => sseResponse([full.slice(0, 25), full.slice(25)])))

    const events: AnalysisProgress[] = []
    const result = await analyzePortfolioStream(request, (p) => events.push(p))

    expect(result.report).toBe('r')
    expect(events).toHaveLength(1)
  })

  it('rejects when the stream emits an error event', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        sseResponse(['event: error\ndata: {"code":"UPSTREAM_ERROR","message":"openai down"}\n\n']),
      ),
    )

    await expect(analyzePortfolioStream(request)).rejects.toThrow('openai down')
  })

  it('rejects when the stream ends without a result', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => sseResponse(['event: progress\ndata: {"stage":"quotes","message":"x"}\n\n'])),
    )

    await expect(analyzePortfolioStream(request)).rejects.toThrow('分析连接中断')
  })

  it('rejects with the API message on a non-stream error response', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({
        ok: false,
        status: 400,
        headers: new Headers({ 'content-type': 'application/json' }),
        json: async () => ({ code: 'VALIDATION_ERROR', message: 'holdings are required' }),
      })),
    )

    await expect(analyzePortfolioStream(request)).rejects.toThrow('holdings are required')
  })
})

describe('analyzePortfolioByIdStream', () => {
  it('resolves with the run id', async () => {
    const fetchMock = vi.fn(async () =>
      sseResponse([
        'event: progress\ndata: {"stage":"quotes","message":"x","current":1,"total":1}\n\n',
        'event: result\ndata: {"run_id":"run-9"}\n\n',
      ]),
    )
    vi.stubGlobal('fetch', fetchMock)

    const result = await analyzePortfolioByIdStream('p1', () => {})

    expect(result.run_id).toBe('run-9')
    expect(fetchMock).toHaveBeenCalledWith('/api/portfolios/p1/analyze/stream', expect.objectContaining({ method: 'POST' }))
  })
})
