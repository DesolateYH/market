import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, FileText, Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useConfirm } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { toast } from 'sonner'
import { EmptyState, ErrorState, PageHeader } from '@/components/states'
import { useIsMobile } from '@/hooks/use-mobile'
import { ReportTemplateList } from '@/mobile/ConfigLists'
import { ListSkeleton } from '@/mobile/ListSkeleton'
import { FORMAT_LABELS, createTemplate, deleteTemplate, listTemplates, renderTemplate, type ReportTemplate } from '@/lib/report-api'
import { getApiErrorMessage } from '@/lib/api'

/** What a template produces, as one line. Shared so both layouts agree. */
function templateSummary(t: ReportTemplate) {
  return `${FORMAT_LABELS[t.output_format]} · ${t.portfolio_ids.length} 个组合 · ${t.sections.length} 个区块`
}

export function ReportsPage() {
  const isMobile = useIsMobile()
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()
  const { data, isLoading, isError, error, refetch } = useQuery({ queryKey: ['report-templates'], queryFn: listTemplates })

  const render = useMutation({
    mutationFn: (id: string) => renderTemplate(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['report-runs'] })
      toast.success('已开始生成，稍后可在「生成记录」下载。')
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })
  const del = useMutation({
    mutationFn: (id: string) => deleteTemplate(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['report-templates'] }),
  })
  // One definition for both layouts: the sentence a confirmation shows is read
  // at the moment it matters most, and it must not depend on the screen.
  async function confirmDelete(id: string) {
    const ok = await confirm({
      title: '删除该报表模板？',
      description: '已生成的报表文件不受影响。',
      confirmLabel: '删除',
      destructive: true,
    })
    if (ok) del.mutate(id)
  }

  const dup = useMutation({
    mutationFn: (t: ReportTemplate) =>
      createTemplate({
        name: `${t.name} 副本`,
        output_format: t.output_format,
        sections: t.sections,
        portfolio_ids: t.portfolio_ids,
        email_recipients: t.email_recipients,
      }),
    onSuccess: () => {
      toast.success('已复制模板')
      queryClient.invalidateQueries({ queryKey: ['report-templates'] })
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  return (
    <div className="space-y-5">
      {confirmDialog}
      <PageHeader
        title="报表"
        actions={
          <>
            <Button asChild variant="outline"><Link to="/report-runs">生成记录</Link></Button>
            <Button asChild><Link to="/reports/new"><Plus className="h-4 w-4" /> 新建模板</Link></Button>
          </>
        }
      />

      {isLoading && (isMobile ? <ListSkeleton rows={3} label="正在加载报表模板" /> : <Skeleton className="h-32 w-full" />)}
      {isError && <ErrorState error={error} onRetry={() => refetch()} />}
      {data && data.length === 0 && (
        <EmptyState icon={<FileText className="h-8 w-8" />} title="还没有报表模板。点击「新建模板」创建。" />
      )}

      {isMobile ? (
        <ReportTemplateList
          templates={data ?? []}
          summaryOf={(id) => {
            const t = data?.find((item) => item.id === id)
            return t ? templateSummary(t) : ''
          }}
          onRender={(id) => render.mutate(id)}
          onDuplicate={(id) => {
            const t = data?.find((item) => item.id === id)
            if (t) dup.mutate(t)
          }}
          onDelete={(id) => void confirmDelete(id)}
          renderPending={render.isPending}
          duplicatePending={dup.isPending}
        />
      ) : (
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((t) => (
          <Card key={t.id}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle><Link to={`/reports/${t.id}/edit`} className="hover:underline">{t.name}</Link></CardTitle>
              <Button variant="ghost" size="icon" aria-label="删除" onClick={() => void confirmDelete(t.id)}><Trash2 className="h-4 w-4" /></Button>
            </CardHeader>
            <CardContent className="space-y-2 text-sm">
              <p className="text-muted-foreground">{templateSummary(t)}</p>
              {t.email_recipients.length > 0 && <p className="text-xs text-muted-foreground">邮件: {t.email_recipients.join(', ')}</p>}
              <div className="flex gap-2">
                <Button size="sm" onClick={() => render.mutate(t.id)} disabled={render.isPending}>立即生成</Button>
                <Button variant="outline" size="sm" onClick={() => dup.mutate(t)} disabled={dup.isPending}>
                  <Copy className="h-4 w-4" /> 复制
                </Button>
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
      )}
    </div>
  )
}
