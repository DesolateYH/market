import { useState } from 'react'
import { useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { listPortfolios } from '@/lib/portfolio-api'
import { getApiErrorMessage } from '@/lib/api'
import {
  METRIC_HINTS,
  METRIC_LABELS,
  createAlert,
  getAlert,
  metricRequiresCode,
  updateAlert,
  type AlertMetric,
  type AlertRule,
  type Comparator,
} from '@/lib/alert-api'

const METRICS: AlertMetric[] = [
  'holding_price_abs',
  'holding_price_pct',
  'holding_gain_pct',
  'portfolio_price_pct',
  'portfolio_gain_pct',
  'portfolio_drawdown_pct',
]

/** Fields a deep link (e.g. from a holdings row) may seed a new rule with. */
export type AlertPrefill = {
  portfolioId?: string
  code?: string
  name?: string
  metric?: AlertMetric
  comparator?: Comparator
  threshold?: string
}

// A prefilled rule should be named for what it does. "止损 -15%" is what the
// holdings row's 止损 button means; a bare 价格提醒 is right only for the
// generic 设置告警 link that carries no metric.
function prefilledName(prefill?: AlertPrefill): string {
  const subject = prefill?.name || prefill?.code
  if (!subject) return ''
  if (prefill?.metric === 'holding_gain_pct' && prefill.threshold) {
    const value = Number(prefill.threshold)
    if (Number.isFinite(value)) {
      return `${subject} ${value < 0 ? '止损' : '止盈'} ${value > 0 ? '+' : ''}${value}%`
    }
  }
  return `${subject} 价格提醒`
}

type FormProps = { initial?: AlertRule; prefill?: AlertPrefill; onDone: (id: string) => void }

function AlertForm({ initial, prefill, onDone }: FormProps) {
  const isEdit = !!initial
  const [portfolioId, setPortfolioId] = useState(initial?.portfolio_id ?? prefill?.portfolioId ?? '')
  const [name, setName] = useState(initial?.name ?? prefilledName(prefill))
  const [metric, setMetric] = useState<AlertMetric>(initial?.metric ?? prefill?.metric ?? 'holding_price_abs')
  const [comparator, setComparator] = useState<Comparator>(initial?.comparator ?? prefill?.comparator ?? 'lt')
  const [threshold, setThreshold] = useState(String(initial?.threshold ?? prefill?.threshold ?? ''))
  const [code, setCode] = useState(initial?.code ?? prefill?.code ?? '')
  const [channels, setChannels] = useState<string[]>(initial?.channels ?? ['inapp'])
  const [cooldown, setCooldown] = useState(String(initial?.cooldown_minutes ?? 60))
  const [quietEnabled, setQuietEnabled] = useState(!!(initial?.quiet_from && initial?.quiet_to))
  const [quietFrom, setQuietFrom] = useState(initial?.quiet_from ?? '22:00')
  const [quietTo, setQuietTo] = useState(initial?.quiet_to ?? '08:00')
  const [enabled, setEnabled] = useState(initial?.enabled ?? true)
  const [error, setError] = useState('')

  const { data: portfolios } = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })

  const toggleChannel = (ch: string) =>
    setChannels((cur) => (cur.includes(ch) ? cur.filter((c) => c !== ch) : [...cur, ch]))

  const mutation = useMutation({
    mutationFn: async () => {
      if (!portfolioId) throw new Error('请选择组合')
      if (!name.trim()) throw new Error('请填写名称')
      const thr = Number(threshold)
      if (!Number.isFinite(thr)) throw new Error('阈值必须是数字')
      if (metricRequiresCode(metric) && !code.trim()) throw new Error('该指标需要填写标的代码')
      if (quietEnabled && !(quietFrom.trim() && quietTo.trim())) {
        throw new Error('请填写完整的免打扰时段（开始和结束时间）')
      }
      const input = {
        portfolio_id: portfolioId, name: name.trim(), metric, comparator, threshold: thr,
        code: metricRequiresCode(metric) ? code.trim() : '',
        severity: 'warning' as const, channels: channels.length ? channels : ['inapp'],
        cooldown_minutes: Number(cooldown) || 60,
        quiet_from: quietEnabled ? quietFrom.trim() : '',
        quiet_to: quietEnabled ? quietTo.trim() : '',
        enabled,
      }
      if (isEdit) {
        await updateAlert(initial!.id, input)
        return initial!.id
      }
      return (await createAlert(input)).id
    },
    onSuccess: onDone,
    onError: (err) => setError(getApiErrorMessage(err)),
  })

  return (
    <Card className="max-w-2xl">
      <CardHeader><CardTitle>{isEdit ? '编辑告警' : '新建告警'}</CardTitle></CardHeader>
      <CardContent>
        <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); setError(''); mutation.mutate() }}>
          <div className="space-y-2">
            <Label htmlFor="portfolio">组合</Label>
            <select id="portfolio" className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm" value={portfolioId} onChange={(e) => setPortfolioId(e.target.value)}>
              <option value="">— 选择组合 —</option>
              {portfolios?.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
          </div>
          <div className="space-y-2">
            <Label htmlFor="name">名称</Label>
            <Input id="name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="metric">指标</Label>
            <select id="metric" className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm" value={metric} onChange={(e) => setMetric(e.target.value as AlertMetric)}>
              {METRICS.map((m) => <option key={m} value={m}>{METRIC_LABELS[m]}</option>)}
            </select>
            <p className="text-xs text-muted-foreground">{METRIC_HINTS[metric]}</p>
          </div>
          {metricRequiresCode(metric) && (
            <div className="space-y-2">
              <Label htmlFor="code">标的代码</Label>
              <Input id="code" placeholder="如 AAPL / 000001" value={code} onChange={(e) => setCode(e.target.value)} />
            </div>
          )}
          <div className="flex gap-3">
            <div className="flex-1 space-y-2">
              <Label htmlFor="comparator">条件</Label>
              <select id="comparator" className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm" value={comparator} onChange={(e) => setComparator(e.target.value as Comparator)}>
                <option value="lt">低于</option>
                <option value="gt">高于</option>
              </select>
            </div>
            <div className="flex-1 space-y-2">
              <Label htmlFor="threshold">阈值{metric !== 'holding_price_abs' ? '（%）' : ''}</Label>
              <Input id="threshold" value={threshold} onChange={(e) => setThreshold(e.target.value)} />
            </div>
          </div>
          <div className="space-y-2">
            <Label>通知渠道</Label>
            <div className="flex gap-4 text-sm">
              <label className="flex items-center gap-2"><input type="checkbox" checked={channels.includes('inapp')} onChange={() => toggleChannel('inapp')} /> 站内</label>
              <label className="flex items-center gap-2"><input type="checkbox" checked={channels.includes('smtp')} onChange={() => toggleChannel('smtp')} /> 邮件</label>
            </div>
          </div>
          <div className="space-y-2">
            <Label htmlFor="cooldown">冷却时间（分钟）</Label>
            <Input id="cooldown" value={cooldown} onChange={(e) => setCooldown(e.target.value)} />
          </div>
          <div className="space-y-2">
            <label className="flex items-center gap-2 text-sm">
              <input
                id="quiet-enabled"
                type="checkbox"
                checked={quietEnabled}
                onChange={(e) => setQuietEnabled(e.target.checked)}
              />
              免打扰时段
            </label>
            {quietEnabled && (
              <>
                <div className="flex flex-wrap items-center gap-2">
                  <Label htmlFor="quiet-from" className="text-xs text-muted-foreground">免打扰开始</Label>
                  <Input id="quiet-from" type="time" className="w-32" value={quietFrom} onChange={(e) => setQuietFrom(e.target.value)} />
                  <Label htmlFor="quiet-to" className="text-xs text-muted-foreground">免打扰结束</Label>
                  <Input id="quiet-to" type="time" className="w-32" value={quietTo} onChange={(e) => setQuietTo(e.target.value)} />
                </div>
                <p className="text-xs text-muted-foreground">
                  该时段内触发只记录到站内告警和通知，不发邮件。跨零点可以正常填写（如 22:00–08:00）。按交易所时间（北京时间）判断。
                </p>
              </>
            )}
          </div>
          <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} /> 启用</label>
          {error && <p className="text-sm text-destructive">{error}</p>}
          <Button type="submit" disabled={mutation.isPending}>{mutation.isPending ? '保存中…' : '保存'}</Button>
        </form>
      </CardContent>
    </Card>
  )
}

