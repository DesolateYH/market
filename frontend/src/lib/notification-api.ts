import { createClient } from './http'

const client = createClient(30_000)

export type Notification = {
  id: string
  kind: 'alert' | 'system'
  severity: 'info' | 'warning' | 'critical'
  title: string
  body_md: string
  /** Producer-specific context (rule/portfolio/digest ids) used for deep links. */
  payload?: { portfolio_id?: string; rule_id?: string; digest_id?: string }
  read_at?: string
  created_at: string
}

export async function listNotifications(unreadOnly = false, limit = 50): Promise<Notification[]> {
  return (await client.get<Notification[]>('/notifications', { params: { unread: unreadOnly, limit } })).data
}
export async function unreadCount(): Promise<number> {
  return (await client.get<{ count: number }>('/notifications/unread-count')).data.count
}
export async function markRead(id: string): Promise<void> {
  await client.post(`/notifications/${id}/read`)
}
export async function markAllRead(): Promise<void> {
  await client.post('/notifications/mark-all-read')
}
export async function deleteNotification(id: string): Promise<void> {
  await client.delete(`/notifications/${id}`)
}
