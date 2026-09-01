import { useState } from 'react'
import { useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select } from '@/components/ui/select'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { CheckboxField } from '@/components/ui/checkbox'
import { FormActions } from '@/components/ui/form-actions'
import { ErrorState, PageHeader } from '@/components/states'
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
  type AlertSeverity,
  type Comparator,
} from '@/lib/alert-api'
import { buildAlertPreview, comparatorOptionLabel, metricIsPercent } from '@/lib/alert-preview'
import { FormError } from '@/components/ui/form-error'

const METRICS: AlertMetric[] = [
  'holding_price_abs',
  'holding_price_pct',
  'holding_gain_pct',
  'portfolio_price_pct',
  'portfolio_gain_pct',
  'portfolio_drawdown_pct',
  'industry_top_weight_pct',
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

type FormProps = { isEdit: boolean; initial?: AlertRule; prefill?: AlertPrefill; onDone: (id: string) => void }

function AlertForm({ isEdit, initial, prefill, onDone }: FormProps) {
  const [portfolioId, setPortfolioId] = useState(initial?.portfolio_id ?? prefill?.portfolioId ?? '')
  const [name, setName] = useState(initial?.name ?? prefilledName(prefill))
  const [metric, setMetric] = useState<AlertMetric>(initial?.metric ?? prefill?.metric ?? 'holding_price_abs')
  const [comparator, setComparator] = useState<Comparator>(initial?.comparator ?? prefill?.comparator ?? 'lt')
  const [threshold, setThreshold] = useState(String(initial?.threshold ?? prefill?.threshold ?? ''))
  const [code, setCode] = useState(initial?.code ?? prefill?.code ?? '')
  const [severity, setSeverity] = useState<AlertSeverity>(initial?.severity ?? 'warning')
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
      // 0 is a meaningful cooldown (notify on every hit), so it must not be
      // treated as "missing" and replaced by the default.
      const cd = Number(cooldown)
      if (!cooldown.trim() || !Number.isInteger(cd) || cd < 0) {
        throw new Error('冷却时间必须是不小于 0 的整数分钟')
      }
      const input = {
        portfolio_id: portfolioId, name: name.trim(), metric, comparator, threshold: thr,
        code: metricRequiresCode(metric) ? code.trim() : '',
        severity, channels: channels.length ? channels : ['inapp'],
        cooldown_minutes: cd,
        quiet_from: quietEnabled ? quietFrom.trim() : '',
        quiet_to: quietEnabled ? quietTo.trim() : '',
        enabled,
      }
      if (isEdit) {
        // The mode comes from the route, not from whether `initial` arrived:
        // a detail fetch that failed must never fall through to create and
        // leave a duplicate rule firing next to the original.
        if (!initial) throw new Error('原规则没有加载成功，请刷新后重试')
        await updateAlert(initial.id, input)
        return initial.id
      }
      return (await createAlert(input)).id
    },
    onSuccess: onDone,
    onError: (err) => setError(getApiErrorMessage(err)),
  })

  const preview = buildAlertPreview({
    portfolioName: portfolios?.find((p) => p.id === portfolioId)?.name ?? '',
    metric, comparator, threshold, code, cooldown,
    quietFrom: quietEnabled ? quietFrom : '',
    quietTo: quietEnabled ? quietTo : '',
  })

  return (
    <Card className="max-w-2xl">
      {/* No CardHeader: the form's title is now the page's h1, and repeating it
          here would read as two titles stacked on each other. */}
      <CardContent className="pt-6">
        <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); setError(''); mutation.mutate() }}>
          <div className="space-y-2">
            <Label htmlFor="portfolio">组合</Label>
            <Select id="portfolio" value={portfolioId} onChange={(e) => setPortfolioId(e.target.value)}>
              <option value="">— 选择组合 —</option>
              {portfolios?.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </Select>
          </div>
          <div className="space-y-2">
            <Label htmlFor="name">名称</Label>
            <Input id="name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="metric">指标</Label>
            <Select id="metric" value={metric} onChange={(e) => setMetric(e.target.value as AlertMetric)}>
              {METRICS.map((m) => <option key={m} value={m}>{METRIC_LABELS[m]}</option>)}
            </Select>
            <p className="text-xs text-muted-foreground">{METRIC_HINTS[metric]}</p>
          </div>
          <div className="space-y-2">
            <Label htmlFor="severity">严重级别</Label>
            <Select id="severity" value={severity} onChange={(e) => setSeverity(e.target.value as AlertSeverity)}>
              <option value="info">信息</option>
              <option value="warning">警告</option>
              <option value="critical">严重</option>
            </Select>
            <p className="text-xs text-muted-foreground">决定告警卡片和事件列表里的徽章颜色，也是「告警事件」页按级别筛选的依据。</p>
          </div>
          {metricRequiresCode(metric) && (
            <div className="space-y-2">
              <Label htmlFor="code">标的代码</Label>
              <Input id="code" placeholder="如 AAPL / 000001" value={code} onChange={(e) => setCode(e.target.value)} />
            </div>
          )}
          {/* Side by side is 155px each on a 390px screen, and the left one holds
              「跌破 / 涨过 …」 in a native select that cannot truncate gracefully. */}
          <div className="flex gap-3 max-md:flex-col max-md:gap-4">
            <div className="flex-1 space-y-2">
              <Label htmlFor="comparator">条件</Label>
              <Select id="comparator" value={comparator} onChange={(e) => setComparator(e.target.value as Comparator)}>
                <option value="lt">{comparatorOptionLabel(metric, 'lt')}</option>
                <option value="gt">{comparatorOptionLabel(metric, 'gt')}</option>
              </Select>
            </div>
            <div className="flex-1 space-y-2">
              <Label htmlFor="threshold">阈值{metricIsPercent(metric) ? '（%）' : ''}</Label>
              <Input id="threshold" value={threshold} onChange={(e) => setThreshold(e.target.value)} />
            </div>
          </div>
          {/* The only place the six controls are readable as the rule they add up to. */}
          <div className="rounded-md border border-dashed bg-muted/40 px-3 py-2">
            <p className="text-xs text-muted-foreground">预览</p>
            <p className="text-sm text-foreground" aria-live="polite">{preview}</p>
          </div>
          <div className="space-y-2">
            <Label>通知渠道</Label>
            <div className="flex gap-4 text-sm">
              <CheckboxField checked={channels.includes('inapp')} onChange={() => toggleChannel('inapp')} label="站内" />
              <CheckboxField checked={channels.includes('smtp')} onChange={() => toggleChannel('smtp')} label="邮件" />
            </div>
          </div>
          <div className="space-y-2">
            <Label htmlFor="cooldown">冷却时间（分钟）</Label>
            <Input id="cooldown" type="number" min={0} step={1} value={cooldown} onChange={(e) => setCooldown(e.target.value)} />
            <p className="text-xs text-muted-foreground">触发后在这段时间内不再重复通知。填 0 表示每次检查命中都提醒。</p>
          </div>
          <div className="space-y-2">
            <CheckboxField
              id="quiet-enabled"
              checked={quietEnabled}
              onChange={(e) => setQuietEnabled(e.target.checked)}
              label="免打扰时段"
            />
            {quietEnabled && (
              <>
                {/* Label above input rather than beside it: four inline items in a
                    wrap row broke into four lines on a phone, each label ending up
                    over the input it did not belong to. */}
                <div className="grid grid-cols-2 gap-3">
                  <div className="space-y-1.5">
                    <Label htmlFor="quiet-from" className="text-xs text-muted-foreground">免打扰开始</Label>
                    <Input id="quiet-from" type="time" className="w-full md:w-32" value={quietFrom} onChange={(e) => setQuietFrom(e.target.value)} />
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="quiet-to" className="text-xs text-muted-foreground">免打扰结束</Label>
                    <Input id="quiet-to" type="time" className="w-full md:w-32" value={quietTo} onChange={(e) => setQuietTo(e.target.value)} />
                  </div>
                </div>
                <p className="text-xs text-muted-foreground">
                  该时段内触发只记录到站内告警和通知，不发邮件。跨零点可以正常填写（如 22:00–08:00）。按交易所时间（北京时间）判断。
                </p>
              </>
            )}
          </div>
          <CheckboxField checked={enabled} onChange={(e) => setEnabled(e.target.checked)} label="启用" />
          <FormError error={error} />
          <FormActions>
            <Button type="submit" disabled={mutation.isPending}>{mutation.isPending ? '保存中…' : '保存'}</Button>
          </FormActions>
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

  const { data: existing, isLoading, isError, error, refetch } = useQuery({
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
  // Falling through here used to render an empty 「新建告警」 form, so a retyped
  // rule was saved as a second copy of one that still exists.
  if (isEdit && (isError || !existing)) {
    return <ErrorState hint="无法读取该规则" error={error} onRetry={() => refetch()} />
  }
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
  return (
    <div className="space-y-5">
      {/* The title used to be the card's own, so this page had no h1 at all —
          nothing for a screen reader's heading list, and the only page whose
          title was styled as a card header. */}
      <PageHeader title={isEdit ? '编辑告警' : '新建告警'} />
      <AlertForm key={existing?.id ?? 'new'} isEdit={isEdit} initial={existing} prefill={prefill} onDone={onDone} />
    </div>
  )
}
