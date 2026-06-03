import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 30_000,
})

export type PerfPoint = {
  t: string
  value: number
  cumulative_return_pct: number
  drawdown_pct: number
}

export type Performance = {
  points: PerfPoint[]
  cumulative_return_pct: number
  max_drawdown_pct: number
  start_value: number
  end_value: number
  count: number
}

export type PerfRange = '7d' | '30d' | '90d' | 'all'

export async function getPerformance(portfolioId: string, range: PerfRange = 'all'): Promise<Performance> {
  return (await client.get<Performance>(`/portfolios/${portfolioId}/performance`, { params: { range } })).data
}
