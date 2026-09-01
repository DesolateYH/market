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
import { getApiErrorMessage } from '@/lib/api'
import { FormError } from '@/components/ui/form-error'
import {
  FORMAT_LABELS,
  SECTION_LABELS,
  createTemplate,
  getTemplate,
  updateTemplate,
  type ReportFormat,
  type ReportSection,
  type ReportTemplate,
} from '@/lib/report-api'

const FORMATS: ReportFormat[] = ['markdown', 'html', 'xlsx']
// industry_mix is last and off by default: it is the only section whose data has
// to be fetched from an upstream, one call per distinct code behind the book.
const SECTIONS: ReportSection[] = ['portfolio_overview', 'ai_summary', 'performance', 'alerts', 'industry_mix', 'position_changes']

type FormProps = { isEdit: boolean; initial?: ReportTemplate; onDone: (id: string) => void }

function ReportForm({ isEdit, initial, onDone }: FormProps) {
  const [name, setName] = useState(initial?.name ?? '')
  const [format, setFormat] = useState<ReportFormat>(initial?.output_format ?? 'xlsx')
  const [sections, setSections] = useState<string[]>(initial?.sections ?? ['portfolio_overview', 'performance'])
  const [portfolioIds, setPortfolioIds] = useState<string[]>(initial?.portfolio_ids ?? [])
  const [recipients, setRecipients] = useState(initial?.email_recipients.join(', ') ?? '')
  const [error, setError] = useState('')

  const { data: portfolios } = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })

  const toggle = (arr: string[], v: string) => (arr.includes(v) ? arr.filter((x) => x !== v) : [...arr, v])

  const mutation = useMutation({
    mutationFn: async () => {
      if (!name.trim()) throw new Error('请填写名称')
      if (portfolioIds.length === 0) throw new Error('请至少选择一个组合')
      const input = {
        name: name.trim(),
        output_format: format,
        sections,
        portfolio_ids: portfolioIds,
        email_recipients: recipients.split(/[,\s]+/).map((s) => s.trim()).filter(Boolean),
      }
      if (isEdit) {
        // The mode comes from the route, not from whether `initial` arrived: a
        // detail fetch that failed must never fall through to create and leave
        // two templates behind.
        if (!initial) throw new Error('原模板没有加载成功，请刷新后重试')
        await updateTemplate(initial.id, input)
        return initial.id
      }
      return (await createTemplate(input)).id
    },
    onSuccess: onDone,
    onError: (err) => setError(getApiErrorMessage(err)),
  })

  return (
    <Card className="max-w-2xl">
      {/* The title moved to the page's own h1; keeping it here as well would say
          「新建报表模板」 twice. */}
      <CardContent className="pt-6">
        <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); setError(''); mutation.mutate() }}>
          <div className="space-y-2">
            <Label htmlFor="name">名称</Label>
            <Input id="name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="format">输出格式</Label>
            <Select id="format" value={format} onChange={(e) => setFormat(e.target.value as ReportFormat)}>
              {FORMATS.map((f) => <option key={f} value={f}>{FORMAT_LABELS[f]}</option>)}
            </Select>
          </div>
          <div className="space-y-2">
            <Label>区块</Label>
            <div className="flex flex-wrap gap-3 text-sm">
              {SECTIONS.map((s) => (
                <CheckboxField
                  key={s}
                  checked={sections.includes(s)}
                  onChange={() => setSections((cur) => toggle(cur, s))}
                  label={SECTION_LABELS[s]}
                />
              ))}
            </div>
          </div>
          <div className="space-y-2">
            <Label>组合（可多选）</Label>
            <div className="flex flex-wrap gap-3 text-sm">
              {portfolios?.map((p) => (
                <CheckboxField
                  key={p.id}
                  checked={portfolioIds.includes(p.id)}
                  onChange={() => setPortfolioIds((cur) => toggle(cur, p.id))}
                  label={p.name}
                />
              ))}
              {portfolios && portfolios.length === 0 && <span className="text-muted-foreground">先创建组合</span>}
            </div>
          </div>
          <div className="space-y-2">
            <Label htmlFor="recipients">邮件收件人（逗号分隔，可选）</Label>
            <Input id="recipients" placeholder="me@example.com" value={recipients} onChange={(e) => setRecipients(e.target.value)} />
          </div>
          <FormError error={error} />
          <FormActions>
            <Button type="submit" disabled={mutation.isPending}>{mutation.isPending ? '保存中…' : '保存'}</Button>
          </FormActions>
        </form>
      </CardContent>
    </Card>
  )
}

export function ReportFormPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const isEdit = !!id

  const { data: existing, isLoading, isError, error, refetch } = useQuery({ queryKey: ['report-template', id], queryFn: () => getTemplate(id!), enabled: isEdit })

  const onDone = (savedId: string) => {
    queryClient.invalidateQueries({ queryKey: ['report-templates'] })
    queryClient.invalidateQueries({ queryKey: ['report-template', savedId] })
    navigate('/reports')
  }

  if (isEdit && isLoading) return <Skeleton className="h-32 w-full" />
  // Falling through here used to render an empty 「新建报表模板」 form, so a
  // retyped template was created a second time instead of updating the old one.
  if (isEdit && (isError || !existing)) {
    return <ErrorState hint="无法读取该模板" error={error} onRetry={() => refetch()} />
  }
  return (
    <div className="space-y-5">
      {/* This page's title used to live only in a CardTitle, so it had no h1 at
          all — nothing for a screen reader to jump to and nothing in the outline. */}
      <PageHeader title={isEdit ? '编辑报表模板' : '新建报表模板'} />
      <ReportForm key={existing?.id ?? 'new'} isEdit={isEdit} initial={existing} onDone={onDone} />
    </div>
  )
}
