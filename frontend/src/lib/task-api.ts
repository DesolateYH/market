import type { AnalyzeRequest, Task } from '../types'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? '/api'

async function postJSON<T>(path: string, body?: unknown): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? '{}' : JSON.stringify(body),
  })
  if (!res.ok) {
    const data = await res.json().catch(() => null)
    throw new Error(data?.message ?? data?.error ?? `请求失败 (${res.status})`)
  }
  if (res.status === 204) return {} as T
  const data = await res.json().catch(() => null)
  return (data ?? {}) as T
}

export async function enqueuePortfolioAnalysis(id: string, label?: string): Promise<string> {
  const { task_id } = await postJSON<{ task_id: string }>(`/portfolios/${id}/analyze/async`, { label })
  return task_id
}

export async function enqueueRecommendation(id: string, label?: string): Promise<string> {
  const { task_id } = await postJSON<{ task_id: string }>(`/portfolios/${id}/recommendations/async`, { label })
  return task_id
}

export async function enqueueQuickAnalysis(request: AnalyzeRequest): Promise<string> {
  const { task_id } = await postJSON<{ task_id: string }>(`/portfolio/analyze/async`, request)
  return task_id
}

export async function fetchTasks(): Promise<Task[]> {
  const res = await fetch(`${API_BASE}/tasks`)
  if (!res.ok) throw new Error(`请求失败 (${res.status})`)
  const data = await res.json()
  return (data.tasks ?? []) as Task[]
}

export async function cancelTask(id: string): Promise<void> {
  await postJSON(`/tasks/${id}/cancel`)
}

export async function retryTask(id: string): Promise<string> {
  const { task_id } = await postJSON<{ task_id: string }>(`/tasks/${id}/retry`)
  return task_id
}

export async function clearTask(id: string): Promise<void> {
  await fetch(`${API_BASE}/tasks/${id}`, { method: 'DELETE' })
}

export async function clearFinishedTasks(): Promise<void> {
  await postJSON(`/tasks/clear-finished`)
}
