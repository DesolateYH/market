import { useQueries } from '@tanstack/react-query'
import type { UseQueryResult } from '@tanstack/react-query'
import { getQuote } from './quote-api'
import type { AssetQuote } from '../types'

/**
 * Best-effort live quotes for a set of codes, keyed by code. Failures are
 * simply absent from the map (no retry): every caller degrades to "no day
 * change" rather than an error state. The TuShare token stays server-side.
 */
export function useQuotesByCode(codes: string[]): Map<string, AssetQuote> {
  const queries = useQueries({
    queries: codes.map((code) => ({
      queryKey: ['quote', code, ''],
      queryFn: () => getQuote(code, ''),
      staleTime: 30_000,
      retry: false,
    })),
  })
  const byCode = new Map<string, AssetQuote>()
  codes.forEach((code, i) => {
    const q = queries[i] as UseQueryResult<AssetQuote>
    if (q.data) byCode.set(code, q.data)
  })
  return byCode
}
