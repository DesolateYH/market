import type { AssetQuote } from '@/types'
import { createClient } from './http'

const client = createClient(30_000)

export async function getQuote(code: string, tushareToken = ''): Promise<AssetQuote> {
  const { data } = await client.get<AssetQuote>('/assets/quote', {
    params: { code, tushare_token: tushareToken },
  })
  return data
}

/** Resolve many quotes in one request; codes that fail are simply absent. */
export async function getQuotes(codes: string[]): Promise<Record<string, AssetQuote>> {
  if (codes.length === 0) return {}
  const { data } = await client.get<{ quotes: Record<string, AssetQuote>; failed: string[] }>('/assets/quotes', {
    params: { codes: codes.join(',') },
  })
  return data.quotes ?? {}
}
