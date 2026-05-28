import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { fetchSettings, updateSettings, type SettingsView } from '@/lib/settings-api'

const formSchema = z.object({
  base_url: z.string().url('请输入有效的 URL'),
  api_key: z.string(),
  model_name: z.string().min(1, '不能为空'),
  tushare_token: z.string(),
})

type FormValues = z.infer<typeof formSchema>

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
          base_url: data.ai_config.base_url,
          api_key: '',
          model_name: data.ai_config.model_name,
          tushare_token: '',
        }
      : undefined,
  })

  const mutation = useMutation({
    mutationFn: (values: FormValues) =>
      updateSettings({
        ai_config: {
          base_url: values.base_url,
          api_key: values.api_key || undefined,
          model_name: values.model_name,
          tushare_token: values.tushare_token || undefined,
        },
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['settings'] }),
  })

  if (isLoading) return <p className="text-sm text-slate-500">加载中…</p>
  if (isError) return <p className="text-sm text-red-600">加载失败: {String(error)}</p>

  const apiKeySet = data?.ai_config.api_key_set
  const tushareSet = data?.ai_config.tushare_token_set

  return (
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
            <Label htmlFor="base_url">API Base URL</Label>
            <Input id="base_url" {...form.register('base_url')} />
            {form.formState.errors.base_url && (
              <p className="text-xs text-red-600">{form.formState.errors.base_url.message}</p>
            )}
          </div>
          <div className="space-y-2">
            <Label htmlFor="api_key">API Key {apiKeySet && <span className="text-xs text-slate-500">(已配置)</span>}</Label>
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
              TuShare Token {tushareSet && <span className="text-xs text-slate-500">(已配置)</span>}
            </Label>
            <Input
              id="tushare_token"
              type="password"
              placeholder={tushareSet ? '••••••• 留空则不修改' : '可选'}
              {...form.register('tushare_token')}
            />
          </div>
          <div className="md:col-span-2 flex items-center gap-3">
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? '保存中…' : '保存'}
            </Button>
            {mutation.isSuccess && <span className="text-sm text-emerald-600">已保存</span>}
            {mutation.isError && <span className="text-sm text-red-600">保存失败</span>}
          </div>
        </form>
      </CardContent>
    </Card>
  )
}
