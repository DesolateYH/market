import { Link, useParams, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Area, AreaChart, CartesianGrid, Legend, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Select } from '@/components/ui/select'
import { ToggleButton } from '@/components/ui/toggle'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ErrorState, PageHeader } from '@/components/states'
import { Delta } from '@/components/Delta'
import { chartAxisProps, chartGridStroke, chartTooltipProps } from '@/lib/chart-theme'
import { getPerformance, listBenchmarks, performanceExportUrl, recordSnapshot, type PerfRange } from '@/lib/performance-api'
import { getApiErrorMessage } from '@/lib/api'
import { formatMoney } from '@/lib/format-number'
import { openDownload } from '@/lib/auth-token'

const RANGES: { label: string; value: PerfRange }[] = [
  { label: '7天', value: '7d' },
  { label: '30天', value: '30d' },
  { label: '90天', value: '90d' },
  { label: '全部', value: 'all' },
]

// The backend already resolved the Shanghai calendar month, so this only
// reformats the key — parsing it as a Date would re-apply the browser's zone.
function formatMonth(key: string): string {
  const [year, month] = key.split('-')
  return month ? `${year}年${Number(month)}月` : key
}

// A share split or an ex-dividend changes the price without touching the money,
// and the TWR engine reads that as a loss (README "已知局限（拆分/除权）",
// pinned by TestPerformanceMisreadsAShareSplitAsALoss). No corporate-action
// data is available to fix it, so at least flag the cliff: a real one-day loss
// this deep is rare enough that a false positive costs the user one check.
const SPLIT_SUSPECT_DROP_PCT = 35

function findSplitSuspect(points: { t: string; cumulative_return_pct: number }[]) {
  let worst: { date: string; drop: number } | null = null
  for (let i = 1; i < points.length; i += 1) {
    const drop = points[i - 1].cumulative_return_pct - points[i].cumulative_return_pct
    if (drop >= SPLIT_SUSPECT_DROP_PCT && (!worst || drop > worst.drop)) {
      worst = { date: new Date(points[i].t).toLocaleDateString(), drop }
    }
  }
  return worst
}

