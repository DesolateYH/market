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

  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (isError) return <p className="text-sm text-destructive">加载失败: {String(error)}</p>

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
