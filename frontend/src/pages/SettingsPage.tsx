import { useEffect, useRef } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { ThemeToggle } from '@/components/ThemeToggle'
import { fetchSettings, updateSettings, probeACPOptions, type SettingsView, type ACPProbedOption } from '@/lib/settings-api'

const formSchema = z.object({
  provider: z.enum(['openai_compatible', 'acp']),
  base_url: z.string(),
  api_key: z.string(),
  model_name: z.string(),
  tushare_token: z.string(),
  acp_agent: z.enum(['', 'codex_cli', 'claude_code_cli', 'custom']),
  acp_command: z.string(),
  acp_args: z.string(),
  acp_cwd: z.string(),
  acp_timeout_seconds: z.coerce.number().int().min(1).max(3600),
  acp_auto_approve: z.boolean(),
  acp_model: z.string(),
  acp_thought_level: z.string(),
}).superRefine((values, ctx) => {
  if (values.provider === 'openai_compatible') {
    const parsedBaseURL = z.string().url().safeParse(values.base_url)
    if (!parsedBaseURL.success) {
      ctx.addIssue({ code: z.ZodIssueCode.custom, path: ['base_url'], message: '请输入有效的 URL' })
    }
    if (!values.model_name.trim()) {
      ctx.addIssue({ code: z.ZodIssueCode.custom, path: ['model_name'], message: '不能为空' })
    }
    return
  }

  if (!values.acp_agent) {
    ctx.addIssue({ code: z.ZodIssueCode.custom, path: ['acp_agent'], message: '请选择 ACP Agent' })
  }
  if (values.acp_agent === 'custom' && !values.acp_command.trim()) {
    ctx.addIssue({ code: z.ZodIssueCode.custom, path: ['acp_command'], message: '请输入 ACP Command' })
  }
})

type FormValues = z.infer<typeof formSchema>

const smtpFormSchema = z.object({
  host: z.string(),
  port: z.coerce.number().int().min(1).max(65535),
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
})

type OCRFormValues = z.infer<typeof ocrFormSchema>

