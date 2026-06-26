import { useEffect, useRef, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { probeACPOptions, type AIConfigView, type AIConfigUpdate, type ACPProbedOption } from '@/lib/settings-api'

const formSchema = z
  .object({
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
  })
  .superRefine((values, ctx) => {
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

export type AIConfigFormProps = {
  initial: AIConfigView | undefined
  onSave: (update: AIConfigUpdate) => Promise<void> | void
  saving: boolean
  saved: boolean
  saveError: boolean
}

export function AIConfigForm({ initial, onSave, saving, saved, saveError }: AIConfigFormProps) {
  const form = useForm<FormValues>({
    resolver: zodResolver(formSchema),
    values: initial
      ? {
          provider: initial.provider ?? 'openai_compatible',
          base_url: initial.base_url,
          api_key: '',
          model_name: initial.model_name,
          tushare_token: '',
          acp_agent: initial.acp_config?.agent || 'codex_cli',
          acp_command: initial.acp_config?.command ?? '',
          acp_args: initial.acp_config?.args?.join('\n') ?? '',
          acp_cwd: initial.acp_config?.cwd ?? '',
          acp_timeout_seconds: initial.acp_config?.timeout_seconds || 120,
          acp_auto_approve: initial.acp_config?.auto_approve ?? false,
          acp_model: initial.acp_config?.model ?? '',
          acp_thought_level: initial.acp_config?.thought_level ?? '',
        }
      : undefined,
  })

  const provider = useWatch({ control: form.control, name: 'provider' })
  const acpAgent = useWatch({ control: form.control, name: 'acp_agent' })
  const acpCommand = useWatch({ control: form.control, name: 'acp_command' })
  const acpArgs = useWatch({ control: form.control, name: 'acp_args' })
  const acpCwd = useWatch({ control: form.control, name: 'acp_cwd' })

  const submit = form.handleSubmit((values) => {
    const update: AIConfigUpdate =
      values.provider === 'openai_compatible'
        ? {
            provider: values.provider,
            base_url: values.base_url,
            api_key: values.api_key || undefined,
            model_name: values.model_name,
            tushare_token: values.tushare_token || undefined,
          }
        : {
            provider: values.provider,
            acp_config:
              values.acp_agent === 'custom'
                ? {
                    agent: values.acp_agent,
                    command: values.acp_command,
                    args: values.acp_args.split('\n').map((arg) => arg.trim()).filter(Boolean),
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
          }
    return onSave(update)
  })

  // Probe ACP options (model / thought_level) so the dropdowns can be populated.
  const probeState = useProbe(provider, acpAgent, acpCommand, acpArgs, acpCwd)

  const modelOption = probeState.options.find((o) => o.category === 'model')
  const thoughtOption = probeState.options.find((o) => o.category === 'thought_level')

  const prevAgentRef = useRef<string | undefined>(undefined)
  useEffect(() => {
    if (provider !== 'acp' || !acpAgent) return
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
    probeState.run()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [provider, acpAgent])

  const apiKeySet = initial?.api_key_set
  const tushareSet = initial?.tushare_token_set
  const isAPIProvider = provider === 'openai_compatible'
  const isACPProvider = provider === 'acp'
  const isCustomACP = isACPProvider && acpAgent === 'custom'

  return (
    <form onSubmit={submit} className="grid grid-cols-1 gap-4 md:grid-cols-2">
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
              <Input id="acp_thought_level" placeholder="留空 = agent 默认" {...form.register('acp_thought_level')} />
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
        <Button type="submit" disabled={saving}>
          {saving ? '保存中…' : '保存'}
        </Button>
        {isACPProvider && (
          <Button type="button" variant="outline" onClick={() => probeState.run()} disabled={probeState.isPending}>
            {probeState.isPending ? '探测中…' : '重新探测'}
          </Button>
        )}
        {saved && <span className="text-sm text-emerald-600">已保存</span>}
        {saveError && <span className="text-sm text-destructive">保存失败</span>}
        {isACPProvider && probeState.isError && (
          <span className="text-xs text-destructive">探测失败，可在下方手动输入模型与思考程度</span>
        )}
      </div>
    </form>
  )
}

// useProbe wraps the ACP option probe with simple local state (no react-query, so
// the component is self-contained and reusable in dialogs).
function useProbe(provider: string, agent: string, command: string, args: string, cwd: string) {
  const [options, setOptions] = useState<ACPProbedOption[]>([])
  const [isPending, setIsPending] = useState(false)
  const [isError, setIsError] = useState(false)
  const run = () => {
    if (provider !== 'acp' || !agent) return
    setIsPending(true)
    setIsError(false)
    probeACPOptions({
      agent: (agent || 'codex_cli') as never,
      command: agent === 'custom' ? command : '',
      args: agent === 'custom' ? args.split('\n').map((a) => a.trim()).filter(Boolean) : [],
      cwd: agent === 'custom' ? cwd : '',
    })
      .then((opts) => setOptions(opts))
      .catch(() => {
        setOptions([])
        setIsError(true)
      })
      .finally(() => setIsPending(false))
  }
  return { options, isPending, isError, run }
}
