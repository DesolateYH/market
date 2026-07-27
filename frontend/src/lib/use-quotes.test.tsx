import { describe, expect, it, vi, afterEach } from 'vitest'
import { renderHook, waitFor, cleanup } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { useQuotesByCode } from './use-quotes'

vi.mock('./quote-api', () => ({ getQuote: vi.fn() }))
import { getQuote } from './quote-api'

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return <QueryClientProvider client={qc}>{children}</QueryClientProvider>
}

describe('useQuotesByCode', () => {
  afterEach(() => {
    cleanup()
    vi.clearAllMocks()
  })

  it('maps each resolved quote by its code', async () => {
    vi.mocked(getQuote).mockImplementation(async (code: string) => ({ code, name: code }) as never)
    const { result } = renderHook(() => useQuotesByCode(['AAPL', '600519']), { wrapper })
    await waitFor(() => expect(result.current.size).toBe(2))
    expect(result.current.get('AAPL')?.code).toBe('AAPL')
  })

  it('omits codes whose quote failed instead of surfacing an error', async () => {
    vi.mocked(getQuote).mockImplementation(async (code: string) => {
      if (code === 'BAD') throw new Error('no quote')
      return { code, name: code } as never
    })
    const { result } = renderHook(() => useQuotesByCode(['AAPL', 'BAD']), { wrapper })
    await waitFor(() => expect(result.current.size).toBe(1))
    expect(result.current.has('BAD')).toBe(false)
  })

  it('fetches nothing for an empty code list', () => {
    const { result } = renderHook(() => useQuotesByCode([]), { wrapper })
    expect(result.current.size).toBe(0)
    expect(getQuote).not.toHaveBeenCalled()
  })
})
