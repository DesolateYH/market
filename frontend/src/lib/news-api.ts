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

export type ListNewsParams = { source?: string; category?: string; q?: string; limit?: number }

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

export type DigestSentiment = 'positive' | 'negative' | 'neutral'

export type IndustryImpact = {
  industry: string
  sentiment: DigestSentiment
  impact: string
  articles: string[]
}

export type NewsDigest = {
  id: string
  window_from: number
  window_to: number
  article_count: number
  summary: string
  industries: IndustryImpact[]
  model: string
  status: 'completed' | 'failed'
  warnings: string[]
  created_at: string
  error_message?: string
}

export async function getNewsDigest(): Promise<NewsDigest | null> {
  return (await client.get<{ digest: NewsDigest | null }>('/news/digest')).data.digest
}

export type RefreshDigestResult = { id: string; skipped: boolean }

/** Admin-only: generate a digest now. skipped=true when there was nothing to
 * summarise (no new articles) or the global digest AI isn't configured. */
export async function refreshNewsDigest(): Promise<RefreshDigestResult> {
  return (await client.post<RefreshDigestResult>('/news/digest/refresh')).data
}

export async function listNewsDigests(limit = 20): Promise<NewsDigest[]> {
  return (await client.get<{ items: NewsDigest[] }>('/news/digests', { params: { limit } })).data.items
}

/** News mentioning one of the signed-in user's holdings, newest first.
 * Pass a portfolio id to narrow it to that book. */
export async function listRelevantNews(limit = 20, portfolioId?: string): Promise<NewsItem[]> {
  const params = { limit, portfolio_id: portfolioId || undefined }
  return (await client.get<{ items: NewsItem[] }>('/news/relevant', { params })).data.items
}
