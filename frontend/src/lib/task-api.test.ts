import { afterEach, describe, expect, it, vi } from 'vitest'
import { enqueuePortfolioAnalysis, fetchTasks, cancelTask } from './task-api'

afterEach(() => vi.unstubAllGlobals())

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    headers: new Headers({ 'content-type': 'application/json' }),
    json: async () => body,
  } as unknown as Response
}

describe('task-api', () => {
  it('enqueuePortfolioAnalysis posts and returns task_id', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ task_id: 'x1' }, 202))
    vi.stubGlobal('fetch', fetchMock)
    const id = await enqueuePortfolioAnalysis('p1', '组合分析 · A')
    expect(id).toBe('x1')
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/portfolios/p1/analyze/async',
      expect.objectContaining({ method: 'POST' }),
    )
  })

  it('fetchTasks returns the tasks array', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(jsonResponse({ tasks: [{ id: 'a' }] })))
    const tasks = await fetchTasks()
    expect(tasks).toHaveLength(1)
  })

  it('cancelTask posts to cancel endpoint', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({}, 204))
    vi.stubGlobal('fetch', fetchMock)
    await cancelTask('a')
    expect(fetchMock).toHaveBeenCalledWith('/api/tasks/a/cancel', expect.objectContaining({ method: 'POST' }))
  })
})
