import { createClient } from './http'

const client = createClient(30_000)

export type NewsItem = {
  id: string
  title: string
  summary?: string
  url: string
  source_key: string
  source_label: string
  category: string
  published_at: number
  fetched_at: number
}

export type NewsSource = { key: string; label: string }

export type NewsFilters = { sources: NewsSource[]; categories: string[] }

export type ListNewsParams = { source?: string; category?: string; limit?: number }

export async function listNews(params: ListNewsParams = {}): Promise<NewsItem[]> {
  return (await client.get<{ items: NewsItem[] }>('/news', { params })).data.items
}

export async function listNewsFilters(): Promise<NewsFilters> {
  return (await client.get<NewsFilters>('/news/sources')).data
}

export type RefreshNewsResult = { fetched: number; warnings: string[] }

/** Admin-only: trigger an immediate fetch of all news sources. */
export async function refreshNews(): Promise<RefreshNewsResult> {
  return (await client.post<RefreshNewsResult>('/news/refresh')).data
}
