import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ListChecks, Loader2, X, RotateCcw, Ban } from 'lucide-react'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { getApiErrorMessage } from '@/lib/api'
import { useTaskCenter } from './task-center-context'
import type { Task } from '@/types'
import { InlineEmpty } from '@/components/states'
import { useDismissOnEscape } from '@/mobile/dismissable-layer'

function resultPath(t: Task): string | null {
  if (!t.result_run_id && t.type !== 'recommendation') return null
  // The detail page opens on 总览 by default; a finished recommendation run
  // lives under its own tab, so land there instead of one click short.
  if (t.type === 'recommendation') return t.portfolio_id ? `/portfolios/${t.portfolio_id}?tab=recommendations` : null
  if (t.type === 'portfolio_analysis') return `/portfolios/${t.portfolio_id}/runs/${t.result_run_id}`
  // An industry run id is not an analysis run id: /runs/:id would 404. The
  // fund page reselects the newest succeeded run itself.
  if (t.type === 'industry_recommendation') return '/fund-discovery'
  // A screenshot import's result id is a preview, not a run, and it is only
  // meaningful inside the form that started it — which picks it back up itself,
  // including after a reload. There is nowhere to send someone from here.
  if (t.type === 'portfolio_import') return null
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
  // Which actions are in flight, so a button says so instead of looking dead.
  const [pending, setPending] = useState<ReadonlySet<string>>(new Set())
  const navigate = useNavigate()

  // Escape closes it, like every other layer in the app — and that is also how
  // the Android back gesture closes the topmost one. This panel could be closed
  // by neither: a back swipe navigated the page away while 取消 / 重试 stayed on
  // screen over the new one.
  useDismissOnEscape(open, () => setOpen(false))

  const active = tasks.filter((t) => t.status === 'running' || t.status === 'queued').length

  // These all hit the API and can fail; without this the rejection was swallowed
  // and the button looked like it did nothing.
  const run = (key: string, op: () => Promise<unknown>) => {
    setPending((p) => new Set(p).add(key))
    op()
      .catch((e: unknown) => toast.error(getApiErrorMessage(e)))
      .finally(() =>
        setPending((p) => {
          const next = new Set(p)
          next.delete(key)
          return next
        }),
      )
  }

  return (
    // Lifted clear of the phone's bottom bar, which owns the last 3.5rem plus
    // the gesture area. At bottom-4 the panel sat on top of the nav.
    <div className="fixed bottom-4 right-4 z-50 w-80 max-w-[calc(100vw-2rem)] max-md:bottom-[calc(4.5rem+var(--sa-bottom))]">
      {open && (
        // data-back-dismissable: it has no role and no Radix data-state, so
        // this is how the back gesture knows there is a layer to close first.
        <div
          data-back-dismissable
          // dvh rather than vh, for the reason dialog.tsx spells out: on a phone
          // 100vh is the large viewport — the height once the address bar has
          // scrolled away — so 60vh was more than 60% of what you can actually
          // see while the bar is still up, which is the state you open this in.
          //
          // overscroll-contain because this is not a Radix modal: nothing locks
          // the body, so a flick that hit the end of the task list handed the
          // rest of itself to the page underneath and scrolled that away, with
          // 取消 / 重试 left floating over whatever came into view.
          className="mb-2 max-h-[60dvh] overflow-auto overscroll-contain rounded-lg border border-border bg-card shadow-lg"
        >
          <div className="flex items-center justify-between border-b border-border px-3 py-2 text-sm font-medium">
            <span>任务</span>
            {tasks.length > 0 && (
              <button
                // max-md:min-h-11: bare text is about 20px tall, and this panel
                // is the only place on a phone where these actions exist. min-h
                // rather than h so a wrapped label at a large system font size
                // grows the button instead of spilling out of it.
                className="inline-flex items-center text-xs text-muted-foreground hover:text-foreground disabled:opacity-50 max-md:min-h-11"
                disabled={pending.has('clear-finished')}
                onClick={() => run('clear-finished', () => clearFinished())}
              >
                清除已完成
              </button>
            )}
          </div>
          {tasks.length === 0 && (
            <InlineEmpty className="px-3 py-4" hint="暂无进行中的任务。分析、截图导入这类后台任务会显示在这里。" />
          )}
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
                  {/* max-md:min-h-11 on each: cancelling a running analysis is
                      what this panel is for, and on a phone it meant hitting a
                      20px line of text. Desktop keeps the text-sized target —
                      a pointer is one pixel wide. */}
                  <div className="mt-1 flex gap-3 text-xs">
                    {(t.status === 'running' || t.status === 'queued') && (
                      <button
                        className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground disabled:opacity-50 max-md:min-h-11"
                        disabled={pending.has(`cancel:${t.id}`)}
                        onClick={() => run(`cancel:${t.id}`, () => cancel(t.id))}
                      >
                        <Ban className="h-3 w-3" />
                        取消
                      </button>
                    )}
                    {t.can_retry && (
                      <button
                        className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground disabled:opacity-50 max-md:min-h-11"
                        disabled={pending.has(`retry:${t.id}`)}
                        onClick={() => run(`retry:${t.id}`, () => retry(t.id))}
                      >
                        <RotateCcw className="h-3 w-3" />
                        重试
                      </button>
                    )}
                    {(t.status === 'succeeded' || t.status === 'failed' || t.status === 'canceled') && (
                      <button
                        className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground disabled:opacity-50 max-md:min-h-11"
                        disabled={pending.has(`clear:${t.id}`)}
                        onClick={() => run(`clear:${t.id}`, () => clear(t.id))}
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
