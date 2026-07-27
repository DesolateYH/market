import { useMemo } from 'react'
import { Link } from 'react-router-dom'
import { useQueries, useQuery } from '@tanstack/react-query'
import type { UseQueryResult } from '@tanstack/react-query'
import { Briefcase, Plus } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { EmptyState, ErrorState } from '@/components/states'
import { Delta } from '@/components/Delta'
import { listPortfolios, type RiskProfile } from '@/lib/portfolio-api'
import { getQuote } from '@/lib/quote-api'
import { bookDayPnL } from '@/lib/day-pnl'
import type { AssetQuote } from '@/types'

const RISK_LABELS: Record<RiskProfile, string> = {
  conservative: '保守',
  balanced: '平衡',
  aggressive: '进取',
}

export function PortfoliosPage() {
  const { data, isLoading, isError, refetch } = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })

  // One live quote per distinct code across all portfolios (best-effort, no
  // retry) so each card can show an estimated day P&L.
  const codes = useMemo(
    () => Array.from(new Set((data ?? []).flatMap((p) => p.holdings.map((h) => h.code)))),
    [data],
  )
  const quoteQueries = useQueries({
    queries: codes.map((code) => ({
      queryKey: ['quote', code, ''],
      queryFn: () => getQuote(code, ''),
      staleTime: 30_000,
      retry: false,
    })),
  })
  const quoteByCode = new Map<string, AssetQuote>()
  codes.forEach((code, i) => {
    const q = quoteQueries[i] as UseQueryResult<AssetQuote>
    if (q.data) quoteByCode.set(code, q.data)
  })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-foreground">组合</h1>
        <Button asChild>
          <Link to="/portfolios/new">
            <Plus className="h-4 w-4" /> 新建组合
          </Link>
        </Button>
      </div>

      {isLoading && <Skeleton className="h-32 w-full" />}
      {isError && <ErrorState onRetry={() => refetch()} />}

      {data && data.length === 0 && (
        <EmptyState icon={<Briefcase className="h-8 w-8" />} title="还没有组合。点击「新建组合」开始。" />
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
        {data?.map((p) => {
          const dayPnL = bookDayPnL(p.holdings, quoteByCode)
          return (
          <Link key={p.id} to={`/portfolios/${p.id}`}>
            <Card className="transition-colors hover:border-border">
              <CardHeader className="flex-row items-center justify-between gap-2">
                <CardTitle>{p.name}</CardTitle>
                {RISK_LABELS[p.risk_profile] ? (
                  <span className="shrink-0 rounded-full border border-border bg-muted px-2 py-0.5 text-xs text-muted-foreground">
                    {RISK_LABELS[p.risk_profile]}
                  </span>
                ) : null}
              </CardHeader>
              <CardContent>
                <p className="text-sm text-muted-foreground">{p.description || '无描述'}</p>
                <p className="mt-2 text-xs text-muted-foreground">
                  {p.holdings_count} 个持仓 · 持仓 ¥{p.invested_amount.toLocaleString()} · 现金 ¥{p.cash_amount.toLocaleString()}
                </p>
                {dayPnL != null ? (
                  <p className="mt-1 flex items-center gap-1 text-xs text-muted-foreground">
                    今日 <Delta value={dayPnL} digits={0} />
                  </p>
                ) : null}
              </CardContent>
            </Card>
          </Link>
          )
        })}
      </div>
    </div>
  )
}
