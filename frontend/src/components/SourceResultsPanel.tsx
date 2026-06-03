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
    <section className="rounded-lg border border-slate-200 bg-white p-5 shadow-sm">
      <h2 className="text-lg font-semibold text-slate-950">本次信息源</h2>
      <div className="mt-3 space-y-3">
        {sourceResults.map((sourceResult) => (
          <div key={`${sourceResult.id}-${sourceResult.status}`} className="rounded-md border border-slate-200 p-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <p className="font-medium text-slate-900">{sourceResult.name}</p>
                <p className="text-xs text-slate-500">{sourceResult.type}</p>
              </div>
              <span className="rounded-full bg-slate-100 px-2 py-1 text-xs text-slate-700">{statusLabel[sourceResult.status]}</span>
            </div>
            {sourceResult.summary ? <p className="mt-2 line-clamp-3 text-sm text-slate-600">{sourceResult.summary}</p> : null}
            {sourceResult.error ? <p className="mt-2 text-sm text-red-600">{sourceResult.error}</p> : null}
            {sourceResult.url ? (
              <a href={sourceResult.url} target="_blank" rel="noreferrer" className="mt-2 inline-block text-xs text-indigo-600">
                {sourceResult.url}
              </a>
            ) : null}
          </div>
        ))}
      </div>
    </section>
  )
}
