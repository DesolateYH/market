import { Plus, Trash2 } from 'lucide-react'

import type { InformationSource, InformationSourceType, SourceConfig } from '../types'

type SourceConfigPanelProps = {
  sourceConfig: SourceConfig
  onChange: (sourceConfig: SourceConfig) => void
}

const sourceTypeLabels: Record<InformationSourceType, string> = {
  market_quote: '行情',
  web_url: '网页 URL',
  rss_feed: 'RSS',
  openai_web_search: 'OpenAI Web Search',
}

export function SourceConfigPanel({ sourceConfig, onChange }: SourceConfigPanelProps) {
  const updateSource = (index: number, patch: Partial<InformationSource>) => {
    onChange({
      ...sourceConfig,
      information_sources: sourceConfig.information_sources.map((source, currentIndex) =>
        currentIndex === index ? { ...source, ...patch } : source,
      ),
    })
  }

  const addSource = () => {
    const nextIndex = sourceConfig.information_sources.length + 1
    onChange({
      ...sourceConfig,
      information_sources: [
        ...sourceConfig.information_sources,
        {
          id: `custom-${Date.now()}`,
          name: `自定义来源 ${nextIndex}`,
          type: 'web_url',
          enabled: true,
          url: '',
          priority: nextIndex * 10,
          max_items: 3,
          timeout_seconds: 8,
        },
      ],
    })
  }

  const removeSource = (index: number) => {
    onChange({
      ...sourceConfig,
      information_sources: sourceConfig.information_sources.filter((_, currentIndex) => currentIndex !== index),
    })
  }

  return (
    <details className="rounded-lg border border-border bg-card p-5 shadow-sm">
      <summary className="cursor-pointer select-none text-lg font-semibold text-foreground">
        AI 信息源（高级）
      </summary>
      <p className="mt-1 text-sm text-muted-foreground">配置报告生成时可读取的行情、网页、RSS 和 OpenAI Web Search 来源。</p>

      <div className="mt-4 flex items-center justify-end">
        <button
          type="button"
          onClick={addSource}
          className="inline-flex items-center gap-1 rounded-md border border-input px-3 py-2 text-sm font-medium text-foreground/80 hover:bg-accent"
        >
          <Plus size={16} />
          新增
        </button>
      </div>

      <label className="mb-4 mt-3 flex items-center gap-2 text-sm text-foreground/80">
        <input
          type="checkbox"
          checked={sourceConfig.market_quotes_enabled}
          onChange={(event) => onChange({ ...sourceConfig, market_quotes_enabled: event.target.checked })}
        />
        启用持仓行情源 EastMoney / Yahoo / TuShare
      </label>

      <div className="space-y-4">
        {sourceConfig.information_sources.map((source, index) => (
          <div key={source.id} className="rounded-lg border border-border p-4">
            <div className="mb-3 grid grid-cols-[auto_minmax(0,1fr)_140px_40px] items-center gap-2">
              <input
                type="checkbox"
                checked={source.enabled}
                onChange={(event) => updateSource(index, { enabled: event.target.checked })}
                aria-label={`${source.name} 启用状态`}
              />
              <input
                type="text"
                value={source.name}
                onChange={(event) => updateSource(index, { name: event.target.value })}
                className="min-w-0 rounded-md border border-input bg-background px-3 py-2 text-sm outline-none focus:border-ring"
                placeholder="来源名称"
              />
              <select
                value={source.type}
                onChange={(event) => updateSource(index, { type: event.target.value as InformationSourceType })}
                className="rounded-md border border-input bg-background px-3 py-2 text-sm outline-none focus:border-ring"
              >
                {Object.entries(sourceTypeLabels)
                  .filter(([type]) => type !== 'market_quote')
                  .map(([type, label]) => (
                    <option key={type} value={type}>
                      {label}
                    </option>
                  ))}
              </select>
              <button
                type="button"
                aria-label="删除信息源"
                onClick={() => removeSource(index)}
                className="inline-flex h-10 w-10 items-center justify-center rounded-md text-destructive hover:bg-destructive/10"
              >
                <Trash2 size={16} />
              </button>
            </div>

            {source.type === 'openai_web_search' ? (
              <input
                type="text"
                value={source.query ?? ''}
                onChange={(event) => updateSource(index, { query: event.target.value })}
                className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm outline-none focus:border-ring"
                placeholder="搜索问题，如 latest market news for portfolio holdings"
              />
            ) : (
              <input
                type="url"
                value={source.url ?? ''}
                onChange={(event) => updateSource(index, { url: event.target.value })}
                className="w-full rounded-md border border-input bg-background px-3 py-2 text-sm outline-none focus:border-ring"
                placeholder="https://example.com/news 或 RSS URL"
              />
            )}
          </div>
        ))}
      </div>
    </details>
  )
}
