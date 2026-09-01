import { useQuery } from '@tanstack/react-query'
import { getQuotes } from './quote-api'
import type { AssetQuote } from '../types'

/** The query key every quote consumer shares, so an invalidate reaches them. */
export const QUOTES_QUERY_KEY = 'quotes'

export type QuotesState = {
  byCode: Map<string, AssetQuote>
  /** A request is in flight and there is nothing to show yet. */
  isPending: boolean
  /** The batch request failed; callers may say so instead of showing a spinner. */
  isError: boolean
  /** A refresh is in flight over data already on screen. */
  isFetching: boolean
  /** Epoch ms of the last successful fetch; 0 when nothing has arrived yet. */
  dataUpdatedAt: number
  /** Re-issue the batch, so a failure can offer the user a way out. */
  refetch: () => void
}

/**
 * Best-effort live quotes for a set of codes, batched into as few requests as
 * the server's per-request cap allows (it shares a short-lived cache across
 * callers). Codes that fail are simply absent. The TuShare token stays
 * server-side.
 *
 * Returns the query state alongside the map: an empty map means three different
 * things — still loading, request failed, nothing could be priced — and a caller
 * that infers "loading" from the map being empty shows a spinner forever on the
 * other two.
 */
export function useQuotes(codes: string[]): QuotesState {
  const sorted = [...codes].sort()
  const enabled = sorted.length > 0
  const { data, isPending, isError, isFetching, dataUpdatedAt, refetch } = useQuery({
    queryKey: [QUOTES_QUERY_KEY, sorted.join(',')],
    queryFn: () => getQuotes(sorted),
    enabled,
    staleTime: 30_000,
    // Without this the page freezes at whatever the first request returned:
    // the client disables refetch-on-focus, so nothing else ever re-asks.
    refetchInterval: 60_000,
    retry: false,
  })
  return {
    byCode: new Map(Object.entries(data ?? {})),
    // A disabled query reports itself as pending; nothing is coming, so it isn't.
    isPending: enabled && isPending,
    isError,
    isFetching,
    dataUpdatedAt,
    refetch: () => void refetch(),
  }
}

/** The map alone, for callers that don't distinguish the states. */
export function useQuotesByCode(codes: string[]): Map<string, AssetQuote> {
  return useQuotes(codes).byCode
}
