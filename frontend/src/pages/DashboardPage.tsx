import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Bell, BellRing, Briefcase, CalendarClock, FileText, TrendingUp } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { getOverview } from '@/lib/dashboard-api'
import { downloadUrl } from '@/lib/report-api'

function StatCard({ title, value, hint }: { title: string; value: string | number; hint?: string }) {
  return (
    <Card>
      <CardHeader className="pb-2"><CardTitle className="text-sm font-medium text-slate-500">{title}</CardTitle></CardHeader>
      <CardContent>
        <p className="text-2xl font-bold text-slate-950">{value}</p>
        {hint && <p className="mt-1 text-xs text-slate-400">{hint}</p>}
      </CardContent>
    </Card>
  )
}

export function DashboardPage() {
  const { data, isLoading, isError } = useQuery({ queryKey: ['dashboard'], queryFn: getOverview })

  if (isLoading) return <p className="text-sm text-slate-500">加载中…</p>
  if (isError || !data) return <p className="text-sm text-red-600">加载失败</p>

  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-bold text-slate-950">仪表盘</h1>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard title="组合" value={data.portfolio_count} hint={`总投入 ${data.total_invested.toLocaleString()}`} />
        <StatCard title="近 7 天分析" value={data.recent_analysis_count} hint="次" />
        <StatCard title="未读通知" value={data.unread_notifications} />
        <StatCard title="活跃告警" value={data.active_alert_count} hint="条规则" />
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-4">
        <Card>
          <CardHeader className="flex-row items-center gap-2"><Bell className="h-4 w-4 text-slate-500" /><CardTitle className="text-base">最新通知</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.latest_notifications.length === 0 && <p className="text-slate-400">暂无</p>}
            {data.latest_notifications.map((n) => (
              <div key={n.id} className="border-b border-slate-100 pb-1">
                <p className="text-slate-700">{n.title}</p>
                <p className="text-xs text-slate-400">{new Date(n.created_at).toLocaleString()}</p>
              </div>
            ))}
            <Link to="/notifications" className="text-xs text-indigo-600 hover:underline">查看全部 →</Link>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center gap-2"><BellRing className="h-4 w-4 text-slate-500" /><CardTitle className="text-base">最近告警</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.recent_alert_events.length === 0 && <p className="text-slate-400">暂无</p>}
            {data.recent_alert_events.map((e) => (
              <div key={e.id} className="border-b border-slate-100 pb-1">
                <p className="text-slate-700">{e.message}</p>
                <p className="text-xs text-slate-400">{new Date(e.fired_at).toLocaleString()}</p>
              </div>
            ))}
            <Link to="/alert-events" className="text-xs text-indigo-600 hover:underline">查看全部 →</Link>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center gap-2"><CalendarClock className="h-4 w-4 text-slate-500" /><CardTitle className="text-base">即将执行</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.upcoming_jobs.length === 0 && <p className="text-slate-400">暂无启用的调度</p>}
            {data.upcoming_jobs.map((j) => (
              <div key={j.id} className="border-b border-slate-100 pb-1">
                <p className="text-slate-700">{j.name}</p>
                <p className="text-xs text-slate-400"><code>{j.cron_expr}</code>{j.next_run_at ? ` · 下次 ${new Date(j.next_run_at).toLocaleString()}` : ''}</p>
              </div>
            ))}
            <Link to="/schedules" className="text-xs text-indigo-600 hover:underline">查看全部 →</Link>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex-row items-center gap-2"><FileText className="h-4 w-4 text-slate-500" /><CardTitle className="text-base">最近报表</CardTitle></CardHeader>
          <CardContent className="space-y-2 text-sm">
            {data.recent_reports.length === 0 && <p className="text-slate-400">暂无</p>}
            {data.recent_reports.map((r) => (
              <div key={r.id} className="flex items-center justify-between border-b border-slate-100 pb-1">
                <span className="text-slate-700">{r.output_format.toUpperCase()} · {new Date(r.generated_at).toLocaleString()}</span>
                {r.status === 'completed' && <a href={downloadUrl(r.id)} className="text-xs text-indigo-600 hover:underline">下载</a>}
              </div>
            ))}
            <Link to="/reports" className="text-xs text-indigo-600 hover:underline">报表中心 →</Link>
          </CardContent>
        </Card>
      </div>

      <div className="flex gap-3">
        <Link to="/portfolios" className="inline-flex items-center gap-2 text-sm text-indigo-600 hover:underline"><Briefcase className="h-4 w-4" /> 管理组合</Link>
        <Link to="/quick-analyze" className="inline-flex items-center gap-2 text-sm text-indigo-600 hover:underline"><TrendingUp className="h-4 w-4" /> 快速分析</Link>
      </div>
    </div>
  )
}
