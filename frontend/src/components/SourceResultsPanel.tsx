import type { SourceResult } from '../types'

type SourceResultsPanelProps = {
  sourceResults: SourceResult[]
}

const statusLabel: Record<SourceResult['status'], string> = {
  success: '成功',
  skipped: '跳过',
  failed: '失败',
}

export function SourceResultsPanel({ sourceResults }: SourceResultsPanelProps) {
  if (sourceResults.length === 0) {
    return null
  }

  return (
    <section className="rounded-lg border border-border bg-card p-5 shadow-xs">
      <h2 className="text-lg font-semibold text-foreground">本次信息源</h2>
      <div className="mt-3 space-y-3">
        {sourceResults.map((sourceResult) => (
          <div key={`${sourceResult.id}-${sourceResult.status}`} className="rounded-md border border-border p-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <p className="font-medium text-foreground">{sourceResult.name}</p>
                <p className="text-xs text-muted-foreground">{sourceResult.type}</p>
              </div>
              <span className="rounded-full bg-muted px-2 py-1 text-xs text-foreground/80">{statusLabel[sourceResult.status]}</span>
            </div>
            {sourceResult.summary ? <p className="mt-2 line-clamp-3 text-sm text-muted-foreground">{sourceResult.summary}</p> : null}
            {sourceResult.error ? <p className="mt-2 text-sm text-destructive">{sourceResult.error}</p> : null}
            {sourceResult.url ? (
              <a href={sourceResult.url} target="_blank" rel="noreferrer" className="mt-2 inline-block text-xs text-primary">
                {sourceResult.url}
              </a>
            ) : null}
          </div>
        ))}
      </div>
    </section>
  )
}
