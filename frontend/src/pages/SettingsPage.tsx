import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import { Trash2 } from 'lucide-react'
import { Link } from 'react-router-dom'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Select } from '@/components/ui/select'
import { CheckboxField } from '@/components/ui/checkbox'
import { FormError } from '@/components/ui/form-error'
import { ErrorState, InlineEmpty, PageHeader } from '@/components/states'
import { ThemeToggle } from '@/components/ThemeToggle'
import { FormStatus } from '@/components/FormStatus'
import { fetchSettings, sendTestEmail, testDigestAI, updateSettings, type SettingsView } from '@/lib/settings-api'
import { getApiErrorMessage } from '@/lib/api'
import type { InformationSource, InformationSourceType, SourceConfig } from '@/types'

const smtpFormSchema = z.object({
  host: z.string(),
  // The default zod copy for these is English and talks about "Number", which is
  // not what the reader typed into a field called 端口.
  port: z.coerce
    .number()
    .int('端口必须是整数')
    .min(1, '端口需填 1–65535 之间的整数')
    .max(65535, '端口需填 1–65535 之间的整数'),
  username: z.string(),
  password: z.string(),
  from: z.string(),
  to: z.string(),
  enabled: z.boolean(),
})

type SMTPFormValues = z.infer<typeof smtpFormSchema>

const ocrFormSchema = z.object({
  provider: z.enum(['tencent_cloud']),
  secret_id: z.string(),
  secret_key: z.string(),
  region: z.string().min(1, '请输入地域'),
  allow_fallback: z.boolean(),
})

type OCRFormValues = z.infer<typeof ocrFormSchema>

const digestFormSchema = z.object({
  base_url: z.string(),
  api_key: z.string(),
  model_name: z.string(),
})

type DigestFormValues = z.infer<typeof digestFormSchema>

const SOURCE_TYPE_LABELS: Record<Exclude<InformationSourceType, 'market_quote'>, string> = {
  market_news: '本地资讯聚合',
  rss_feed: 'RSS 订阅',
  web_url: '网页抓取',
  openai_web_search: 'OpenAI 联网搜索',
}

function defaultSourceForType(type: Exclude<InformationSourceType, 'market_quote'>): InformationSource {
  const id = `src-${Date.now()}-${Math.floor(Math.random() * 1000)}`
  const base = { id, name: SOURCE_TYPE_LABELS[type], type, enabled: true, priority: 10, max_items: 5, timeout_seconds: 10 }
  if (type === 'rss_feed' || type === 'web_url') return { ...base, url: '' }
  if (type === 'openai_web_search') return { ...base, query: '持仓相关的最新行业动态、公司公告与宏观政策影响', timeout_seconds: 20 }
  return base // market_news
}