export function AlertFormPage() {
  const { id } = useParams()
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const isEdit = !!id

  const { data: existing, isLoading } = useQuery({
    queryKey: ['alert', id],
    queryFn: () => getAlert(id!),
    enabled: isEdit,
  })

  const onDone = (savedId: string) => {
    queryClient.invalidateQueries({ queryKey: ['alerts'] })
    queryClient.invalidateQueries({ queryKey: ['alert', savedId] })
    navigate('/alerts')
  }

  if (isEdit && isLoading) return <Skeleton className="h-32 w-full" />
  // Seeded by "为 <code> 设置告警" on a holdings row, so the rule doesn't have
  // to be retyped from scratch.
  // Only values the app recognises are honoured: these reach a rule that gets
  // evaluated, so an unknown metric must fall back to the default rather than
  // be sent on to the server.
  const rawMetric = params.get('metric')
  const rawComparator = params.get('comparator')
  const rawThreshold = params.get('threshold')
  const prefill: AlertPrefill = {
    portfolioId: params.get('portfolio_id') ?? undefined,
    code: params.get('code') ?? undefined,
    name: params.get('name') ?? undefined,
    metric: METRICS.includes(rawMetric as AlertMetric) ? (rawMetric as AlertMetric) : undefined,
    comparator: rawComparator === 'gt' || rawComparator === 'lt' ? rawComparator : undefined,
    threshold: rawThreshold && Number.isFinite(Number(rawThreshold)) ? rawThreshold : undefined,
  }
  return <AlertForm key={existing?.id ?? 'new'} initial={existing} prefill={prefill} onDone={onDone} />
}
