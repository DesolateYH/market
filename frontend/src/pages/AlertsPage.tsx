import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { BellRing, Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  METRIC_LABELS,
  deleteAlert,
  listAlerts,
  testAlert,
  updateAlert,
  type AlertRule,
} from '@/lib/alert-api'

export function AlertsPage() {
  const queryClient = useQueryClient()
  const { data, isLoading, isError } = useQuery({ queryKey: ['alerts'], queryFn: () => listAlerts() })
  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['alerts'] })

  const toggle = useMutation({
    mutationFn: (rule: AlertRule) => updateAlert(rule.id, { ...rule, enabled: !rule.enabled }),
    onSuccess: invalidate,
  })
  const del = useMutation({ mutationFn: (id: string) => deleteAlert(id), onSuccess: invalidate })
  const test = useMutation({
    mutationFn: (id: string) => testAlert(id),
    onSuccess: (res) => alert(`${res.would_trigger ? '会触发' : '不会触发'}\n${res.message}`),
  })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-slate-950">告警</h1>
        <Button asChild><Link to="/alerts/new"><Plus className="h-4 w-4" /> 新建告警</Link></Button>
      </div>

      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {isError && <p className="text-sm text-red-600">加载失败</p>}
      {data && data.length === 0 && (
        <Card>
          <CardContent className="flex flex-col items-center gap-3 py-12 text-center text-slate-500">
            <BellRing className="h-8 w-8" />
            <p>还没有告警规则。点击「新建告警」创建。</p>
          </CardContent>
        </Card>
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((rule) => (
          <Card key={rule.id}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle>
                <Link to={`/alerts/${rule.id}/edit`} className="hover:underline">{rule.name}</Link>
              </CardTitle>
              <Button variant="ghost" size="icon" onClick={() => del.mutate(rule.id)}>
                <Trash2 className="h-4 w-4" />
              </Button>
            </CardHeader>
            <CardContent className="space-y-2 text-sm">
              <p className="text-slate-500">
                {METRIC_LABELS[rule.metric]}{rule.code ? ` · ${rule.code}` : ''} · {rule.comparator === 'lt' ? '低于' : '高于'} {rule.threshold}
              </p>
              <p className="text-xs text-slate-400">渠道：{rule.channels.join(', ')} · 冷却 {rule.cooldown_minutes} 分钟</p>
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
