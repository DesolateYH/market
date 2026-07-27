import { useQuery } from '@tanstack/react-query'
import { getQuotes } from './quote-api'
import type { AssetQuote } from '../types'

/**
 * Best-effort live quotes for a set of codes, keyed by code, resolved in one
 * batched request (the server shares a short-lived cache across callers).
 * Codes that fail are simply absent: every caller degrades to "no day change"
 * rather than an error state. The TuShare token stays server-side.
 */
export function useQuotesByCode(codes: string[]): Map<string, AssetQuote> {
  const sorted = [...codes].sort()
  const { data } = useQuery({
    queryKey: ['quotes', sorted.join(',')],
    queryFn: () => getQuotes(sorted),
    enabled: sorted.length > 0,
    staleTime: 30_000,
    retry: false,
  })
  return new Map(Object.entries(data ?? {}))
}
