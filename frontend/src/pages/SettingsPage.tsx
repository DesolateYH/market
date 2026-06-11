import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { ThemeToggle } from '@/components/ThemeToggle'
import { fetchSettings, updateSettings, type SettingsView } from '@/lib/settings-api'

const formSchema = z.object({
  provider: z.enum(['openai_compatible', 'acp']),
  base_url: z.string().url('请输入有效的 URL'),
  api_key: z.string(),
  model_name: z.string().min(1, '不能为空'),
  tushare_token: z.string(),
  acp_agent: z.enum(['', 'codex_cli', 'claude_code_cli', 'custom']),
  acp_command: z.string(),
  acp_args: z.string(),
  acp_cwd: z.string(),
  acp_timeout_seconds: z.coerce.number().int().min(1).max(3600),
  acp_auto_approve: z.boolean(),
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
          acp_agent: data.ai_config.acp_config?.agent ?? '',
          acp_command: data.ai_config.acp_config?.command ?? '',
          acp_args: data.ai_config.acp_config?.args?.join('\n') ?? '',
          acp_cwd: data.ai_config.acp_config?.cwd ?? '',
          acp_timeout_seconds: data.ai_config.acp_config?.timeout_seconds || 120,
          acp_auto_approve: data.ai_config.acp_config?.auto_approve ?? false,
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

  const mutation = useMutation({
    mutationFn: (values: FormValues) =>
      updateSettings({
        ai_config: {
          provider: values.provider,
          base_url: values.base_url,
          api_key: values.api_key || undefined,
          model_name: values.model_name,
          tushare_token: values.tushare_token || undefined,
          acp_config: {
            agent: values.acp_agent,
            command: values.acp_command,
            args: values.acp_args
              .split('\n')
              .map((arg) => arg.trim())
              .filter(Boolean),
            cwd: values.acp_cwd,
            timeout_seconds: values.acp_timeout_seconds,
            auto_approve: values.acp_auto_approve,
          },
        },
      }),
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

  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (isError) return <p className="text-sm text-destructive">加载失败: {String(error)}</p>

  const apiKeySet = data?.ai_config.api_key_set
  const tushareSet = data?.ai_config.tushare_token_set
  const smtpPasswordSet = data?.smtp_config?.password_set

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
            <div className="space-y-2">
              <Label htmlFor="acp_agent">ACP Agent</Label>
              <select
                id="acp_agent"
                className="h-10 w-full rounded-md border border-input bg-background px-3 text-sm"
                {...form.register('acp_agent')}
              >
                <option value="">未选择</option>
                <option value="codex_cli">Codex CLI</option>
                <option value="claude_code_cli">Claude Code CLI</option>
                <option value="custom">Custom Command</option>
              </select>
            </div>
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
            <div className="space-y-2">
              <Label htmlFor="acp_command">ACP Command</Label>
              <Input id="acp_command" placeholder="custom agent command" {...form.register('acp_command')} />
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
            <div className="md:col-span-2 flex items-center gap-3">
              <Button type="submit" disabled={mutation.isPending}>
                {mutation.isPending ? '保存中…' : '保存'}
              </Button>
              {mutation.isSuccess && <span className="text-sm text-emerald-600">已保存</span>}
              {mutation.isError && <span className="text-sm text-destructive">保存失败</span>}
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
