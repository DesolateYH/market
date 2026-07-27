import { describe, expect, it, vi, afterEach } from 'vitest'
import { renderHook, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { useQuotesByCode } from './use-quotes'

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
