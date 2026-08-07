import { describe, expect, it, vi, beforeEach } from 'vitest'

vi.mock('sonner', () => ({ toast: { error: vi.fn() } }))
import { toast } from 'sonner'
import { queryClient } from './query-client'

type MutationLike = { options: { onError?: unknown } }

function fireMutationError(mutation: MutationLike) {
  const onError = queryClient.getMutationCache().config.onError
  onError?.(new Error('接口炸了'), undefined, undefined, mutation as never, {} as never)
}

describe('global error toasts', () => {
  beforeEach(() => vi.clearAllMocks())

  it('reports a failed mutation that has no handler of its own', () => {
    fireMutationError({ options: {} })
    expect(vi.mocked(toast.error)).toHaveBeenCalledWith('接口炸了')
  })

  it('stays quiet when the mutation already shows its own message', () => {
    // Otherwise every handled failure produces two identical toasts.
    fireMutationError({ options: { onError: () => {} } })
    expect(vi.mocked(toast.error)).not.toHaveBeenCalled()
  })

  it('falls back to a generic message for a non-error rejection', () => {
    const onError = queryClient.getMutationCache().config.onError
    onError?.('just a string' as never, undefined, undefined, { options: {} } as never, {} as never)
    expect(vi.mocked(toast.error)).toHaveBeenCalledWith('操作失败，请重试')
  })
})

// Shaped like the axios error the interceptors reject with, which is what
// getApiErrorMessage branches on.
function axiosError(status: number, body?: { message?: string }) {
  return {
    isAxiosError: true,
    message: `Request failed with status code ${status}`,
    config: { url: '/portfolios' },
    response: { status, data: body ?? {} },
  }
}

function fireQueryError(error: unknown, queryKey: unknown[] = ['portfolios']) {
  const onError = queryClient.getQueryCache().config.onError
  onError?.(error as never, { queryKey } as never)
}

describe('global query error toasts', () => {
  beforeEach(() => vi.clearAllMocks())

  // The whole UI is Chinese and the server writes its failures for this
  // audience; axios's error.message is always an English transport string.
  it('prefers the server message over axios English', () => {
    fireQueryError(axiosError(409, { message: '该组合仍被一个定时任务引用' }))
    expect(vi.mocked(toast.error)).toHaveBeenCalledWith('该组合仍被一个定时任务引用', expect.anything())
  })

  it('translates a bare status into Chinese rather than showing the axios string', () => {
    fireQueryError(axiosError(500))
    expect(vi.mocked(toast.error)).toHaveBeenCalledWith('服务器出错了（500），请稍后重试', expect.anything())
  })

  // A 5s-polling page produced one toast per tick, and a whole-backend outage
  // produced one per query on the same screen — the same fact, repeated.
  it('gives identical messages one shared toast id so they collapse', () => {
    fireQueryError(axiosError(500), ['report-runs'])
    fireQueryError(axiosError(500), ['report-runs'])
    fireQueryError(axiosError(500), ['dashboard'])
    const ids = vi.mocked(toast.error).mock.calls.map((c) => (c[1] as { id?: string } | undefined)?.id)
    expect(ids).toHaveLength(3)
    expect(new Set(ids).size).toBe(1)
    expect(ids[0]).toBeTruthy()
  })

  it('keeps different failures on separate toasts', () => {
    fireQueryError(axiosError(500))
    fireQueryError(axiosError(404))
    const ids = vi.mocked(toast.error).mock.calls.map((c) => (c[1] as { id?: string } | undefined)?.id)
    expect(new Set(ids).size).toBe(2)
  })

  // The interceptor has already cleared the session and started the redirect,
  // so this toast lands on the login page saying "请求失败（401）".
  it('stays quiet when the session expired', () => {
    fireQueryError(axiosError(401))
    expect(vi.mocked(toast.error)).not.toHaveBeenCalled()
  })
})


/**
 * The dashboard overview is a digest of eight resources — portfolios, holdings,
 * the trade ledger, notifications, alert rules and events, schedules, report
 * runs. Almost none of the mutations that change them invalidated it, and with
 * staleTime at 30s that is a real window: record a trade, click 仪表盘, and
 * 已实现盈亏 is the total from before it. Pinned centrally because the list only
 * grows, and the next addition would be forgotten at each call site the same way.
 */
describe('dashboard freshness', () => {
  beforeEach(() => vi.clearAllMocks())

  function fireMutationSuccess() {
    const onSuccess = queryClient.getMutationCache().config.onSuccess
    onSuccess?.('ok' as never, undefined, undefined, { options: {} } as never, {} as never)
  }

  it('invalidates the overview after any successful mutation', () => {
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries').mockImplementation(async () => {})
    fireMutationSuccess()
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['dashboard'] })
    invalidate.mockRestore()
  })

  // A failed mutation changed nothing, so refetching would be pure noise on a
  // page already showing the error.
  it('leaves it alone when the mutation failed', () => {
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries').mockImplementation(async () => {})
    const onError = queryClient.getMutationCache().config.onError
    onError?.(new Error('boom'), undefined, undefined, { options: {} } as never, {} as never)
    expect(invalidate).not.toHaveBeenCalled()
    invalidate.mockRestore()
  })
})
