import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { FileText, Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { FORMAT_LABELS, deleteTemplate, listTemplates, renderTemplate } from '@/lib/report-api'

export function ReportsPage() {
  const queryClient = useQueryClient()
  const { data, isLoading, isError } = useQuery({ queryKey: ['report-templates'], queryFn: listTemplates })

  const render = useMutation({
    mutationFn: (id: string) => renderTemplate(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['report-runs'] })
      alert('已开始生成，稍后可在「生成记录」下载。')
    },
  })
  const del = useMutation({
    mutationFn: (id: string) => deleteTemplate(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['report-templates'] }),
  })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-slate-950">报表</h1>
        <div className="flex gap-2">
          <Button asChild variant="outline"><Link to="/report-runs">生成记录</Link></Button>
          <Button asChild><Link to="/reports/new"><Plus className="h-4 w-4" /> 新建模板</Link></Button>
        </div>
      </div>

      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {isError && <p className="text-sm text-red-600">加载失败</p>}
      {data && data.length === 0 && (
        <Card><CardContent className="flex flex-col items-center gap-3 py-12 text-center text-slate-500"><FileText className="h-8 w-8" /><p>还没有报表模板。点击「新建模板」创建。</p></CardContent></Card>
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((t) => (
          <Card key={t.id}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle><Link to={`/reports/${t.id}/edit`} className="hover:underline">{t.name}</Link></CardTitle>
              <Button variant="ghost" size="icon" onClick={() => del.mutate(t.id)}><Trash2 className="h-4 w-4" /></Button>
            </CardHeader>
            <CardContent className="space-y-2 text-sm">
              <p className="text-slate-500">{FORMAT_LABELS[t.output_format]} · {t.portfolio_ids.length} 个组合 · {t.sections.length} 个区块</p>
              {t.email_recipients.length > 0 && <p className="text-xs text-slate-400">邮件: {t.email_recipients.join(', ')}</p>}
              <Button size="sm" onClick={() => render.mutate(t.id)} disabled={render.isPending}>立即生成</Button>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}
