import { useCallback, useEffect, useMemo, useReducer } from 'react'
import type { ReactNode } from 'react'
import { toast } from 'sonner'
import type { AnalyzeRequest, Task } from '@/types'
import {
  cancelTask,
  clearFinishedTasks,
  clearTask,
  enqueueIndustryRecommendation,
  enqueuePortfolioAnalysis,
  enqueueQuickAnalysis,
  enqueueRecommendation,
  fetchTasks,
  retryTask,
} from '@/lib/task-api'
import { ensureTicket, withTicket } from '@/lib/auth-token'
import { TaskCenterContext } from './task-center-context'
import { useAuthToken } from './auth-context'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? '/api'

type State = Record<string, Task>
type Action =
  | { type: 'snapshot'; tasks: Task[] }
  | { type: 'upsert'; task: Task }
  | { type: 'remove'; id: string }

function reducer(state: State, action: Action): State {
  switch (action.type) {
    case 'snapshot': {
      const next: State = {}
      for (const t of action.tasks) next[t.id] = t
      return next
    }
    case 'upsert':
      return { ...state, [action.task.id]: action.task }
    case 'remove': {
      const next = { ...state }
      delete next[action.id]
      return next
    }
  }
}

const TERMINAL = new Set(['succeeded', 'failed', 'canceled'])

export function TaskCenterProvider({ children }: { children: ReactNode }) {
  const [state, dispatch] = useReducer(reducer, {})
  const token = useAuthToken()

  useEffect(() => {
    // 未登录时不连任务流，避免持续 401 重连；登录/登出会触发重新建连或断开。
    if (!token) {
      dispatch({ type: 'snapshot', tasks: [] })
      return
    }
    let closed = false
    const loadSnapshot = () => {
      fetchTasks()
        .then((tasks) => {
          if (!closed) dispatch({ type: 'snapshot', tasks })
        })
        .catch(() => {})
    }
    loadSnapshot()

    // EventSource cannot set an Authorization header, so the stream carries a
    // short-lived ticket. Fetching it is async, which means the connection is opened
    // after this effect body returns — hence the mutable handle and the `closed`
    // guard, so an unmount during the fetch still closes what it opened.
    let es: EventSource | null = null
    void ensureTicket()
      .then((ticket) => {
        if (closed) return
        es = new EventSource(withTicket(`${API_BASE}/tasks/stream`, ticket))
        attach(es)
      })
      .catch(() => {
        // No ticket means no live stream; the polled snapshot above still populates
        // the task centre, so this degrades rather than breaks.
      })

    function attach(es: EventSource) {
    es.addEventListener('snapshot', (e) => {
      dispatch({ type: 'snapshot', tasks: JSON.parse((e as MessageEvent).data).tasks ?? [] })
    })
    es.addEventListener('task', (e) => {
      const task = JSON.parse((e as MessageEvent).data) as Task
      dispatch({ type: 'upsert', task })
      if (TERMINAL.has(task.status)) {
        if (task.status === 'succeeded') toast.success(`${task.label}完成`)
        else if (task.status === 'failed') toast.error(`${task.label}失败：${task.error ?? ''}`)
        else if (task.status === 'canceled') toast(`${task.label}已取消`)
      }
    })
    es.addEventListener('removed', (e) => {
      dispatch({ type: 'remove', id: JSON.parse((e as MessageEvent).data).id })
    })
    es.addEventListener('open', loadSnapshot) // resync after reconnect
    }

    return () => {
      closed = true
      es?.close()
    }
  }, [token])

  const tasks = useMemo(
    () => Object.values(state).sort((a, b) => b.created_at - a.created_at),
    [state],
  )
  const getTask = useCallback(
    (id: string | null | undefined) => (id ? state[id] : undefined),
    [state],
  )

  const value = useMemo(
    () => ({
      tasks,
      enqueuePortfolioAnalysis,
      enqueueRecommendation,
      enqueueIndustryRecommendation,
      enqueueQuickAnalysis: (request: AnalyzeRequest) => enqueueQuickAnalysis(request),
      getTask,
      cancel: cancelTask,
      retry: retryTask,
      clear: clearTask,
      clearFinished: clearFinishedTasks,
    }),
    [tasks, getTask],
  )

  return <TaskCenterContext.Provider value={value}>{children}</TaskCenterContext.Provider>
}
