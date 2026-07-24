import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { FileText, Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { toast } from 'sonner'
import { EmptyState, ErrorState } from '@/components/states'
import { FORMAT_LABELS, deleteTemplate, listTemplates, renderTemplate } from '@/lib/report-api'

export function ReportsPage() {
  const queryClient = useQueryClient()
  const { data, isLoading, isError, refetch } = useQuery({ queryKey: ['report-templates'], queryFn: listTemplates })

  const render = useMutation({
    mutationFn: (id: string) => renderTemplate(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['report-runs'] })
      toast.success('已开始生成，稍后可在「生成记录」下载。')
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : '生成失败'),
  })
  const del = useMutation({
    mutationFn: (id: string) => deleteTemplate(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['report-templates'] }),
  })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-foreground">报表</h1>
        <div className="flex gap-2">
          <Button asChild variant="outline"><Link to="/report-runs">生成记录</Link></Button>
          <Button asChild><Link to="/reports/new"><Plus className="h-4 w-4" /> 新建模板</Link></Button>
        </div>
      </div>

      {isLoading && <Skeleton className="h-32 w-full" />}
      {isError && <ErrorState onRetry={() => refetch()} />}
      {data && data.length === 0 && (
        <EmptyState icon={<FileText className="h-8 w-8" />} title="还没有报表模板。点击「新建模板」创建。" />
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((t) => (
          <Card key={t.id}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle><Link to={`/reports/${t.id}/edit`} className="hover:underline">{t.name}</Link></CardTitle>
              <Button variant="ghost" size="icon" aria-label="删除" onClick={() => { if (confirm('确认删除该报表模板？')) del.mutate(t.id) }}><Trash2 className="h-4 w-4" /></Button>
            </CardHeader>
            <CardContent className="space-y-2 text-sm">
              <p className="text-muted-foreground">{FORMAT_LABELS[t.output_format]} · {t.portfolio_ids.length} 个组合 · {t.sections.length} 个区块</p>
              {t.email_recipients.length > 0 && <p className="text-xs text-muted-foreground">邮件: {t.email_recipients.join(', ')}</p>}
              <Button size="sm" onClick={() => render.mutate(t.id)} disabled={render.isPending}>立即生成</Button>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}
