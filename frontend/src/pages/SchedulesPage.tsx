import { Link } from 'react-router-dom'
import { toast } from 'sonner'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarClock, Play, Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useConfirm } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { ToggleButton } from '@/components/ui/toggle'
import { EmptyState, ErrorState, PageHeader } from '@/components/states'
import { useIsMobile } from '@/hooks/use-mobile'
import { ScheduleList } from '@/mobile/ConfigLists'
import { ListSkeleton } from '@/mobile/ListSkeleton'
import { formatDateTime } from '@/lib/format-date'
import { describeCron } from '@/lib/cron-describe'
import { runStatusClass, runStatusLabel } from '@/lib/run-labels'

/**
 * Must match repository.runHealthScan. The server stops counting there, so a streak
 * at the cap is 「以上」 rather than a precise number nobody measured.
 */
const RUN_STREAK_CAP = 30
import { getApiErrorMessage } from '@/lib/api'
import {
  JOB_KIND_LABELS,
  deleteSchedule,
  disableSchedule,
  enableSchedule,
  listSchedules,
  runScheduleNow,
} from '@/lib/schedule-api'

/**
 * 上次运行 + 结果 + 连续失败, as one line.
 *
 * Shared by the card and the phone row: the timestamp alone made a job that
 * fails every night read exactly like one that works, and a phone must not be
 * the layout where that reading comes back.
 */
function statusLine(s: {
  last_run_at?: string | null
  last_run_status?: string | null
  last_run_streak?: number | null
}) {
  return (
    <>
      {s.last_run_at ? `上次运行 ${formatDateTime(s.last_run_at)}` : '尚未运行'}
      {s.last_run_status ? (
        <>
          {' · '}
          <span className={runStatusClass(s.last_run_status) || undefined}>
            {runStatusLabel(s.last_run_status)}
          </span>
          {/* One failure is noise; a run of them is the thing worth saying.
              Capped by the server, so 「连续 30 次以上」 rather than a precise
              number nobody measured. */}
          {(s.last_run_streak ?? 0) > 1 && s.last_run_status !== 'completed' ? (
            <span className={runStatusClass(s.last_run_status) || undefined}>
              {` · 已连续 ${s.last_run_streak}${(s.last_run_streak ?? 0) >= RUN_STREAK_CAP ? ' 次以上' : ' 次'}`}
            </span>
          ) : null}
        </>
      ) : null}
    </>
  )
}

function nextRun(s: { enabled: boolean; next_run_at?: string | null }) {
  if (!s.enabled || !s.next_run_at) return null
  return <p className="mt-0.5 text-xs text-muted-foreground">下次运行 {formatDateTime(s.next_run_at)}</p>
}

export function SchedulesPage() {
  const isMobile = useIsMobile()
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()
  const { data, isLoading, isError, error, refetch } = useQuery({ queryKey: ['schedules'], queryFn: listSchedules })

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['schedules'] })
  const toggle = useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) =>
      enabled ? disableSchedule(id) : enableSchedule(id),
    onSuccess: invalidate,
  })
  const del = useMutation({ mutationFn: (id: string) => deleteSchedule(id), onSuccess: invalidate })
  // One definition for both layouts: a confirmation that says different things
  // depending on the screen is the worst kind of confirmation.
  async function confirmDelete(id: string) {
    const ok = await confirm({
      title: '删除该定时任务？',
      description: '已经产生的运行记录会保留。',
      confirmLabel: '删除',
      destructive: true,
    })
    if (ok) del.mutate(id)
  }

  const runNow = useMutation({
    mutationFn: (id: string) => runScheduleNow(id),
    onSuccess: () => toast.success('已触发执行，稍后在详情页查看运行记录'),
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  return (
    <div className="space-y-5">
      {confirmDialog}
      <PageHeader
        title="调度"
        actions={
          <Button asChild>
            <Link to="/schedules/new">
              <Plus className="h-4 w-4" /> 新建调度
            </Link>
          </Button>
        }
      />

      {isLoading && (isMobile ? <ListSkeleton rows={4} label="正在加载调度任务" /> : <Skeleton className="h-32 w-full" />)}
      {isError && <ErrorState error={error} onRetry={() => refetch()} />}

      {data && data.length === 0 && (
        <EmptyState icon={<CalendarClock className="h-8 w-8" />} title="还没有调度任务。点击「新建调度」创建定时分析。" />
      )}

      {isMobile ? (
        <ScheduleList
          schedules={data ?? []}
          kindLabelOf={(kind) => JOB_KIND_LABELS[kind] ?? kind}
          cadenceOf={(cron) => describeCron(cron) ?? cron}
          statusLineOf={(id) => statusLine(data?.find((s) => s.id === id) ?? {})}
          nextRunOf={(id) => nextRun(data?.find((s) => s.id === id) ?? { enabled: false })}
          onToggle={(id, enabled) => toggle.mutate({ id, enabled })}
          onRunNow={(id) => runNow.mutate(id)}
          onDelete={(id) => void confirmDelete(id)}
        />
      ) : (
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((s) => (
          <Card key={s.id}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle>
                <Link to={`/schedules/${s.id}`} className="hover:underline">{s.name}</Link>
              </CardTitle>
              <Button variant="ghost" size="icon" aria-label="删除" onClick={() => void confirmDelete(s.id)}>
                <Trash2 className="h-4 w-4" />
              </Button>
            </CardHeader>
            <CardContent className="space-y-2 text-sm">
              <p className="text-muted-foreground">
                <span className="mr-2 rounded-full border border-border bg-muted px-2 py-0.5 text-xs text-foreground/80">
                  {JOB_KIND_LABELS[s.kind] ?? s.kind}
                </span>
                <span className="rounded bg-muted px-1 text-foreground/80" title={s.cron_expr}>
                  {describeCron(s.cron_expr) ?? s.cron_expr}
                </span>
              </p>
              {/* The timestamp alone made a job that fails every night read exactly
                  like one that works. */}
              <p className="text-xs text-muted-foreground">{statusLine(s)}</p>
              {nextRun(s)}
              <div className="flex flex-wrap items-center gap-2">
                <ToggleButton
                  pressed={s.enabled}
                  size="sm"
                  onClick={() => toggle.mutate({ id: s.id, enabled: s.enabled })}
                >
                  {s.enabled ? '已启用 · 点击停用' : '已停用 · 点击启用'}
                </ToggleButton>
                <Button variant="outline" size="sm" onClick={() => runNow.mutate(s.id)} disabled={runNow.isPending}>
                  <Play className="h-4 w-4" /> 立即执行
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
