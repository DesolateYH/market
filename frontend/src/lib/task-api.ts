import type { AnalyzeRequest, Task } from '../types'
import { getToken } from './auth-token'
import { notifyUnauthorized } from './http'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? '/api'

// 给裸 fetch 带上 Bearer token；axios 拦截器只覆盖 axios 实例，这里要手动处理。
function authHeaders(extra?: Record<string, string>): Record<string, string> {
  const headers: Record<string, string> = { ...(extra ?? {}) }
  const token = getToken()
  if (token) headers.Authorization = `Bearer ${token}`
  return headers
}

async function authedFetch(path: string, init?: RequestInit): Promise<Response> {
  const res = await fetch(`${API_BASE}${path}`, {
    ...init,
    headers: authHeaders(init?.headers as Record<string, string> | undefined),
  })
  if (res.status === 401) notifyUnauthorized()
  return res
}

async function postJSON<T>(path: string, body?: unknown): Promise<T> {
  const res = await authedFetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? '{}' : JSON.stringify(body),
  })
  if (!res.ok) {
    const data = await res.json().catch(() => null)
    throw new Error(data?.message ?? data?.error ?? `请求失败 (${res.status})`)
  }
  if (res.status === 204) return {} as T
  // Read the body as text first so an empty body resolves cleanly while a
  // non-empty body that fails to parse surfaces an error instead of silently
  // returning {} (which would hand callers undefined fields).
  const text = await res.text()
  if (text.trim() === '') return {} as T
  try {
    return (JSON.parse(text) ?? {}) as T
  } catch (err) {
    throw new Error(`响应解析失败 (${res.status}): ${(err as Error).message}`, { cause: err })
  }
}

function requireTaskId(payload: { task_id?: string }): string {
  if (!payload.task_id) {
    throw new Error('服务端未返回 task_id，任务可能未成功入队')
  }
  return payload.task_id
}

/** 'debate' runs the analysis as bull → bear → judge: three model calls, three
 *  times the wait. Opt-in per run, never a stored setting. */
export type AnalysisMode = 'standard' | 'debate'

export async function enqueuePortfolioAnalysis(id: string, label?: string, mode?: AnalysisMode): Promise<string> {
  return requireTaskId(await postJSON<{ task_id: string }>(`/portfolios/${id}/analyze/async`, { label, mode }))
}

export async function enqueueRecommendation(id: string, label?: string): Promise<string> {
  return requireTaskId(await postJSON<{ task_id: string }>(`/portfolios/${id}/recommendations/async`, { label }))
}

export async function enqueueQuickAnalysis(request: AnalyzeRequest): Promise<string> {
  return requireTaskId(await postJSON<{ task_id: string }>(`/portfolio/analyze/async`, request))
}

export async function fetchTasks(): Promise<Task[]> {
  const res = await authedFetch('/tasks')
  if (!res.ok) throw new Error(`请求失败 (${res.status})`)
  const data = await res.json()
  return (data.tasks ?? []) as Task[]
}

export async function cancelTask(id: string): Promise<void> {
  await postJSON(`/tasks/${id}/cancel`)
}

export async function retryTask(id: string): Promise<string> {
  return requireTaskId(await postJSON<{ task_id: string }>(`/tasks/${id}/retry`))
}

export async function clearTask(id: string): Promise<void> {
  await authedFetch(`/tasks/${id}`, { method: 'DELETE' })
}

export async function clearFinishedTasks(): Promise<void> {
  await postJSON(`/tasks/clear-finished`)
}

export async function enqueueIndustryRecommendation(industry: string, label?: string): Promise<string> {
  const { task_id } = await postJSON<{ task_id: string }>(`/industry-recommendations/async`, { industry, label })
  return task_id
}
