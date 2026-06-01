import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 30_000,
})

export type WatchlistItem = { code: string; note: string }
export type Watchlist = {
  id: string
  name: string
  items: WatchlistItem[]
  created_at: string
  updated_at: string
}
export type WatchlistInput = { name: string; items: WatchlistItem[] }

export async function listWatchlists(): Promise<Watchlist[]> {
  return (await client.get<Watchlist[]>('/watchlists')).data
}
export async function createWatchlist(input: WatchlistInput): Promise<{ id: string }> {
  return (await client.post<{ id: string }>('/watchlists', input)).data
}
export async function updateWatchlist(id: string, input: WatchlistInput): Promise<void> {
  await client.put(`/watchlists/${id}`, input)
}
export async function deleteWatchlist(id: string): Promise<void> {
  await client.delete(`/watchlists/${id}`)
}
