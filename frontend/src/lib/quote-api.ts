import type { AssetQuote } from '@/types'
import { createClient } from './http'

const client = createClient(30_000)

export async function getQuote(code: string, tushareToken = ''): Promise<AssetQuote> {
  const { data } = await client.get<AssetQuote>('/assets/quote', {
    params: { code, tushare_token: tushareToken },
  })
  return data
}
