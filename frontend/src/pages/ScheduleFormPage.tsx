import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Select } from '@/components/ui/select'
import { CheckboxField } from '@/components/ui/checkbox'
import { FormActions } from '@/components/ui/form-actions'
import { ErrorState, PageHeader } from '@/components/states'
import { listPortfolios } from '@/lib/portfolio-api'
import { listTemplates } from '@/lib/report-api'
import { getApiErrorMessage } from '@/lib/api'
import { describeCron } from '@/lib/cron-describe'
import { FormError } from '@/components/ui/form-error'
import {
  CRON_PRESETS,
  JOB_KIND_LABELS,
  JOB_KIND_HINTS,
  JOB_KIND_TARGET,
  createSchedule,
  getSchedule,
  updateSchedule,
  type JobKind,
  type ScheduledJob,
} from '@/lib/schedule-api'

type FormProps = {
  isEdit: boolean
  initial?: ScheduledJob
  onDone: (id: string) => void
}

function ScheduleForm({ isEdit, initial, onDone }: FormProps) {
  const [name, setName] = useState(initial?.name ?? '')
  const [kind, setKind] = useState<JobKind>(initial?.kind ?? 'run_portfolio_analysis')
  const [cronExpr, setCronExpr] = useState(initial?.cron_expr ?? '0 16 * * *')
  const [portfolioId, setPortfolioId] = useState(
    (initial?.payload as { portfolio_id?: string })?.portfolio_id ?? '',
  )
  const [templateId, setTemplateId] = useState(
    (initial?.payload as { template_id?: string })?.template_id ?? '',
  )
  const [enabled, setEnabled] = useState(initial?.enabled ?? true)
  const [error, setError] = useState('')
  const cronDescription = describeCron(cronExpr)

  const { data: portfolios } = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })
  const { data: templates } = useQuery({ queryKey: ['report-templates'], queryFn: listTemplates })

  const mutation = useMutation({
    mutationFn: async () => {
      if (!name.trim()) throw new Error('请填写名称')
      const target = JOB_KIND_TARGET[kind]
      if (target === 'template' && !templateId) throw new Error('请选择报表模板')
      if (target === 'portfolio' && !portfolioId) throw new Error('请选择组合')
      // An account-wide job carries an empty payload rather than a stale
      // portfolio_id left in the form from a kind the user switched away from.
      const payload =
        target === 'template' ? { template_id: templateId }
          : target === 'portfolio' ? { portfolio_id: portfolioId }
            : {}
      const input = {
        name: name.trim(),
        kind,
        cron_expr: cronExpr.trim(),
        payload,
        enabled,
      }
      if (isEdit) {
        // The mode comes from the route, not from whether `initial` arrived: a
        // detail fetch that failed must never fall through to create, or the
        // same cron ends up scheduled twice and every run costs double.
        if (!initial) throw new Error('原调度没有加载成功，请刷新后重试')
        await updateSchedule(initial.id, input)
        return initial.id
      }
      return (await createSchedule(input)).id
    },
    onSuccess: onDone,
    onError: (err) => setError(getApiErrorMessage(err)),
  })

  return (
    <Card className="max-w-2xl">
      {/* The title moved to the page's own h1; keeping it here as well would say
          「新建调度」 twice. */}
      <CardContent className="pt-6">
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
            <Label htmlFor="kind">任务类型</Label>
            <Select
              id="kind"
              value={kind}
              onChange={(e) => setKind(e.target.value as JobKind)}
            >
              {(Object.keys(JOB_KIND_LABELS) as JobKind[]).map((k) => (
                <option key={k} value={k}>{JOB_KIND_LABELS[k]}</option>
              ))}
            </Select>
            <p className="text-xs text-muted-foreground">{JOB_KIND_HINTS[kind]}</p>
          </div>

          {JOB_KIND_TARGET[kind] === 'none' ? null : JOB_KIND_TARGET[kind] === 'template' ? (
            <div className="space-y-2">
              <Label htmlFor="template">报表模板</Label>
              <Select
                id="template"
                value={templateId}
                onChange={(e) => setTemplateId(e.target.value)}
              >
                <option value="">— 选择模板 —</option>
                {templates?.map((t) => (
                  <option key={t.id} value={t.id}>{t.name}</option>
                ))}
              </Select>
            </div>
          ) : (
            <div className="space-y-2">
              <Label htmlFor="portfolio">目标组合</Label>
              <Select
                id="portfolio"
                value={portfolioId}
                onChange={(e) => setPortfolioId(e.target.value)}
              >
                <option value="">— 选择组合 —</option>
                {portfolios?.map((p) => (
                  <option key={p.id} value={p.id}>{p.name}</option>
                ))}
              </Select>
            </div>
          )}

          <div className="space-y-2">
            <Label>执行时间</Label>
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
            <div className="space-y-1 pt-1">
              <Label htmlFor="cron" className="text-xs font-normal text-muted-foreground">
                自定义 Cron 表达式（分 时 日 月 周）
              </Label>
              <Input id="cron" value={cronExpr} onChange={(e) => setCronExpr(e.target.value)} />
              {cronDescription ? (
                <p className="text-xs text-muted-foreground">{cronDescription}</p>
              ) : (
                <p className="text-xs text-destructive">无法识别这个表达式，请检查格式</p>
              )}
            </div>
            <p className="text-xs text-muted-foreground">时间按北京时间。</p>
          </div>

          <CheckboxField checked={enabled} onChange={(e) => setEnabled(e.target.checked)} label="启用" />

          <FormError error={error} />

          <FormActions>
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '保存中…' : '保存'}
            </Button>
          </FormActions>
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

  const { data: existing, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['schedule', id],
    queryFn: () => getSchedule(id!),
    enabled: isEdit,
  })

  const onDone = (savedId: string) => {
    queryClient.invalidateQueries({ queryKey: ['schedules'] })
    queryClient.invalidateQueries({ queryKey: ['schedule', savedId] })
    navigate(`/schedules/${savedId}`)
  }

  if (isEdit && isLoading) return <Skeleton className="h-32 w-full" />
  // Falling through here used to render an empty 「新建调度」 form, so a retyped
  // job was saved as a second cron alongside the one that still exists.
  if (isEdit && (isError || !existing)) {
    return <ErrorState hint="无法读取该调度" error={error} onRetry={() => refetch()} />
  }
  return (
    <div className="space-y-5">
      {/* This page's title used to live only in a CardTitle, so it had no h1 at
          all — nothing for a screen reader to jump to and nothing in the outline. */}
      <PageHeader title={isEdit ? '编辑调度' : '新建调度'} />
      {/* key forces a fresh form instance once `existing` arrives (no useEffect needed) */}
      <ScheduleForm key={existing?.id ?? 'new'} isEdit={isEdit} initial={existing} onDone={onDone} />
    </div>
  )
}
