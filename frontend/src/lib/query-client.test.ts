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
