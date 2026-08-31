/**
 * Unreferenced (checked 2026-08-17): global settings live in SettingsPage and
 * per-account AI config in AccountsPage; nothing imports this file. Left in
 * place rather than deleted because it is not mine to remove and it costs
 * nothing — it is not in any bundle, having no importer. Delete it if the next
 * settings change would otherwise have to be made here too.
 */
import type { AIConfig } from '../types'

type ConfigPanelProps = {
  config: AIConfig
  onChange: (config: AIConfig) => void
  onSave: () => void
}

export function ConfigPanel({ config, onChange, onSave }: ConfigPanelProps) {
  return (
    <section className="rounded-lg border border-border bg-card p-5 shadow-xs">
      <div className="mb-4 flex items-center justify-between gap-4">
        <div>
          <h2 className="text-lg font-semibold text-foreground">系统配置</h2>
          <p className="mt-1 text-sm text-muted-foreground">API Key 仅保存于当前浏览器 localStorage，请勿在共享设备使用。</p>
        </div>
        <button
          type="button"
          onClick={onSave}
          className="rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90"
        >
          保存
        </button>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <label className="block text-sm font-medium text-foreground/80">
          API Base URL
          <input
            type="text"
            className="mt-1 w-full rounded-md border border-input px-3 py-2 text-sm outline-hidden focus:border-ring max-md:text-base"
            value={config.base_url}
            onChange={(event) => onChange({ ...config, base_url: event.target.value })}
            placeholder="https://api.openai.com/v1"
          />
        </label>
        <label className="block text-sm font-medium text-foreground/80">
          API Key
          <input
            type="password"
            className="mt-1 w-full rounded-md border border-input px-3 py-2 text-sm outline-hidden focus:border-ring max-md:text-base"
            value={config.api_key}
            onChange={(event) => onChange({ ...config, api_key: event.target.value })}
          />
        </label>
        <label className="block text-sm font-medium text-foreground/80">
          Model Name
          <input
            type="text"
            className="mt-1 w-full rounded-md border border-input px-3 py-2 text-sm outline-hidden focus:border-ring max-md:text-base"
            value={config.model_name}
            onChange={(event) => onChange({ ...config, model_name: event.target.value })}
          />
        </label>
        <label className="block text-sm font-medium text-foreground/80">
          TuShare Token
          <input
            type="password"
            className="mt-1 w-full rounded-md border border-input px-3 py-2 text-sm outline-hidden focus:border-ring max-md:text-base"
            value={config.tushare_token}
            onChange={(event) => onChange({ ...config, tushare_token: event.target.value })}
            placeholder="可选，A 股/ETF 数据源"
          />
        </label>
      </div>
    </section>
  )
}
