import { Link, useNavigate, useParams } from 'react-router-dom'
import { toast } from 'sonner'
import { Play } from 'lucide-react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { ErrorState } from '@/components/states'
import { JOB_KIND_LABELS, deleteSchedule, getSchedule, listJobRuns, runScheduleNow } from '@/lib/schedule-api'
import { formatDateTime } from '@/lib/format-date'
import { describeCron } from '@/lib/cron-describe'
import { getApiErrorMessage } from '@/lib/api'

const statusLabels: Record<string, string> = { running: '进行中', completed: '完成', failed: '失败' }

export function ScheduleDetailPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const { data: job, isLoading, isError, refetch } = useQuery({
    queryKey: ['schedule', id],
    queryFn: () => getSchedule(id!),
    enabled: !!id,
  })
  const { data: runs } = useQuery({
    queryKey: ['jobRuns', id],
    queryFn: () => listJobRuns(id!, 10),
    enabled: !!id,
    refetchInterval: 5000,
  })

  // Triggering from here pairs with the run table below, which polls every 5s.
  const runNow = useMutation({
    mutationFn: () => runScheduleNow(id!),
    onSuccess: () => {
      toast.success('已触发执行，运行记录稍后刷新')
      queryClient.invalidateQueries({ queryKey: ['jobRuns', id] })
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  const del = useMutation({
    mutationFn: () => deleteSchedule(id!),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['schedules'] })
      navigate('/schedules')
    },
  })

  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (isError || !job) return <ErrorState onRetry={() => refetch()} />

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-bold text-foreground">{job.name}</h1>
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" onClick={() => runNow.mutate()} disabled={runNow.isPending}>
            <Play className="h-4 w-4" /> 立即执行
          </Button>
          <Button asChild variant="outline"><Link to={`/schedules/${id}/edit`}>编辑</Link></Button>
          <Button asChild variant="outline"><Link to="/schedules">返回</Link></Button>
          <Button variant="destructive" onClick={() => { if (confirm('确认删除该调度？')) del.mutate() }}>删除</Button>
        </div>
      </div>

      <Card>
        <CardHeader><CardTitle>配置</CardTitle></CardHeader>
        <CardContent className="space-y-1 text-sm">
          <p>类型：{JOB_KIND_LABELS[job.kind] ?? job.kind}</p>
          <p>
            执行时间：
            <span className="rounded bg-muted px-1" title={job.cron_expr}>
              {describeCron(job.cron_expr) ?? job.cron_expr}
            </span>
          </p>
          <p>状态：{job.enabled ? '已启用' : '已停用'}</p>
          <p>上次运行：{job.last_run_at ? formatDateTime(job.last_run_at) : '—'}</p>
          <p>下次运行：{job.next_run_at ? formatDateTime(job.next_run_at) : '—'}</p>
        </CardContent>
      </Card>

      <Card>
        <CardHeader><CardTitle>最近运行</CardTitle></CardHeader>
        <CardContent>
          {runs && runs.length === 0 && <p className="text-sm text-muted-foreground">尚无运行记录。</p>}
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <tbody>
                {runs?.map((run) => (
                  <tr key={run.id} className="border-t border-border">
                    <td className="py-1.5">{formatDateTime(run.started_at)}</td>
                    <td className="py-1.5">{statusLabels[run.status] ?? run.status}</td>
                    <td className="py-1.5 text-muted-foreground">{run.log}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
