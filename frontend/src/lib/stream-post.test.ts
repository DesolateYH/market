import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const notifyUnauthorized = vi.fn()
vi.mock('./http', () => ({
  notifyUnauthorized: () => notifyUnauthorized(),
  apiBaseURL: '/api',
}))
vi.mock('./auth-token', () => ({ getToken: () => 'tok' }))

import { streamPostJSON } from './stream-post'

function ndjsonResponse(chunks: string[], status = 200): Response {
  const encoder = new TextEncoder()
  const body = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(encoder.encode(chunk))
      controller.close()
    },
  })
  return new Response(body, { status, headers: { 'Content-Type': 'application/x-ndjson' } })
}

describe('streamPostJSON', () => {
  beforeEach(() => {
    notifyUnauthorized.mockReset()
  })
  afterEach(() => vi.unstubAllGlobals())

  it('reports each delta and resolves with the done result', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(ndjsonResponse([
      '{"type":"delta","text":"最危险的是"}\n',
      '{"type":"delta","text":"白酒指数。"}\n',
      '{"type":"done","result":{"answer":"最危险的是白酒指数。"}}\n',
    ])))

    const deltas: string[] = []
    const result = await streamPostJSON<{ answer: string }>('/portfolios/p1/ask', { question: 'x' }, {
      onDelta: (text) => deltas.push(text),
    })

    expect(deltas).toEqual(['最危险的是', '白酒指数。'])
    expect(result).toEqual({ answer: '最危险的是白酒指数。' })
  })

  /**
   * A proxy that buffers the whole response delivers every line at once, and a
   * turn with nothing to stream sends only `done`. Both must still produce the
   * result — this is the degradation path the whole `done`-carries-the-result
   * design exists to give us.
   */
  it('resolves from a done line with no deltas at all', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(ndjsonResponse([
      '{"type":"done","result":{"reply":"好了"}}\n',
    ])))

    const onDelta = vi.fn()
    const result = await streamPostJSON<{ reply: string }>('/assistant/turn', {}, { onDelta })

    expect(result).toEqual({ reply: '好了' })
    expect(onDelta).not.toHaveBeenCalled()
  })

  /** A server deployed without streaming still answers plain JSON. */
  it('parses a plain JSON response', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      new Response('{"answer":"整段答案"}', { status: 200, headers: { 'Content-Type': 'application/json' } }),
    ))

    const result = await streamPostJSON<{ answer: string }>('/portfolios/p1/ask', {}, {})
    expect(result).toEqual({ answer: '整段答案' })
  })

  it('rejects with the server message from an in-band error line', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(ndjsonResponse([
      '{"type":"delta","text":"已经写了一半"}\n',
      '{"type":"error","code":"INTERNAL_ERROR","message":"回答中断了，请重试"}\n',
    ])))

    await expect(streamPostJSON('/portfolios/p1/ask', {}, {})).rejects.toThrow('回答中断了，请重试')
  })

  // A stream that ends without done and without error is a dropped connection,
  // not a success with an undefined answer.
  it('rejects when the stream ends without a done line', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(ndjsonResponse([
      '{"type":"delta","text":"一半"}\n',
    ])))

    await expect(streamPostJSON('/portfolios/p1/ask', {}, {})).rejects.toThrow()
  })

  it('rejects with the error body on a non-2xx response', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      new Response('{"code":"NOT_FOUND","message":"组合不存在"}', {
        status: 404,
        headers: { 'Content-Type': 'application/json' },
      }),
    ))

    await expect(streamPostJSON('/portfolios/p1/ask', {}, {})).rejects.toThrow('组合不存在')
  })

  it('notifies the session handler on 401', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      new Response('{"message":"未登录"}', { status: 401, headers: { 'Content-Type': 'application/json' } }),
    ))

    await expect(streamPostJSON('/portfolios/p1/ask', {}, {})).rejects.toThrow()
    expect(notifyUnauthorized).toHaveBeenCalled()
  })

  it('sends the bearer token and the abort signal through', async () => {
    const fetchMock = vi.fn().mockResolvedValue(ndjsonResponse(['{"type":"done","result":{}}\n']))
    vi.stubGlobal('fetch', fetchMock)
    const controller = new AbortController()

    await streamPostJSON('/portfolios/p1/ask', { question: 'x' }, { signal: controller.signal })

    const [url, init] = fetchMock.mock.calls[0]
    expect(url).toBe('/api/portfolios/p1/ask')
    expect((init.headers as Record<string, string>).Authorization).toBe('Bearer tok')
    expect(init.signal).toBe(controller.signal)
    expect(init.body).toBe(JSON.stringify({ question: 'x' }))
  })
})
