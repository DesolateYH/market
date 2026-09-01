import type { AssetQuote } from '@/types'
import { createClient } from './http'

const client = createClient(30_000)

/**
 * How many codes one /assets/quotes request will actually price. This is the
 * same number as `maxBatchQuoteCodes` in
 * backend/internal/application/quote_batch_service.go — the server drops the
 * tail past it into `skipped` — and the two have to be changed together.
 */
export const MAX_CODES_PER_QUOTE_REQUEST = 60

export async function getQuote(code: string, tushareToken = ''): Promise<AssetQuote> {
  const { data } = await client.get<AssetQuote>('/assets/quote', {
    params: { code, tushare_token: tushareToken },
  })
  return data
}

type QuotesResponse = {
  quotes: Record<string, AssetQuote>
  /** Attempted and did not arrive; asking again may work. */
  failed: string[]
  /** Never attempted, because the request was over the cap. Slicing below is
   * what keeps this empty, so there is nothing here for a caller to act on. */
  skipped: string[]
}

async function getQuoteSlice(codes: string[]): Promise<Record<string, AssetQuote>> {
  const { data } = await client.get<QuotesResponse>('/assets/quotes', {
    params: { codes: codes.join(',') },
  })
  return data.quotes ?? {}
}

/**
 * Resolve many quotes, in as few requests as the per-request cap allows; codes
 * that fail are simply absent. Sending the whole list in one request left the
 * tail past the cap unpriced, which on screen is indistinguishable from a
 * holding that has no market data at all.
 */
export async function getQuotes(codes: string[]): Promise<Record<string, AssetQuote>> {
  if (codes.length === 0) return {}
  const slices: string[][] = []
  for (let i = 0; i < codes.length; i += MAX_CODES_PER_QUOTE_REQUEST) {
    slices.push(codes.slice(i, i + MAX_CODES_PER_QUOTE_REQUEST))
  }
  // Concurrently rather than one after another: the server spends up to 20s per
  // request, so a 200-holding account run serially would still be fetching when
  // the caller's 60s auto-refresh comes round again.
  //
  // Promise.all — one bad slice fails the whole read. Keeping the slices that
  // worked would return a half-priced map that callers cannot report, since
  // they carry a single error flag for the map as a whole; those rows would
  // read as "no market data", which is the bug this exists to fix.
  const pages = await Promise.all(slices.map(getQuoteSlice))
  const merged: Record<string, AssetQuote> = {}
  for (const page of pages) Object.assign(merged, page)
  return merged
}
