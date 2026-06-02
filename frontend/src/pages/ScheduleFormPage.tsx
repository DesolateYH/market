import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { listPortfolios } from '@/lib/portfolio-api'
import {
  CRON_PRESETS,
  createSchedule,
  getSchedule,
  updateSchedule,
  type ScheduledJob,
} from '@/lib/schedule-api'

type FormProps = {
  initial?: ScheduledJob
  onDone: (id: string) => void
}

function ScheduleForm({ initial, onDone }: FormProps) {
  const isEdit = !!initial
  const [name, setName] = useState(initial?.name ?? '')
  const [cronExpr, setCronExpr] = useState(initial?.cron_expr ?? '0 16 * * *')
  const [portfolioId, setPortfolioId] = useState(
    (initial?.payload as { portfolio_id?: string })?.portfolio_id ?? '',
  )
  const [enabled, setEnabled] = useState(initial?.enabled ?? true)
  const [error, setError] = useState('')

  const { data: portfolios } = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })

  const mutation = useMutation({
    mutationFn: async () => {
      if (!name.trim()) throw new Error('请填写名称')
      if (!portfolioId) throw new Error('请选择组合')
      const input = {
        name: name.trim(),
        kind: 'run_portfolio_analysis' as const,
        cron_expr: cronExpr.trim(),
        payload: { portfolio_id: portfolioId },
        enabled,
      }
      if (isEdit) {
        await updateSchedule(initial!.id, input)
        return initial!.id
      }
      return (await createSchedule(input)).id
    },
    onSuccess: onDone,
    onError: (err) => setError(err instanceof Error ? err.message : '保存失败'),
  })

  return (
    <Card className="max-w-2xl">
      <CardHeader>
        <CardTitle>{isEdit ? '编辑调度' : '新建调度'}</CardTitle>
      </CardHeader>
      <CardContent>
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault()
            setError('')
            mutation.mutate()
          }}
        >
          <div className="space-y-2">
            <Label htmlFor="name">名称</Label>
            <Input id="name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>

          <div className="space-y-2">
            <Label htmlFor="portfolio">目标组合</Label>
            <select
              id="portfolio"
              className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
              value={portfolioId}
              onChange={(e) => setPortfolioId(e.target.value)}
            >
              <option value="">— 选择组合 —</option>
              {portfolios?.map((p) => (
                <option key={p.id} value={p.id}>{p.name}</option>
              ))}
            </select>
          </div>

          <div className="space-y-2">
            <Label htmlFor="cron">Cron 表达式</Label>
            <Input id="cron" value={cronExpr} onChange={(e) => setCronExpr(e.target.value)} />
            <div className="flex flex-wrap gap-2">
              {CRON_PRESETS.map((preset) => (
                <Button
                  key={preset.value}
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setCronExpr(preset.value)}
                >
                  {preset.label}
                </Button>
              ))}
            </div>
          </div>

          <label className="flex items-center gap-2 text-sm">
            <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
            启用
          </label>

          {error && <p className="text-sm text-red-600">{error}</p>}

          <div className="flex gap-3">
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '保存中…' : '保存'}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  )
}

export function ScheduleFormPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const isEdit = !!id

  const { data: existing, isLoading } = useQuery({
    queryKey: ['schedule', id],
    queryFn: () => getSchedule(id!),
    enabled: isEdit,
  })

  const onDone = (savedId: string) => {
    queryClient.invalidateQueries({ queryKey: ['schedules'] })
    queryClient.invalidateQueries({ queryKey: ['schedule', savedId] })
    navigate(`/schedules/${savedId}`)
  }

  if (isEdit && isLoading) return <p className="text-sm text-slate-500">加载中…</p>
  // key forces a fresh form instance once `existing` arrives (no useEffect needed)
  return <ScheduleForm key={existing?.id ?? 'new'} initial={existing} onDone={onDone} />
}
