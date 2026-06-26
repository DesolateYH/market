import { createClient } from './http'

export type LoginEventType = 'login_success' | 'login_failure' | 'logout'

export type LoginEvent = {
  id: string
  userId: string | null
  userName: string | null
  eventType: LoginEventType
  ip: string
  userAgent: string
  createdAt: string
}

export type ListLoginEventsParams = {
  userId?: string
  onlyFailures?: boolean
  from?: string
  to?: string
  limit: number
  offset: number
}

const client = createClient(15_000)

export async function listLoginEvents(
  params: ListLoginEventsParams,
): Promise<{ items: LoginEvent[]; total: number }> {
  const query: Record<string, string> = {
    limit: String(params.limit),
    offset: String(params.offset),
  }
  if (params.userId) query.user_id = params.userId
  if (params.onlyFailures) query.only_failures = 'true'
  if (params.from) query.from = params.from
  if (params.to) query.to = params.to
  const res = await client.get<{ items: LoginEvent[]; total: number }>('/login-events', {
    params: query,
  })
  return res.data
}
