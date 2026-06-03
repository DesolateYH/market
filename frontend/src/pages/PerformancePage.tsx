import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Area, AreaChart, CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { getPerformance, type PerfRange } from '@/lib/performance-api'

const RANGES: { label: string; value: PerfRange }[] = [
  { label: '7天', value: '7d' },
  { label: '30天', value: '30d' },
  { label: '90天', value: '90d' },
  { label: '全部', value: 'all' },
]

export function PerformancePage() {
  const { id } = useParams()
  const [range, setRange] = useState<PerfRange>('all')
  const { data, isLoading, isError } = useQuery({
    queryKey: ['performance', id, range],
    queryFn: () => getPerformance(id!, range),
    enabled: !!id,
  })

  const chartData = (data?.points ?? []).map((p) => ({
    t: new Date(p.t).toLocaleDateString(),
    value: Number(p.value.toFixed(2)),
    ret: Number(p.cumulative_return_pct.toFixed(2)),
    dd: Number(p.drawdown_pct.toFixed(2)),
  }))

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-bold text-slate-950">绩效</h1>
        <div className="flex gap-2">
          {RANGES.map((r) => (
            <Button key={r.value} size="sm" variant={range === r.value ? 'secondary' : 'outline'} onClick={() => setRange(r.value)}>{r.label}</Button>
          ))}
          <Button asChild variant="outline" size="sm"><Link to={`/portfolios/${id}`}>返回</Link></Button>
        </div>
      </div>

      <p className="text-xs text-slate-400">
        基于「首次分析价格买入并持有」的名义模型（非真实市值）。需要该组合有 ≥2 次已完成分析才有曲线。
      </p>

      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {isError && <p className="text-sm text-red-600">加载失败</p>}
      {data && data.count === 0 && <p className="text-sm text-slate-500">暂无足够的分析历史。先对该组合多跑几次分析。</p>}

      {data && data.count > 0 && (
        <>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <Card><CardHeader className="pb-2"><CardTitle className="text-sm text-slate-500">累计收益</CardTitle></CardHeader><CardContent><p className={`text-2xl font-bold ${data.cumulative_return_pct >= 0 ? 'text-emerald-600' : 'text-red-600'}`}>{data.cumulative_return_pct.toFixed(2)}%</p></CardContent></Card>
            <Card><CardHeader className="pb-2"><CardTitle className="text-sm text-slate-500">最大回撤</CardTitle></CardHeader><CardContent><p className="text-2xl font-bold text-amber-600">{data.max_drawdown_pct.toFixed(2)}%</p></CardContent></Card>
            <Card><CardHeader className="pb-2"><CardTitle className="text-sm text-slate-500">观测点</CardTitle></CardHeader><CardContent><p className="text-2xl font-bold text-slate-950">{data.count}</p></CardContent></Card>
          </div>

          <Card>
            <CardHeader><CardTitle className="text-base">名义价值曲线</CardTitle></CardHeader>
            <CardContent>
              <ResponsiveContainer width="100%" height={240}>
                <AreaChart data={chartData}>
                  <CartesianGrid strokeDasharray="3 3" stroke="#eee" />
                  <XAxis dataKey="t" tick={{ fontSize: 11 }} />
                  <YAxis tick={{ fontSize: 11 }} domain={['auto', 'auto']} />
                  <Tooltip />
                  <Area type="monotone" dataKey="value" stroke="#6366f1" fill="#c7d2fe" />
                </AreaChart>
              </ResponsiveContainer>
            </CardContent>
          </Card>

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <Card>
              <CardHeader><CardTitle className="text-base">累计收益率 (%)</CardTitle></CardHeader>
              <CardContent>
                <ResponsiveContainer width="100%" height={200}>
                  <LineChart data={chartData}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#eee" />
                    <XAxis dataKey="t" tick={{ fontSize: 11 }} />
                    <YAxis tick={{ fontSize: 11 }} />
                    <Tooltip />
                    <Line type="monotone" dataKey="ret" stroke="#10b981" dot={false} />
                  </LineChart>
                </ResponsiveContainer>
              </CardContent>
            </Card>
            <Card>
              <CardHeader><CardTitle className="text-base">回撤 (%)</CardTitle></CardHeader>
              <CardContent>
                <ResponsiveContainer width="100%" height={200}>
                  <AreaChart data={chartData}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#eee" />
                    <XAxis dataKey="t" tick={{ fontSize: 11 }} />
                    <YAxis tick={{ fontSize: 11 }} />
                    <Tooltip />
                    <Area type="monotone" dataKey="dd" stroke="#f59e0b" fill="#fde68a" />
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
