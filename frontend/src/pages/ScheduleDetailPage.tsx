import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { toast } from 'sonner'
import { Play } from 'lucide-react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useConfirm } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { DataTable, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ErrorState, PageHeader } from '@/components/states'
import { Section } from '@/components/Section'
import { useIsMobile } from '@/hooks/use-mobile'
import { ScheduleRunList } from '@/mobile/AdminLists'
import { JOB_KIND_LABELS, deleteSchedule, getSchedule, listJobRuns, runScheduleNow, type ScheduledJob } from '@/lib/schedule-api'
import { formatDateTime } from '@/lib/format-date'
import { describeCron } from '@/lib/cron-describe'
import { runStatusLabel } from '@/lib/run-labels'
import { getApiErrorMessage } from '@/lib/api'
import { pollWhileRunning } from '@/lib/poll-while-running'

// A run that is going to show up will have done so well inside this; it is a
// gap-bridger, not a substitute for the status check.
const AWAIT_RUN_WINDOW_MS = 20_000

const RUN_ID_RE = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i

/**
 * The backend logs the id of whatever the job produced ("分析完成，运行 <uuid>"),
 * so the result is one click away — until then the id was plain text and users
 * had to hunt for the matching row by timestamp in the analysis history.
 */
function runResultLink(job: ScheduledJob, log: string): { to: string; label: string } | null {
  const runId = log.match(RUN_ID_RE)?.[0]
  if (!runId) return null
  if (job.kind === 'run_portfolio_analysis') {
    const portfolioId = (job.payload as { portfolio_id?: string })?.portfolio_id
    return portfolioId ? { to: `/portfolios/${portfolioId}/runs/${runId}`, label: '查看分析 →' } : null
  }
  // Report runs have no detail route of their own; the list is the closest thing.
  if (job.kind === 'generate_report') return { to: '/report-runs', label: '查看报表 →' }
  return null
}

export function ScheduleDetailPage() {
  const isMobile = useIsMobile()
  const { id } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()

  const { data: job, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['schedule', id],
    queryFn: () => getSchedule(id!),
    enabled: !!id,
  })
  // Set for a bounded window after 运行一次, then left to the status check.
  const [awaitingRun, setAwaitingRun] = useState(false)
  const { data: runs } = useQuery({
    queryKey: ['jobRuns', id],
    queryFn: () => listJobRuns(id!, 10),
    enabled: !!id,
    refetchInterval: (query) => pollWhileRunning(query.state.data, awaitingRun),
  })

  const runNow = useMutation({
    mutationFn: () => runScheduleNow(id!),
    onSuccess: () => {
      toast.success('已触发执行，运行记录稍后刷新')
      queryClient.invalidateQueries({ queryKey: ['jobRuns', id] })
      // /run answers 202 and writes the job_run from a goroutine, so the row
      // may not exist when the invalidate above refetches. Without this the
      // status check would find nothing running, never start polling, and the
      // table would sit on the previous run until the page was reloaded.
      setAwaitingRun(true)
      window.setTimeout(() => setAwaitingRun(false), AWAIT_RUN_WINDOW_MS)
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
  if (isError || !job) return <ErrorState error={error} onRetry={() => refetch()} />

  return (
    <div className="space-y-5">
      {confirmDialog}
      <PageHeader
        title={job.name}
        actions={
          <>
            <Button variant="outline" onClick={() => runNow.mutate()} disabled={runNow.isPending}>
              <Play className="h-4 w-4" /> 立即执行
            </Button>
            <Button asChild variant="outline"><Link to={`/schedules/${id}/edit`}>编辑</Link></Button>
            <Button asChild variant="outline"><Link to="/schedules">返回</Link></Button>
            <Button variant="destructive" onClick={() => void confirm({ title: '删除该调度？', description: '已经产生的运行记录会保留。', confirmLabel: '删除', destructive: true }).then((ok) => { if (ok) del.mutate() })}>删除</Button>
          </>
        }
      />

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
          {/* A disabled job keeps its stale next_run_at, which read as a contradiction next to 已停用. */}
          <p>下次运行：{job.enabled && job.next_run_at ? formatDateTime(job.next_run_at) : '—'}</p>
        </CardContent>
      </Card>

      <Section title="最近运行">
          {runs && runs.length === 0 && <p className="text-sm text-muted-foreground">尚无运行记录。</p>}
          {/* Rows on a phone: the log line is what the list is read for, and it
              was the third column of three at minWidth={480}. */}
          {runs && runs.length > 0 && isMobile && (
            <ScheduleRunList runs={runs} linkOf={(run) => runResultLink(job, run.log)} />
          )}
          {runs && runs.length > 0 && !isMobile && (
            <DataTable minWidth={480}>
              <TableHeader>
                <TableRow className="text-left text-muted-foreground">
                  <TableHead className="font-normal">时间</TableHead>
                  <TableHead className="font-normal">状态</TableHead>
                  <TableHead className="font-normal">日志</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {runs.map((run) => {
                  const link = runResultLink(job, run.log)
                  return (
                    <TableRow key={run.id}>
                      <TableCell>{formatDateTime(run.started_at)}</TableCell>
                      <TableCell>{runStatusLabel(run.status)}</TableCell>
                      <TableCell className="text-muted-foreground">
                        {run.log}
                        {link && (
                          <Link to={link.to} className="ml-2 whitespace-nowrap text-primary hover:underline">
                            {link.label}
                          </Link>
                        )}
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </DataTable>
          )}
      </Section>
    </div>
  )
}
