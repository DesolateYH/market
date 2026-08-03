import { describe, expect, it, vi, afterEach } from 'vitest'
import { renderHook, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { useQuotes, useQuotesByCode } from './use-quotes'

vi.mock('./quote-api', () => ({ getQuotes: vi.fn() }))
import { getQuotes } from './quote-api'

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return <QueryClientProvider client={qc}>{children}</QueryClientProvider>
}

describe('useQuotesByCode', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('resolves every code in a single request', async () => {
    vi.mocked(getQuotes).mockResolvedValue({
      AAPL: { code: 'AAPL', name: 'Apple' },
      '600519': { code: '600519', name: '茅台' },
    } as never)
    const { result } = renderHook(() => useQuotesByCode(['AAPL', '600519']), { wrapper })
    await waitFor(() => expect(result.current.size).toBe(2))
    expect(result.current.get('AAPL')?.name).toBe('Apple')
    expect(getQuotes).toHaveBeenCalledTimes(1)
  })

  it('omits codes the server could not price', async () => {
    vi.mocked(getQuotes).mockResolvedValue({ AAPL: { code: 'AAPL', name: 'Apple' } } as never)
    const { result } = renderHook(() => useQuotesByCode(['AAPL', 'BAD']), { wrapper })
    await waitFor(() => expect(result.current.size).toBe(1))
    expect(result.current.has('BAD')).toBe(false)
  })

  it('keeps one cache entry regardless of code order', async () => {
    vi.mocked(getQuotes).mockResolvedValue({ A: { code: 'A' }, B: { code: 'B' } } as never)
    const { result, rerender } = renderHook(({ codes }) => useQuotesByCode(codes), {
      wrapper,
      initialProps: { codes: ['B', 'A'] },
    })
    await waitFor(() => expect(result.current.size).toBe(2))
    rerender({ codes: ['A', 'B'] })
    await waitFor(() => expect(result.current.size).toBe(2))
    expect(getQuotes).toHaveBeenCalledTimes(1)
  })

  it('asks for nothing when there are no codes', () => {
    const { result } = renderHook(() => useQuotesByCode([]), { wrapper })
    expect(result.current.size).toBe(0)
    expect(getQuotes).not.toHaveBeenCalled()
  })

  it('degrades to an empty map when the request fails', async () => {
    vi.mocked(getQuotes).mockRejectedValue(new Error('boom'))
    const { result } = renderHook(() => useQuotesByCode(['AAPL']), { wrapper })
    await waitFor(() => expect(getQuotes).toHaveBeenCalled())
    expect(result.current.size).toBe(0)
  })
})

describe('useQuotes states', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('reports pending and error separately from "no quotes"', async () => {
    // An empty map means three different things — loading, failed, nothing
    // priced — and callers that infer "loading" from map size show 加载中…
    // forever when a request fails or prices nothing.
    vi.mocked(getQuotes).mockRejectedValue(new Error('upstream down'))
    const { result } = renderHook(() => useQuotes(['AAPL']), { wrapper })
    await waitFor(() => expect(result.current.isError).toBe(true))
    expect(result.current.isPending).toBe(false)
    expect(result.current.byCode.size).toBe(0)
  })

  it('is neither pending nor errored when the server priced nothing', async () => {
    vi.mocked(getQuotes).mockResolvedValue({} as never)
    const { result } = renderHook(() => useQuotes(['600519']), { wrapper })
    await waitFor(() => expect(result.current.isPending).toBe(false))
    expect(result.current.isError).toBe(false)
    expect(result.current.byCode.size).toBe(0)
  })

  it('is not pending when there is nothing to ask for', () => {
    const { result } = renderHook(() => useQuotes([]), { wrapper })
    expect(result.current.isPending).toBe(false)
    expect(getQuotes).not.toHaveBeenCalled()
  })
})

describe('useQuotes freshness', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
    vi.useRealTimers()
  })

  it('exposes when the data was last updated and whether a refresh is in flight', async () => {
    vi.mocked(getQuotes).mockResolvedValue({ AAPL: { code: 'AAPL' } } as never)
    const { result } = renderHook(() => useQuotes(['AAPL']), { wrapper })
    await waitFor(() => expect(result.current.byCode.size).toBe(1))
    expect(result.current.dataUpdatedAt).toBeGreaterThan(0)
    expect(result.current.isFetching).toBe(false)
  })

  it('refetches on its own so an open page does not freeze at the first price', async () => {
    vi.useFakeTimers()
    vi.mocked(getQuotes).mockResolvedValue({ AAPL: { code: 'AAPL' } } as never)
    renderHook(() => useQuotes(['AAPL']), { wrapper })
    await vi.advanceTimersByTimeAsync(0)
    expect(getQuotes).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(61_000)
    expect(getQuotes).toHaveBeenCalledTimes(2)
  })
})
