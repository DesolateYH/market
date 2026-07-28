import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ListChecks, Loader2, X, RotateCcw, Ban } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useTaskCenter } from './task-center-context'
import type { Task } from '@/types'

function resultPath(t: Task): string | null {
  if (!t.result_run_id && t.type !== 'recommendation') return null
  if (t.type === 'recommendation') return t.portfolio_id ? `/portfolios/${t.portfolio_id}` : null
  if (t.type === 'portfolio_analysis') return `/portfolios/${t.portfolio_id}/runs/${t.result_run_id}`
  // An industry run id is not an analysis run id: /runs/:id would 404. The
  // fund page reselects the newest succeeded run itself.
  if (t.type === 'industry_recommendation') return '/fund-discovery'
  return `/runs/${t.result_run_id}` // quick_analysis
}

const STATUS_LABEL: Record<Task['status'], string> = {
  queued: '排队中',
  running: '进行中',
  succeeded: '已完成',
  failed: '失败',
  canceled: '已取消',
}

export function TaskCenter() {
  const { tasks, cancel, retry, clear, clearFinished } = useTaskCenter()
  const [open, setOpen] = useState(false)
  const navigate = useNavigate()

  const active = tasks.filter((t) => t.status === 'running' || t.status === 'queued').length
  if (tasks.length === 0) return null

  return (
    <div className="fixed bottom-4 right-4 z-50 w-80 max-w-[calc(100vw-2rem)]">
      {open && (
        <div className="mb-2 max-h-[60vh] overflow-auto rounded-lg border border-border bg-card shadow-lg">
          <div className="flex items-center justify-between border-b border-border px-3 py-2 text-sm font-medium">
            <span>任务</span>
            <button
              className="text-xs text-muted-foreground hover:text-foreground"
              onClick={() => clearFinished()}
            >
              清除已完成
            </button>
          </div>
          <ul className="divide-y divide-border">
            {tasks.map((t) => {
              const path = resultPath(t)
              return (
                <li key={t.id} className="px-3 py-2 text-sm">
                  <div className="flex items-center justify-between gap-2">
                    <button
                      className={cn('truncate text-left', path && 'hover:underline')}
                      disabled={!path}
                      onClick={() => path && navigate(path)}
                    >
                      {t.label}
                    </button>
                    <span className="shrink-0 text-xs text-muted-foreground">{STATUS_LABEL[t.status]}</span>
                  </div>
                  {(t.status === 'running' || t.status === 'queued') && (
                    <div className="mt-1 flex items-center gap-2 text-xs text-muted-foreground">
                      {t.status === 'running' && <Loader2 className="h-3 w-3 animate-spin" />}
                      <span className="truncate">
                        {t.stage_message || (t.total ? `${t.current}/${t.total}` : '处理中…')}
                      </span>
                    </div>
                  )}
                  {t.status === 'failed' && t.error && (
                    <p className="mt-1 truncate text-xs text-destructive">{t.error}</p>
                  )}
                  <div className="mt-1 flex gap-3 text-xs">
                    {(t.status === 'running' || t.status === 'queued') && (
                      <button
                        className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground"
                        onClick={() => cancel(t.id)}
                      >
                        <Ban className="h-3 w-3" />
                        取消
                      </button>
                    )}
                    {t.can_retry && (
                      <button
                        className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground"
                        onClick={() => retry(t.id)}
                      >
                        <RotateCcw className="h-3 w-3" />
                        重试
                      </button>
                    )}
                    {(t.status === 'succeeded' || t.status === 'failed' || t.status === 'canceled') && (
                      <button
                        className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground"
                        onClick={() => clear(t.id)}
                      >
                        <X className="h-3 w-3" />
                        清除
                      </button>
                    )}
                  </div>
                </li>
              )
            })}
          </ul>
        </div>
      )}
      <button
        onClick={() => setOpen((v) => !v)}
        className="ml-auto flex items-center gap-2 rounded-full border border-border bg-card px-4 py-2 text-sm shadow-lg hover:bg-accent"
      >
        {active > 0 ? (
          <Loader2 className="h-4 w-4 animate-spin text-primary" />
        ) : (
          <ListChecks className="h-4 w-4" />
        )}
        <span>任务</span>
        {active > 0 && (
          <span className="rounded-full bg-primary px-1.5 text-xs text-primary-foreground">{active}</span>
        )}
      </button>
    </div>
  )
}