export function PerformancePage() {
  const { id } = useParams()
  const [params, setParams] = useSearchParams()
  const rangeParam = params.get('range')
  const range: PerfRange = RANGES.some((r) => r.value === rangeParam) ? (rangeParam as PerfRange) : 'all'
  const benchmark = params.get('benchmark') ?? ''
  // Both selections live in the URL, so a reload or a shared link keeps them.
  const setQuery = (next: { range?: PerfRange; benchmark?: string }) => {
    const merged = { range, benchmark, ...next }
    setParams(merged.benchmark ? { range: merged.range, benchmark: merged.benchmark } : { range: merged.range }, { replace: true })
  }
  const { data, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['performance', id, range, benchmark],
    queryFn: () => getPerformance(id!, range, benchmark),
    enabled: !!id,
  })
  const { data: benchmarks } = useQuery({ queryKey: ['benchmarks'], queryFn: listBenchmarks })
  const queryClient = useQueryClient()
  const snapshot = useMutation({
    mutationFn: () => recordSnapshot(id!),
    onSuccess: (result) => {
      toast.success(`已记录 ${result.trade_date} 的市值`)
      queryClient.invalidateQueries({ queryKey: ['performance'] })
      queryClient.invalidateQueries({ queryKey: ['dashboard'] })
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  const bench = data?.benchmark
  // Newest month on top: that is the one the user came to check.
  const monthly = [...(data?.monthly_returns ?? [])].reverse()
  const benchByTime = new Map((bench?.points ?? []).map((p) => [p.t, p.return_pct]))
  const chartData = (data?.points ?? []).map((p) => ({
    t: new Date(p.t).toLocaleDateString(),
    value: Number(p.value.toFixed(2)),
    ret: Number(p.cumulative_return_pct.toFixed(2)),
    dd: Number(p.drawdown_pct.toFixed(2)),
    bench: benchByTime.get(p.t) ?? null,
  }))
  const splitSuspect = findSplitSuspect(data?.points ?? [])

  return (
    <div className="space-y-5">
      <PageHeader
        title="绩效"
        actions={
          <>
            <label htmlFor="benchmark" className="text-sm text-muted-foreground">对比基准</label>
            <Select
              id="benchmark"
              size="sm"
              className="w-auto"
              value={benchmark}
              onChange={(e) => setQuery({ benchmark: e.target.value })}
            >
              <option value="">不对比</option>
              {(benchmarks ?? []).map((b) => (
                <option key={b.code} value={b.code}>{b.name}</option>
              ))}
            </Select>
            {RANGES.map((r) => (
              <ToggleButton key={r.value} size="sm" pressed={range === r.value} onClick={() => setQuery({ range: r.value })}>{r.label}</ToggleButton>
            ))}
            <Button
              variant="outline"
              size="sm"
              disabled={snapshot.isPending}
              onClick={() => snapshot.mutate()}
              title="按当前持仓和最新行情记录今天的市值；每天一个点，重复记录会覆盖当天"
            >
              {snapshot.isPending ? '记录中…' : '记录今日市值'}
            </Button>
            <Button
              variant="outline"
              size="sm"
              onClick={() => void openDownload(performanceExportUrl(id!, range, benchmark))}
            >
              导出 CSV
            </Button>
            <Button asChild variant="outline" size="sm"><Link to={`/portfolios/${id}`}>返回</Link></Button>
          </>
        }
      />

      <p className="text-xs text-muted-foreground">
        收益率按时间加权计算（加仓/减仓不计为盈亏）。观测点
        {data?.source === 'daily'
          ? '每个交易日记录一次，与是否跑过分析无关。'
          : '来自该组合每次已完成的分析；日度快照攒够两天后会自动切换为按日曲线。'}
        份额拆分/除权会被记为价格下跌（引擎没有除权数据），出现单日大幅回撤时请先核对是否发生折算。
      </p>

      {isLoading && <Skeleton className="h-32 w-full" />}
      {isError && <ErrorState error={error} onRetry={() => refetch()} />}
      {data && data.count === 0 && (
        <p className="text-sm text-muted-foreground">
          还没有观测点。市值每个交易日会自动记录一次，攒够两天就有曲线；也可以点「记录今日市值」立刻记下第一个点。
        </p>
      )}
      {/* One observation is a starting point, not a return: rendering the cards
          off it prints +0.00% 累计收益 and a 0% 最大回撤, which claims a flat book
          that never drew down from a single data point. */}
      {data && data.count === 1 && (
        <p className="text-sm text-muted-foreground">
          只有 1 个观测点，还算不出收益率和回撤——曲线要两天才动得起来。明天的市值会自动记下来。
        </p>
      )}

      {/* The standing caveat above says a split can be misread; this says it looks
          like one did, on which day and which holding. A permanent disclaimer is
          something everyone learns to skip — the dated one is next to the number it
          undermines. */}
      {data && (data.suspect_splits?.length ?? 0) > 0 && (
        <div
          role="status"
          className="space-y-1 rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-800 dark:border-amber-500/40 dark:bg-amber-950/40 dark:text-amber-200"
        >
          <p className="font-medium">下面的收益率可能不准</p>
          <ul className="space-y-1">
            {data.suspect_splits?.map((suspect) => (
              <li key={`${suspect.date}-${suspect.code}`} className="text-xs">{suspect.note}</li>
            ))}
          </ul>
        </div>
      )}

      {data && data.count > 1 && (
        <>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <Card><CardHeader className="pb-2"><CardTitle className="text-sm text-muted-foreground">累计收益</CardTitle></CardHeader><CardContent><Delta className="text-2xl font-bold" value={data.cumulative_return_pct} percent /></CardContent></Card>
            <Card>
              <CardHeader className="pb-2"><CardTitle className="text-sm text-muted-foreground">最大回撤</CardTitle></CardHeader>
              <CardContent>
                <Delta className="text-2xl font-bold" value={-Math.abs(data.max_drawdown_pct)} percent />
                <p className="mt-1 text-xs text-muted-foreground">从区间内最高点回落的最大幅度（最难受的时候亏了多少）</p>
              </CardContent>
            </Card>
            {bench && (
              <Card>
                <CardHeader className="pb-2"><CardTitle className="text-sm text-muted-foreground">超额收益 (对比{bench.name})</CardTitle></CardHeader>
                <CardContent>
                  <Delta className="text-2xl font-bold" value={bench.excess_return_pct} percent />
                  <p className="mt-1 text-xs text-muted-foreground">本组合收益率减去基准同期收益率</p>
                  <p className="text-xs text-muted-foreground">{bench.name} 同期 {bench.cumulative_return_pct >= 0 ? '+' : ''}{bench.cumulative_return_pct.toFixed(2)}%</p>
                </CardContent>
              </Card>
            )}
            {/* Both figures are withheld by the server rather than zeroed when the
                window cannot support them, so the card shows the reason it was
                given: a blank reads as an outage and a 0 reads as a flat
                portfolio. */}
            <Card>
              <CardHeader className="pb-2"><CardTitle className="text-sm text-muted-foreground">年化收益</CardTitle></CardHeader>
              <CardContent>
                {data.annualized_return_pct == null ? (
                  <p className="text-sm text-muted-foreground">{data.annualized_return_note || '暂不给出'}</p>
                ) : (
                  <>
                    <Delta className="text-2xl font-bold" value={data.annualized_return_pct} percent digits={2} />
                    <p className="mt-1 text-xs text-muted-foreground">把区间收益折算成一整年的速度，用来和别的产品比</p>
                  </>
                )}
              </CardContent>
            </Card>
            <Card>
              <CardHeader className="pb-2"><CardTitle className="text-sm text-muted-foreground">年化波动</CardTitle></CardHeader>
              <CardContent>
                {data.annualized_volatility_pct == null ? (
                  <p className="text-sm text-muted-foreground">{data.volatility_note || '暂不给出'}</p>
                ) : (
                  <>
                    <p className="text-2xl font-bold text-foreground tabular-nums">
                      {data.annualized_volatility_pct.toFixed(2)}%
                    </p>
                    <p className="mt-1 text-xs text-muted-foreground">同样的年化收益，波动越大越难拿住</p>
                  </>
                )}
              </CardContent>
            </Card>
            <Card>
              <CardHeader className="pb-2"><CardTitle className="text-sm text-muted-foreground">观测点</CardTitle></CardHeader>
              <CardContent>
                <p className="text-2xl font-bold text-foreground">{data.count}</p>
                <p className="mt-1 text-xs text-muted-foreground">用于画曲线的市值记录天数</p>
              </CardContent>
            </Card>
          </div>

          {data.benchmark_error && <p className="text-sm text-muted-foreground">{data.benchmark_error}</p>}

          <p className="text-sm text-muted-foreground">
            持仓市值 {formatMoney(data.start_value)} → {formatMoney(data.end_value)}
          </p>

          {splitSuspect && (
            <div className="rounded-md border border-amber-200 bg-amber-50 p-3 text-sm text-amber-800 dark:border-amber-500/40 dark:bg-amber-950/40 dark:text-amber-200">
              {splitSuspect.date} 单日下跌 {splitSuspect.drop.toFixed(2)}%，请先核对当天是否发生份额拆分或除权——折算会被记为亏损，曲线上会出现一根断崖。
            </div>
          )}

          <Card>
            <CardHeader><CardTitle className="text-base">持仓市值曲线</CardTitle></CardHeader>
            <CardContent>
              <ResponsiveContainer width="100%" height={240}>
                <AreaChart data={chartData}>
                  <CartesianGrid strokeDasharray="3 3" stroke={chartGridStroke} />
                  <XAxis dataKey="t" {...chartAxisProps} />
                  <YAxis {...chartAxisProps} domain={['auto', 'auto']} />
                  <Tooltip {...chartTooltipProps} formatter={(v) => formatMoney(Number(v))} />
                  <Area type="monotone" dataKey="value" name="持仓市值" stroke="hsl(var(--primary))" fill="hsl(var(--primary))" fillOpacity={0.25} />
                </AreaChart>
              </ResponsiveContainer>
            </CardContent>
          </Card>

          {monthly.length > 1 && (
            <Card>
              <CardHeader><CardTitle className="text-base">月度收益率</CardTitle></CardHeader>
              <CardContent>
                <DataTable minWidth={320}>
                  <TableHeader>
                    <TableRow className="text-left text-muted-foreground">
                      <TableHead className="font-normal">月份</TableHead>
                      <TableHead className="text-right font-normal">收益率</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {monthly.map((m) => (
                      <TableRow key={m.month}>
                        <TableCell className="whitespace-nowrap">{formatMonth(m.month)}</TableCell>
                        <TableCell className="text-right"><Delta value={m.return_pct} percent /></TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </DataTable>
              </CardContent>
            </Card>
          )}

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <Card>
              <CardHeader><CardTitle className="text-base">累计收益率 (%)</CardTitle></CardHeader>
              <CardContent>
                <ResponsiveContainer width="100%" height={200}>
                  <LineChart data={chartData}>
                    <CartesianGrid strokeDasharray="3 3" stroke={chartGridStroke} />
                    <XAxis dataKey="t" {...chartAxisProps} />
                    <YAxis {...chartAxisProps} />
                    <Tooltip {...chartTooltipProps} formatter={(v) => `${Number(v).toFixed(2)}%`} />
                    {bench && <Legend />}
                    <Line type="monotone" dataKey="ret" name="本组合" stroke="hsl(var(--primary))" dot={false} />
                    {bench && <Line type="monotone" dataKey="bench" name={bench.name} stroke="hsl(var(--muted-foreground))" strokeDasharray="4 3" dot={false} connectNulls={false} />}
                  </LineChart>
                </ResponsiveContainer>
              </CardContent>
            </Card>
            <Card>
              <CardHeader><CardTitle className="text-base">回撤 (%)</CardTitle></CardHeader>
              <CardContent>
                <ResponsiveContainer width="100%" height={200}>
                  <AreaChart data={chartData}>
                    <CartesianGrid strokeDasharray="3 3" stroke={chartGridStroke} />
                    <XAxis dataKey="t" {...chartAxisProps} />
                    <YAxis {...chartAxisProps} />
                    <Tooltip {...chartTooltipProps} formatter={(v) => `${Number(v).toFixed(2)}%`} />
                    <Area type="monotone" dataKey="dd" name="回撤" stroke="hsl(var(--down))" fill="hsl(var(--down))" fillOpacity={0.2} />
                  </AreaChart>
                </ResponsiveContainer>
              </CardContent>
            </Card>
          </div>
        </>
      )}
    </div>
  )
}
