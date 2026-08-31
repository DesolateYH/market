import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { getApiErrorMessage } from '@/lib/api'
import { Download, RefreshCw, Trash2 } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useConfirm } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { Select } from '@/components/ui/select'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { EmptyState, ErrorState, PageHeader } from '@/components/states'
import { useIsMobile } from '@/hooks/use-mobile'
import { ReportRunList } from '@/mobile/AdminLists'
import { ListSkeleton } from '@/mobile/ListSkeleton'
import { deleteReportRun, downloadUrl, listRuns, listTemplates, renderTemplate } from '@/lib/report-api'
import { formatDateTime } from '@/lib/format-date'
import { runStatusClass, runStatusLabel, triggerLabel } from '@/lib/run-labels'
import { openDownload } from '@/lib/auth-token'
import { pollWhileRunning } from '@/lib/poll-while-running'

// The states worth filtering by; the words come from the shared table so a
// report run and an analysis run are not described differently.
const FILTERABLE_STATUSES = ['running', 'completed', 'failed'] as const

export function ReportRunsPage() {
  const isMobile = useIsMobile()
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()
  const { data, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['report-runs'],
    queryFn: () => listRuns(undefined, 50),
    refetchInterval: (query) => pollWhileRunning(query.state.data),
  })
  const del = useMutation({
    mutationFn: (runId: string) => deleteReportRun(runId),
    onSuccess: () => {
      toast.success('已删除该次报表')
      queryClient.invalidateQueries({ queryKey: ['report-runs'] })
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })
  // Re-runs the template as it stands now, which is not a replay of the failed
  // inputs — the template may have been edited since. The button says 重新生成
  // rather than 重试 for that reason.
  const rerun = useMutation({
    mutationFn: (templateId: string) => renderTemplate(templateId),
    onSuccess: () => {
      toast.success('已重新发起生成')
      queryClient.invalidateQueries({ queryKey: ['report-runs'] })
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })
  const templates = useQuery({ queryKey: ['report-templates'], queryFn: listTemplates })
  const templateName = new Map((templates.data ?? []).map((t) => [t.id, t.name]))
  const [status, setStatus] = useState('all')
  const filtered = (data ?? []).filter((run) => status === 'all' || run.status === status)

  // Shared by the table and the phone rows, so the two presentations cannot end
  // up offering different things to do with the same run.
  const runActions = (run: { id: string; template_id: string; status: string; generated_at: string }) => (
    <>
      {run.status === 'completed' && (
        <button
          type="button"
          className="inline-flex items-center gap-1 text-primary hover:underline"
          onClick={() => void openDownload(downloadUrl(run.id))}
        >
          <Download className="h-4 w-4" /> 下载
        </button>
      )}
      {/* A failed row offered only 删除: getting the report meant finding the
          template on another page. A run swept after a restart is the common
          case, and there is nothing wrong with the template. */}
      {run.status === 'failed' && templateName.has(run.template_id) && (
        <button
          type="button"
          className="inline-flex items-center gap-1 text-primary hover:underline disabled:opacity-50"
          title="用模板当前的设置重新生成一次，不是重放这次失败的输入"
          disabled={rerun.isPending}
          onClick={() => rerun.mutate(run.template_id)}
        >
          <RefreshCw className="h-4 w-4" /> 重新生成
        </button>
      )}
      {/* Generated files accumulate on disk forever; only the person reading
          this list knows which are still worth keeping. */}
      <button
        type="button"
        aria-label={`删除本次报表（${formatDateTime(run.generated_at)}）`}
        title="删除本次报表"
        className="inline-flex text-muted-foreground hover:text-destructive"
        onClick={() => void confirm({
          title: '删除这次报表？',
          description: '服务器上的文件也会一并删除，无法恢复。',
          confirmLabel: '删除',
          destructive: true,
        }).then((ok) => { if (ok) del.mutate(run.id) })}
      >
        <Trash2 className="h-4 w-4" />
      </button>
    </>
  )

  return (
    <div className="space-y-5">
      {confirmDialog}
      <PageHeader title="报表生成记录" />
      {isLoading && (isMobile ? <ListSkeleton rows={4} label="正在加载生成记录" /> : <Skeleton className="h-32 w-full" />)}
      {isError && <ErrorState error={error} onRetry={() => refetch()} />}
      {data && data.length === 0 && <EmptyState title="还没有生成记录。" />}
      {data && data.length > 0 && (
        <Card>
          <CardHeader className="flex-row items-center justify-between">
            <CardTitle>最近生成</CardTitle>
            <Select
              size="sm"
              className="w-auto"
              value={status}
              onChange={(e) => setStatus(e.target.value)}
              aria-label="状态筛选"
            >
              <option value="all">全部状态</option>
              {FILTERABLE_STATUSES.map((value) => <option key={value} value={value}>{runStatusLabel(value)}</option>)}
            </Select>
          </CardHeader>
          <CardContent>
            {filtered.length === 0 && <p className="py-2 text-sm text-muted-foreground">没有匹配的记录。</p>}
            {/* Rows on a phone. The sixth column of six is the actions — 下载,
                重新生成, 删除 — so at minWidth={640} this was a list whose only
                purpose is getting at a file, with no way to get at it. */}
            {isMobile ? (
              <ReportRunList
                runs={filtered}
                templateNameOf={(id) => templateName.get(id)}
                actionsOf={(run) => runActions(run)}
              />
            ) : (
            <DataTable minWidth={640}>
              <TableHeader>
                <TableRow className="text-left text-muted-foreground"><TableHead>时间</TableHead><TableHead>模板</TableHead><TableHead>格式</TableHead><TableHead>状态</TableHead><TableHead>触发</TableHead><TableHead></TableHead></TableRow>
              </TableHeader>
              <TableBody>
                {filtered.map((run) => (
                  <TableRow key={run.id}>
                    <TableCell>{formatDateTime(run.generated_at)}</TableCell>
                    {/* Linked so a failed run leads somewhere; a template deleted
                        since stays plain text rather than a dead link. */}
                    <TableCell>
                      {templateName.has(run.template_id) ? (
                        <Link to={`/reports/${run.template_id}/edit`} className="hover:underline">
                          {templateName.get(run.template_id)}
                        </Link>
                      ) : '—'}
                    </TableCell>
                    <TableCell className="uppercase">{run.output_format}</TableCell>
                    <TableCell className={`py-1.5 ${runStatusClass(run.status)}`}>{runStatusLabel(run.status)}{run.error_message ? `: ${run.error_message}` : ''}</TableCell>
                    <TableCell>{triggerLabel(run.triggered_by)}</TableCell>
                    <TableCell>
                      <span className="flex items-center gap-3">{runActions(run)}</span>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </DataTable>
            )}
          </CardContent>
        </Card>
      )}
    </div>
  )
}
