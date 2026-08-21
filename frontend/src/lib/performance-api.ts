import { createClient } from './http'

const client = createClient(30_000)

export type PerfPoint = {
  t: string
  value: number
  cumulative_return_pct: number
  drawdown_pct: number
}

export type BenchPoint = {
  t: string
  /** null where the index history does not reach that observation. */
  return_pct: number | null
}

export type BenchmarkSeries = {
  code: string
  name: string
  points: BenchPoint[]
  cumulative_return_pct: number
  excess_return_pct: number
}

export type MonthlyReturn = {
  /** Shanghai calendar month, "2026-03". */
  month: string
  return_pct: number
}

export type Performance = {
  points: PerfPoint[]
  monthly_returns?: MonthlyReturn[]
  cumulative_return_pct: number
  max_drawdown_pct: number
  start_value: number
  end_value: number
  count: number
  /** 'daily' = one point per trading day; 'analysis' = one point per completed analysis. */
  source?: 'daily' | 'analysis'
  /**
   * The chained return restated as a yearly rate. Absent over a window too short
   * to annualize — the note says why. Never 0 in that case.
   */
  annualized_return_pct?: number
  annualized_return_note?: string
  /**
   * Standard deviation of the per-period returns, scaled to a year. Only for the
   * daily curve: analysis runs are spaced by when someone clicked, which carries
   * no annualization factor.
   */
  annualized_volatility_pct?: number
  volatility_note?: string
  benchmark?: BenchmarkSeries
  benchmark_error?: string
  /**
   * Periods the engine is known to attribute wrongly — implied shares moved a long
   * way while the position's value did not, which is what a split looks like from
   * here. Reported rather than corrected, so the page has to say so next to the
   * return it undermines.
   */
  suspect_splits?: SuspectSplit[]
}

export type SuspectSplit = {
  date: string
  code: string
  name?: string
  /** Shares after ÷ before: 2 for a 2:1 split, 0.1 for a 1:10 consolidation. */
  ratio: number
  note: string
}

export type Benchmark = { code: string; name: string }

export type PerfRange = '7d' | '30d' | '90d' | 'all'

export async function getPerformance(
  portfolioId: string,
  range: PerfRange = 'all',
  benchmark = '',
): Promise<Performance> {
  return (
    await client.get<Performance>(`/portfolios/${portfolioId}/performance`, {
      params: benchmark ? { range, benchmark } : { range },
    })
  ).data
}

/**
 * Records (or corrects) today's value point now. The background sweep only ticks
 * hourly, so after editing holdings the curve lags the book until then.
 */
export async function recordSnapshot(portfolioId: string): Promise<{ trade_date: string; total_value: number }> {
  return (await client.post<{ trade_date: string; total_value: number }>(`/portfolios/${portfolioId}/snapshot`)).data
}

/**
 * Direct browser download URL for the whole series as CSV. An <a> cannot set
 * request headers, so the token rides the query string like the other exports.
 */
export function performanceExportUrl(portfolioId: string, range: PerfRange = 'all', benchmark = ''): string {
  const base = import.meta.env.VITE_API_BASE_URL ?? '/api'
  const params = new URLSearchParams({ range })
  if (benchmark) params.set('benchmark', benchmark)
  return `${base}/portfolios/${portfolioId}/performance/export?${params}`
}

export async function listBenchmarks(): Promise<Benchmark[]> {
  return (await client.get<{ benchmarks: Benchmark[] }>('/benchmarks')).data.benchmarks ?? []
}
