import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { BellRing, Plus, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { EmptyState, ErrorState } from '@/components/states'
import { formatDateTime } from '@/lib/format-date'
import {
  METRIC_LABELS,
  deleteAlert,
  listAlerts,
  testAlert,
  updateAlert,
  type AlertRule,
} from '@/lib/alert-api'

const SEVERITY_STYLE: Record<string, { label: string; cls: string }> = {
  info: { label: '信息', cls: 'border-border bg-muted text-muted-foreground' },
  warning: { label: '警告', cls: 'border-amber-500/40 bg-amber-500/10 text-amber-600 dark:text-amber-400' },
  critical: { label: '严重', cls: 'border-red-500/40 bg-red-500/10 text-red-600 dark:text-red-400' },
}

export function AlertsPage() {
  const queryClient = useQueryClient()
  const { data, isLoading, isError, refetch } = useQuery({ queryKey: ['alerts'], queryFn: () => listAlerts() })
  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['alerts'] })

  const toggle = useMutation({
    mutationFn: (rule: AlertRule) => updateAlert(rule.id, { ...rule, enabled: !rule.enabled }),
    onSuccess: invalidate,
  })
  const del = useMutation({ mutationFn: (id: string) => deleteAlert(id), onSuccess: invalidate })
  const test = useMutation({
    mutationFn: (id: string) => testAlert(id),
    onSuccess: (res) => toast(res.would_trigger ? '会触发' : '不会触发', { description: res.message }),
    onError: (err) => toast.error(err instanceof Error ? err.message : '试跑失败'),
  })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-foreground">告警</h1>
        <Button asChild><Link to="/alerts/new"><Plus className="h-4 w-4" /> 新建告警</Link></Button>
      </div>

      {isLoading && <Skeleton className="h-32 w-full" />}
      {isError && <ErrorState onRetry={() => refetch()} />}
      {data && data.length === 0 && (
        <EmptyState icon={<BellRing className="h-8 w-8" />} title="还没有告警规则。点击「新建告警」创建。" />
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((rule) => (
          <Card key={rule.id}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle>
                <Link to={`/alerts/${rule.id}/edit`} className="hover:underline">{rule.name}</Link>
              </CardTitle>
              <Button variant="ghost" size="icon" aria-label="删除" onClick={() => { if (confirm('确认删除该告警规则？')) del.mutate(rule.id) }}>
                <Trash2 className="h-4 w-4" />
              </Button>
            </CardHeader>
            <CardContent className="space-y-2 text-sm">
              {rule.severity ? (
                <span className={`inline-block rounded-full border px-2 py-0.5 text-xs ${(SEVERITY_STYLE[rule.severity] ?? SEVERITY_STYLE.info).cls}`}>
                  {(SEVERITY_STYLE[rule.severity] ?? SEVERITY_STYLE.info).label}
                </span>
              ) : null}
              <p className="text-muted-foreground">
                {METRIC_LABELS[rule.metric]}{rule.code ? ` · ${rule.code}` : ''} · {rule.comparator === 'lt' ? '低于' : '高于'} {rule.threshold}
              </p>
              <p className="text-xs text-muted-foreground">渠道：{rule.channels.join(', ')} · 冷却 {rule.cooldown_minutes} 分钟</p>
              {rule.last_triggered_at ? (
                <p className="text-xs text-muted-foreground">上次触发 {formatDateTime(rule.last_triggered_at)}</p>
              ) : null}
              <div className="flex gap-2">
                <Button variant={rule.enabled ? 'secondary' : 'outline'} size="sm" onClick={() => toggle.mutate(rule)}>
                  {rule.enabled ? '已启用 · 停用' : '已停用 · 启用'}
                </Button>
                <Button variant="outline" size="sm" onClick={() => test.mutate(rule.id)} disabled={test.isPending}>试跑</Button>
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}