function InformationSourcesCard({ initial }: { initial: SourceConfig }) {
  const queryClient = useQueryClient()
  const [config, setConfig] = useState<SourceConfig>(initial)

  const mutation = useMutation({
    mutationFn: (cfg: SourceConfig) => updateSettings({ source_config: cfg }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['settings'] }),
  })

  const updateSource = (index: number, patch: Partial<InformationSource>) =>
    setConfig((c) => ({
      ...c,
      information_sources: c.information_sources.map((s, i) => (i === index ? { ...s, ...patch } : s)),
    }))
  const removeSource = (index: number) =>
    setConfig((c) => ({ ...c, information_sources: c.information_sources.filter((_, i) => i !== index) }))
  const addSource = (type: Exclude<InformationSourceType, 'market_quote'>) =>
    setConfig((c) => ({ ...c, information_sources: [...c.information_sources, defaultSourceForType(type)] }))

  return (
    <Card>
      <CardHeader>
        <CardTitle>分析信息源</CardTitle>
        <CardDescription>
          配置 AI 分析时使用的论据来源。除行情数据外，可叠加本地资讯聚合、RSS、网页与 OpenAI 联网搜索。该配置全局生效（组合分析、定时分析、快速分析共用）。
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <CheckboxField
          checked={config.market_quotes_enabled}
          onChange={(e) => setConfig((c) => ({ ...c, market_quotes_enabled: e.target.checked }))}
          label="启用行情数据（基础量化论据，建议保持开启）"
        />

        <div className="space-y-3">
          {config.information_sources.map((src, i) => {
            const needsURL = src.type === 'rss_feed' || src.type === 'web_url'
            const needsQuery = src.type === 'openai_web_search'
            return (
              <div key={src.id} className="space-y-3 rounded-lg border border-border p-3">
                <div className="flex items-center justify-between gap-2">
                  <CheckboxField
                    className="font-medium"
                    checked={src.enabled}
                    onChange={(e) => updateSource(i, { enabled: e.target.checked })}
                    label="启用"
                  />
                  <button
                    type="button"
                    onClick={() => removeSource(i)}
                    className="inline-flex h-8 w-8 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-destructive"
                    aria-label="删除信息源"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
                <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                  <div className="space-y-1">
                    <Label htmlFor={`src-${src.id}-name`}>名称</Label>
                    <Input id={`src-${src.id}-name`} value={src.name} onChange={(e) => updateSource(i, { name: e.target.value })} />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor={`src-${src.id}-type`}>类型</Label>
                    <Select
                      id={`src-${src.id}-type`}
                      value={src.type}
                      onChange={(e) => updateSource(i, { type: e.target.value as InformationSourceType })}
                    >
                      {(Object.keys(SOURCE_TYPE_LABELS) as Array<keyof typeof SOURCE_TYPE_LABELS>).map((t) => (
                        <option key={t} value={t}>{SOURCE_TYPE_LABELS[t]}</option>
                      ))}
                    </Select>
                  </div>
                  {needsURL ? (
                    <div className="space-y-1 md:col-span-2">
                      <Label htmlFor={`src-${src.id}-url`}>URL</Label>
                      <Input id={`src-${src.id}-url`} value={src.url ?? ''} placeholder="https://…" onChange={(e) => updateSource(i, { url: e.target.value })} />
                    </div>
                  ) : null}
                  {needsQuery ? (
                    <div className="space-y-1 md:col-span-2">
                      <Label htmlFor={`src-${src.id}-query`}>检索关键词</Label>
                      <Input id={`src-${src.id}-query`} value={src.query ?? ''} onChange={(e) => updateSource(i, { query: e.target.value })} />
                    </div>
                  ) : null}
                  <div className="space-y-1">
                    <Label htmlFor={`src-${src.id}-priority`}>优先级（小=先）</Label>
                    <Input id={`src-${src.id}-priority`} type="number" value={src.priority ?? 10} onChange={(e) => updateSource(i, { priority: Number(e.target.value) })} />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor={`src-${src.id}-max-items`}>最多条数</Label>
                    <Input id={`src-${src.id}-max-items`} type="number" value={src.max_items ?? 5} onChange={(e) => updateSource(i, { max_items: Number(e.target.value) })} />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor={`src-${src.id}-timeout`}>超时（秒）</Label>
                    <Input id={`src-${src.id}-timeout`} type="number" value={src.timeout_seconds ?? 10} onChange={(e) => updateSource(i, { timeout_seconds: Number(e.target.value) })} />
                  </div>
                </div>
              </div>
            )
          })}
          {config.information_sources.length === 0 ? (
            <InlineEmpty hint="还没有配置信息源。分析时会只依赖行情与内置资讯，补上信息源可以让研判引用更多材料。" />
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {(Object.keys(SOURCE_TYPE_LABELS) as Array<keyof typeof SOURCE_TYPE_LABELS>).map((t) => (
            <Button key={t} type="button" variant="outline" size="sm" onClick={() => addSource(t)}>
              + {SOURCE_TYPE_LABELS[t]}
            </Button>
          ))}
        </div>

        <div className="flex items-center gap-3">
          <Button type="button" onClick={() => mutation.mutate(config)} disabled={mutation.isPending}>
            {mutation.isPending ? '保存中…' : '保存信息源配置'}
          </Button>
          <FormStatus saved={mutation.isSuccess} failed={mutation.isError} />
        </div>
      </CardContent>
    </Card>
  )
}

export function SettingsPage() {
  const queryClient = useQueryClient()
  const { data, isLoading, isError, error, refetch } = useQuery<SettingsView>({
    queryKey: ['settings'],
    queryFn: fetchSettings,
  })

  const smtpForm = useForm<SMTPFormValues>({
    resolver: zodResolver(smtpFormSchema),
    values: data?.smtp_config
      ? {
          host: data.smtp_config.host,
          port: data.smtp_config.port || 587,
          username: data.smtp_config.username,
          password: '',
          from: data.smtp_config.from,
          to: data.smtp_config.to,
          enabled: data.smtp_config.enabled,
        }
      : undefined,
  })

  const ocrForm = useForm<OCRFormValues>({
    resolver: zodResolver(ocrFormSchema),
    values: data?.ocr_config
      ? {
          provider: data.ocr_config.provider,
          secret_id: '',
          secret_key: '',
          region: data.ocr_config.region || 'ap-guangzhou',
          allow_fallback: data.ocr_config.allow_fallback ?? false,
        }
      : undefined,
  })

  const digestForm = useForm<DigestFormValues>({
    resolver: zodResolver(digestFormSchema),
    values: data?.digest_ai_config
      ? {
          base_url: data.digest_ai_config.base_url || 'https://api.openai.com/v1',
          api_key: '',
          model_name: data.digest_ai_config.model_name || 'gpt-4o-mini',
        }
      : { base_url: 'https://api.openai.com/v1', api_key: '', model_name: 'gpt-4o-mini' },
  })

  const smtpMutation = useMutation({
    mutationFn: (values: SMTPFormValues) =>
      updateSettings({
        smtp_config: {
          host: values.host,
          port: values.port,
          username: values.username,
          ...(values.password ? { password: values.password } : {}),
          from: values.from,
          to: values.to,
          enabled: values.enabled,
        },
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['settings'] }),
  })

  // Verifies host/auth/from end to end; the upstream reason is what makes a
  // misconfiguration fixable, so surface it verbatim.
  // The digest runs on cron, so a broken global AI config is otherwise only
  // visible as digests that never show up.
  const digestTestMutation = useMutation({
    mutationFn: testDigestAI,
    onSuccess: (res) => toast.success(`解读 AI 连接正常（${res.model}）`),
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  const testEmailMutation = useMutation({
    mutationFn: sendTestEmail,
    onSuccess: () => toast.success('测试邮件已发送，请查收收件人邮箱'),
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  const ocrMutation = useMutation({
    mutationFn: (values: OCRFormValues) =>
      updateSettings({
        ocr_config: {
          provider: values.provider,
          ...(values.secret_id ? { secret_id: values.secret_id } : {}),
          ...(values.secret_key ? { secret_key: values.secret_key } : {}),
          region: values.region,
          allow_fallback: values.allow_fallback,
        },
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['settings'] }),
  })

  const digestMutation = useMutation({
    mutationFn: (values: DigestFormValues) =>
      updateSettings({
        digest_ai_config: {
          provider: 'openai_compatible',
          base_url: values.base_url,
          model_name: values.model_name,
          ...(values.api_key ? { api_key: values.api_key } : {}),
        },
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['settings'] }),
  })

  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (isError) return <ErrorState hint="无法读取全局设置" error={error} onRetry={() => void refetch()} />

  const smtpPasswordSet = data?.smtp_config?.password_set

  return (
    <div className="space-y-6">
      {/* A stack of sibling cards and, until now, no h1: the page had no name of
          its own in the outline. The CardTitles below stay as they are — they
          are section headings, not the page title. */}
      <PageHeader title="设置" />

      {/* Nothing on this page configures the analysis model or the quote token,
          yet that is where every error message sends people looking. */}
      <Card>
        <CardHeader>
          <CardTitle>AI Key 与 TuShare Token 在别处</CardTitle>
          <CardDescription>
            分析用的 AI Key / 模型，以及 A 股行情要用的 TuShare Token，都是按账号配置的，不在这一页。
            到「账号管理」里点对应账号的「AI 与数据源配置」。
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Button asChild variant="outline">
            <Link to="/accounts">前往账号管理</Link>
          </Button>
        </CardContent>
      </Card>

      <Card>
        <CardContent className="flex items-center justify-between gap-4 py-4">
          <span className="text-sm font-medium text-foreground">主题（浅色 / 深色 / 跟随系统）</span>
          <ThemeToggle />
        </CardContent>
      </Card>

      {data?.source_config ? <InformationSourcesCard initial={data.source_config} /> : null}

      <Card>
        <CardHeader>
          <CardTitle>OCR 截图识别（兜底）</CardTitle>
          <CardDescription>
            截图导入默认由 AI 直接读图。OCR 只在模型读不了图、或你在下面明确允许时才顶上——
            它把持仓表压成裸文本行，模型只能猜哪个金额属于哪只基金。密钥保存在后端，读取时脱敏。
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form
            onSubmit={ocrForm.handleSubmit((values) => ocrMutation.mutate(values))}
            className="grid grid-cols-1 gap-4 md:grid-cols-2"
          >
            <div className="space-y-2">
              <Label htmlFor="ocr_provider">OCR Provider</Label>
              <Select id="ocr_provider" {...ocrForm.register('provider')}>
                <option value="tencent_cloud">腾讯云 OCR</option>
              </Select>
            </div>
            <div className="space-y-2">
              <Label htmlFor="ocr_region">Region</Label>
              <Input id="ocr_region" placeholder="ap-guangzhou" {...ocrForm.register('region')} />
              {ocrForm.formState.errors.region && (
                <p className="text-xs text-destructive">{ocrForm.formState.errors.region.message}</p>
              )}
            </div>
            <div className="space-y-2">
              <Label htmlFor="ocr_secret_id">
                Secret ID {data?.ocr_config?.secret_id_set && <span className="text-xs text-muted-foreground">(已配置)</span>}
              </Label>
              <Input
                id="ocr_secret_id"
                type="password"
                placeholder={data?.ocr_config?.secret_id_set ? '留空则不修改' : '请输入'}
                {...ocrForm.register('secret_id')}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="ocr_secret_key">
                Secret Key {data?.ocr_config?.secret_key_set && <span className="text-xs text-muted-foreground">(已配置)</span>}
              </Label>
              <Input
                id="ocr_secret_key"
                type="password"
                placeholder={data?.ocr_config?.secret_key_set ? '留空则不修改' : '请输入'}
                {...ocrForm.register('secret_key')}
              />
            </div>
            {/* Off by default. A silent fallback is how a low-accuracy reading
                gets handed back as a successful import — rows, names, plausible
                totals, and nothing on screen saying where the numbers came from. */}
            <CheckboxField
              className="md:col-span-2 max-md:items-start"
              label="AI 读图失败时，改用 OCR 再试一次"
              hint="不勾选时，读图失败就直接报错——截图还在服务器上，重试不用重新上传。勾选后得到的结果会标注「来自 OCR」，金额需要逐行核对。"
              {...ocrForm.register('allow_fallback')}
            />
            <div className="md:col-span-2 flex items-center gap-3">
              <Button type="submit" disabled={ocrMutation.isPending}>
                {ocrMutation.isPending ? '提交中…' : '提交 OCR 配置'}
              </Button>
              <FormStatus saved={ocrMutation.isSuccess} failed={ocrMutation.isError} />
            </div>
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>资讯解读 AI 配置</CardTitle>
          <CardDescription>
            用于"财经资讯"页的全局 AI 解读（行业影响分析）。所有用户共用此配置，密钥保存在后端，读取时脱敏。
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form
            className="space-y-3"
            onSubmit={digestForm.handleSubmit((values) => digestMutation.mutate(values))}
          >
            <div className="space-y-1">
              <Label htmlFor="digest_base_url">Base URL</Label>
              <Input id="digest_base_url" placeholder="https://api.openai.com/v1" {...digestForm.register('base_url')} />
            </div>
            <div className="space-y-1">
              <Label htmlFor="digest_model">Model</Label>
              <Input id="digest_model" placeholder="gpt-4o-mini" {...digestForm.register('model_name')} />
            </div>
            <div className="space-y-1">
              <Label htmlFor="digest_api_key">
                API Key {data?.digest_ai_config?.api_key_set && <span className="text-xs text-muted-foreground">(已配置)</span>}
              </Label>
              <Input
                id="digest_api_key"
                type="password"
                placeholder={data?.digest_ai_config?.api_key_set ? '留空则不修改' : '请输入'}
                {...digestForm.register('api_key')}
              />
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Button type="submit" disabled={digestMutation.isPending}>
                {digestMutation.isPending ? '提交中…' : '提交解读配置'}
              </Button>
              <Button
                type="button"
                variant="outline"
                onClick={() => digestTestMutation.mutate()}
                disabled={digestTestMutation.isPending}
              >
                {digestTestMutation.isPending ? '测试中…' : '测试连接'}
              </Button>
              <FormStatus saved={digestMutation.isSuccess} failed={digestMutation.isError} />
              {digestTestMutation.data ? (
                <span className="text-sm text-muted-foreground">模型回复：{digestTestMutation.data.reply || '（空）'}</span>
              ) : null}
            </div>
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>SMTP 邮件通知</CardTitle>
          <CardDescription>
            配置 SMTP 以发送告警邮件。密码保存在后端，读取时脱敏。
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form
            onSubmit={smtpForm.handleSubmit((values) => smtpMutation.mutate(values))}
            className="grid grid-cols-1 gap-4 md:grid-cols-2"
          >
            <div className="space-y-2">
              <Label htmlFor="smtp_host">SMTP 主机</Label>
              <Input id="smtp_host" placeholder="smtp.example.com" {...smtpForm.register('host')} />
            </div>
            <div className="space-y-2">
              <Label htmlFor="smtp_port">端口</Label>
              <Input id="smtp_port" type="number" placeholder="587" {...smtpForm.register('port')} />
              {/* A rejected submit never reaches the mutation, so FormStatus
                  below stays blank — this line is the only thing that separates
                  a bad port from a button that does nothing. */}
              <FormError error={smtpForm.formState.errors.port?.message} />
            </div>
            <div className="space-y-2">
              <Label htmlFor="smtp_username">用户名</Label>
              <Input id="smtp_username" {...smtpForm.register('username')} />
            </div>
            <div className="space-y-2">
              <Label htmlFor="smtp_password">
                密码 {smtpPasswordSet && <span className="text-xs text-muted-foreground">(已配置)</span>}
              </Label>
              <Input
                id="smtp_password"
                type="password"
                placeholder={smtpPasswordSet ? '••••••• 留空则不修改' : '请输入'}
                {...smtpForm.register('password')}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="smtp_from">发件人</Label>
              <Input id="smtp_from" placeholder="alerts@example.com" {...smtpForm.register('from')} />
            </div>
            <div className="space-y-2">
              <Label htmlFor="smtp_to">收件人</Label>
              <Input id="smtp_to" placeholder="me@example.com" {...smtpForm.register('to')} />
            </div>
            <CheckboxField
              className="md:col-span-2"
              label="启用邮件通知"
              {...smtpForm.register('enabled')}
            />
            <div className="md:col-span-2 flex items-center gap-3">
              <Button type="submit" disabled={smtpMutation.isPending}>
                {smtpMutation.isPending ? '提交中…' : '提交 SMTP 配置'}
              </Button>
              <Button
                type="button"
                variant="outline"
                onClick={() => testEmailMutation.mutate()}
                disabled={testEmailMutation.isPending}
              >
                {testEmailMutation.isPending ? '发送中…' : '发送测试邮件'}
              </Button>
              <FormStatus saved={smtpMutation.isSuccess} failed={smtpMutation.isError} />
            </div>
          </form>
        </CardContent>
      </Card>
    </div>
  )
}
