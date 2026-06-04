import { useQuery } from '@tanstack/react-query'
import { Download } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { downloadUrl, listRuns } from '@/lib/report-api'

const statusLabels: Record<string, string> = { running: '生成中', completed: '完成', failed: '失败' }

export function ReportRunsPage() {
  const { data, isLoading } = useQuery({ queryKey: ['report-runs'], queryFn: () => listRuns(undefined, 50), refetchInterval: 5000 })

  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-bold text-slate-950">报表生成记录</h1>
      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {data && data.length === 0 && <p className="text-sm text-slate-500">还没有生成记录。</p>}
      <Card>
        <CardHeader><CardTitle>最近生成</CardTitle></CardHeader>
        <CardContent>
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-slate-500"><th className="py-1">时间</th><th>格式</th><th>状态</th><th>触发</th><th></th></tr>
            </thead>
            <tbody>
              {data?.map((run) => (
                <tr key={run.id} className="border-t border-slate-100">
                  <td className="py-1.5">{new Date(run.generated_at).toLocaleString()}</td>
                  <td className="py-1.5 uppercase">{run.output_format}</td>
                  <td className="py-1.5">{statusLabels[run.status] ?? run.status}{run.error_message ? `: ${run.error_message}` : ''}</td>
                  <td className="py-1.5">{run.triggered_by}</td>
                  <td className="py-1.5">
                    {run.status === 'completed' && (
                      <a href={downloadUrl(run.id)} className="inline-flex items-center gap-1 text-indigo-600 hover:underline">
                        <Download className="h-4 w-4" /> 下载
                      </a>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>
    </div>
  )
}