export function SettingsPage() {
  const queryClient = useQueryClient()
  const { data, isLoading, isError, error } = useQuery<SettingsView>({
    queryKey: ['settings'],
    queryFn: fetchSettings,
  })

  const form = useForm<FormValues>({
    resolver: zodResolver(formSchema),
    values: data
      ? {
          provider: data.ai_config.provider ?? 'openai_compatible',
          base_url: data.ai_config.base_url,
          api_key: '',
          model_name: data.ai_config.model_name,
          tushare_token: '',
          acp_agent: data.ai_config.acp_config?.agent || 'codex_cli',
          acp_command: data.ai_config.acp_config?.command ?? '',
          acp_args: data.ai_config.acp_config?.args?.join('\n') ?? '',
          acp_cwd: data.ai_config.acp_config?.cwd ?? '',
          acp_timeout_seconds: data.ai_config.acp_config?.timeout_seconds || 120,
          acp_auto_approve: data.ai_config.acp_config?.auto_approve ?? false,
          acp_model: data.ai_config.acp_config?.model ?? '',
          acp_thought_level: data.ai_config.acp_config?.thought_level ?? '',
        }
      : undefined,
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
        }
      : undefined,
  })

  const mutation = useMutation({
    mutationFn: (values: FormValues) =>
      updateSettings(
        values.provider === 'openai_compatible'
          ? {
              ai_config: {
                provider: values.provider,
                base_url: values.base_url,
                api_key: values.api_key || undefined,
                model_name: values.model_name,
                tushare_token: values.tushare_token || undefined,
              },
            }
          : {
              ai_config: {
                provider: values.provider,
                acp_config:
                  values.acp_agent === 'custom'
                    ? {
                        agent: values.acp_agent,
                        command: values.acp_command,
                        args: values.acp_args
                          .split('\n')
                          .map((arg) => arg.trim())
                          .filter(Boolean),
                        cwd: values.acp_cwd,
                        timeout_seconds: values.acp_timeout_seconds,
                        auto_approve: values.acp_auto_approve,
                        model: values.acp_model,
                        thought_level: values.acp_thought_level,
                      }
                    : {
                        agent: values.acp_agent,
                        model: values.acp_model,
                        thought_level: values.acp_thought_level,
                      },
              },
            },
      ),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['settings'] }),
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

  const ocrMutation = useMutation({
    mutationFn: (values: OCRFormValues) =>
      updateSettings({
        ocr_config: {
          provider: values.provider,
          ...(values.secret_id ? { secret_id: values.secret_id } : {}),
          ...(values.secret_key ? { secret_key: values.secret_key } : {}),
          region: values.region,
        },
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['settings'] }),
  })

  const provider = useWatch({ control: form.control, name: 'provider' })
  const acpAgent = useWatch({ control: form.control, name: 'acp_agent' })
  const acpCommand = useWatch({ control: form.control, name: 'acp_command' })
  const acpArgs = useWatch({ control: form.control, name: 'acp_args' })
  const acpCwd = useWatch({ control: form.control, name: 'acp_cwd' })

  const probeMutation = useMutation({
    mutationFn: () =>
      probeACPOptions({
        agent: acpAgent || 'codex_cli',
        command: acpAgent === 'custom' ? acpCommand : '',
        args:
          acpAgent === 'custom'
            ? (acpArgs ?? '').split('\n').map((a) => a.trim()).filter(Boolean)
            : [],
        cwd: acpAgent === 'custom' ? acpCwd : '',
      }),
  })

  const probedOptions: ACPProbedOption[] = probeMutation.data ?? []
  const modelOption = probedOptions.find((o) => o.category === 'model')
  const thoughtOption = probedOptions.find((o) => o.category === 'thought_level')

  // Auto-probe whenever the ACP agent changes (also fires once on mount for an
  // ACP provider). Switching to a different agent clears the previous model /
  // thought_level selection, since their value ids won't exist for the new agent;
  // the initial mount keeps whatever was saved.
  const prevAgentRef = useRef<string | undefined>(undefined)
  useEffect(() => {
    if (provider !== 'acp' || !acpAgent) return
    // A custom agent can't be probed until its command is filled in.
    if (acpAgent === 'custom' && !acpCommand.trim()) {
      prevAgentRef.current = acpAgent
      return
    }
    const prev = prevAgentRef.current
    prevAgentRef.current = acpAgent
    if (prev !== undefined && prev !== acpAgent) {
      form.setValue('acp_model', '')
      form.setValue('acp_thought_level', '')
    }
    probeMutation.mutate()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [provider, acpAgent])

  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (isError) return <p className="text-sm text-destructive">加载失败: {String(error)}</p>

  const apiKeySet = data?.ai_config.api_key_set
  const tushareSet = data?.ai_config.tushare_token_set
  const smtpPasswordSet = data?.smtp_config?.password_set
  const isAPIProvider = provider === 'openai_compatible'
  const isACPProvider = provider === 'acp'
  const isCustomACP = isACPProvider && acpAgent === 'custom'

  return (
    <div className="space-y-6">
      <Card>
        <CardContent className="flex items-center justify-between gap-4 py-4">
          <span className="text-sm font-medium text-foreground">主题（浅色 / 深色 / 跟随系统）</span>
          <ThemeToggle />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>系统配置</CardTitle>
          <CardDescription>
            配置 AI 接口与 TuShare 凭据。密钥保存在后端 SQLite 中，不在前端 localStorage 持久化。
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form
            onSubmit={form.handleSubmit((values) => mutation.mutate(values))}
            className="grid grid-cols-1 gap-4 md:grid-cols-2"
          >
            <div className="space-y-2">
              <Label htmlFor="provider">AI Provider</Label>
              <select
                id="provider"
                className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                {...form.register('provider')}
              >
                <option value="openai_compatible">OpenAI Compatible</option>
                <option value="acp">ACP</option>
              </select>
            </div>
            {isAPIProvider && (
              <>
                <div className="space-y-2">
                  <Label htmlFor="base_url">API Base URL</Label>
                  <Input id="base_url" {...form.register('base_url')} />
                  {form.formState.errors.base_url && (
                    <p className="text-xs text-destructive">{form.formState.errors.base_url.message}</p>
                  )}
                </div>
                <div className="space-y-2">
                  <Label htmlFor="api_key">API Key {apiKeySet && <span className="text-xs text-muted-foreground">(已配置)</span>}</Label>
                  <Input
                    id="api_key"
                    type="password"
                    placeholder={apiKeySet ? '••••••• 留空则不修改' : '请输入'}
                    {...form.register('api_key')}
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="model_name">Model Name</Label>
                  <Input id="model_name" {...form.register('model_name')} />
                  {form.formState.errors.model_name && (
                    <p className="text-xs text-destructive">{form.formState.errors.model_name.message}</p>
                  )}
                </div>
                <div className="space-y-2">
                  <Label htmlFor="tushare_token">
                    TuShare Token {tushareSet && <span className="text-xs text-muted-foreground">(已配置)</span>}
                  </Label>
                  <Input
                    id="tushare_token"
                    type="password"
                    placeholder={tushareSet ? '••••••• 留空则不修改' : '可选'}
                    {...form.register('tushare_token')}
                  />
                </div>
              </>
            )}
            {isACPProvider && (
              <>
                <div className="space-y-2">
                  <Label htmlFor="acp_agent">ACP Agent</Label>
                  <select
                    id="acp_agent"
                    className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                    {...form.register('acp_agent')}
                  >
                    <option value="codex_cli">Codex CLI</option>
                    <option value="claude_code_cli">Claude Code CLI</option>
                    <option value="custom">Custom ACP Agent</option>
                  </select>
                  {form.formState.errors.acp_agent && (
                    <p className="text-xs text-destructive">{form.formState.errors.acp_agent.message}</p>
                  )}
                </div>
                <div className="space-y-2">
                  <Label htmlFor="acp_model">Model</Label>
                  {modelOption ? (
                    <select
                      id="acp_model"
                      className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                      {...form.register('acp_model')}
                    >
                      <option value="">默认（不指定）</option>
                      {(modelOption.values ?? []).map((v) => (
                        <option key={v.id} value={v.id}>
                          {v.name}
                        </option>
                      ))}
                    </select>
                  ) : (
                    <Input id="acp_model" placeholder="留空 = agent 默认" {...form.register('acp_model')} />
                  )}
                </div>
                <div className="space-y-2">
                  <Label htmlFor="acp_thought_level">Thought Level</Label>
                  {thoughtOption ? (
                    <select
                      id="acp_thought_level"
                      className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                      {...form.register('acp_thought_level')}
                    >
                      <option value="">默认（不指定）</option>
                      {(thoughtOption.values ?? []).map((v) => (
                        <option key={v.id} value={v.id}>
                          {v.name}
                        </option>
                      ))}
                    </select>
                  ) : (
                    <Input
                      id="acp_thought_level"
                      placeholder="留空 = agent 默认"
                      {...form.register('acp_thought_level')}
                    />
                  )}
                </div>
                {isCustomACP && (
                  <>
                    <div className="space-y-2">
                      <Label htmlFor="acp_command">ACP Command</Label>
                      <Input id="acp_command" placeholder="custom agent command" {...form.register('acp_command')} />
                      {form.formState.errors.acp_command && (
                        <p className="text-xs text-destructive">{form.formState.errors.acp_command.message}</p>
                      )}
                    </div>
                    <div className="space-y-2">
                      <Label htmlFor="acp_cwd">ACP CWD</Label>
                      <Input id="acp_cwd" placeholder="/path/to/workdir" {...form.register('acp_cwd')} />
                    </div>
                    <div className="space-y-2">
                      <Label htmlFor="acp_timeout_seconds">Timeout Seconds</Label>
                      <Input id="acp_timeout_seconds" type="number" {...form.register('acp_timeout_seconds')} />
                    </div>
                    <div className="space-y-2 md:col-span-2">
                      <Label htmlFor="acp_args">ACP Args</Label>
                      <textarea
                        id="acp_args"
                        className="min-h-24 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                        {...form.register('acp_args')}
                      />
                    </div>
                    <div className="md:col-span-2 flex items-center gap-2 text-sm">
                      <input id="acp_auto_approve" type="checkbox" {...form.register('acp_auto_approve')} />
                      <Label htmlFor="acp_auto_approve">Auto Approve ACP Permission Requests</Label>
                    </div>
                  </>
                )}
              </>
            )}
            <div className="md:col-span-2 flex flex-wrap items-center gap-3">
              <Button type="submit" disabled={mutation.isPending}>
                {mutation.isPending ? '保存中…' : '保存'}
              </Button>
              {isACPProvider && (
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => probeMutation.mutate()}
                  disabled={probeMutation.isPending}
                >
                  {probeMutation.isPending ? '探测中…' : '重新探测'}
                </Button>
              )}
              {mutation.isSuccess && <span className="text-sm text-emerald-600">已保存</span>}
              {mutation.isError && <span className="text-sm text-destructive">保存失败</span>}
              {isACPProvider && probeMutation.isError && (
                <span className="text-xs text-destructive">探测失败，可在下方手动输入模型与思考程度</span>
              )}
            </div>
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>OCR 截图识别</CardTitle>
          <CardDescription>
            配置腾讯云 OCR，用于从持仓截图导入组合。密钥保存在后端，读取时脱敏。
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form
            onSubmit={ocrForm.handleSubmit((values) => ocrMutation.mutate(values))}
            className="grid grid-cols-1 gap-4 md:grid-cols-2"
          >
            <div className="space-y-2">
              <Label htmlFor="ocr_provider">OCR Provider</Label>
              <select
                id="ocr_provider"
                className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                {...ocrForm.register('provider')}
              >
                <option value="tencent_cloud">腾讯云 OCR</option>
              </select>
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
            <div className="md:col-span-2 flex items-center gap-3">
              <Button type="submit" disabled={ocrMutation.isPending}>
                {ocrMutation.isPending ? '提交中…' : '提交 OCR 配置'}
              </Button>
              {ocrMutation.isSuccess && <span className="text-sm text-emerald-600">已保存</span>}
              {ocrMutation.isError && <span className="text-sm text-destructive">保存失败</span>}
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
            <div className="md:col-span-2 flex items-center gap-4">
              <label className="flex items-center gap-2 text-sm">
                <input type="checkbox" {...smtpForm.register('enabled')} />
                启用邮件通知
              </label>
            </div>
            <div className="md:col-span-2 flex items-center gap-3">
              <Button type="submit" disabled={smtpMutation.isPending}>
                {smtpMutation.isPending ? '提交中…' : '提交 SMTP 配置'}
              </Button>
              {smtpMutation.isSuccess && <span className="text-sm text-emerald-600">已保存</span>}
              {smtpMutation.isError && <span className="text-sm text-destructive">保存失败</span>}
            </div>
          </form>
        </CardContent>
      </Card>
    </div>
  )
}
