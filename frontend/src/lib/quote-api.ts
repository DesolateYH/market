import axios from 'axios'
import type { AssetQuote } from '@/types'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 30_000,
})

export async function getQuote(code: string, tushareToken = ''): Promise<AssetQuote> {
  const { data } = await client.get<AssetQuote>('/assets/quote', {
    params: { code, tushare_token: tushareToken },
  })
  return data
}
