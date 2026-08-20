// 框架无关的会话 token 存储：axios 拦截器、SSE、裸 fetch 都从这里取 token，
// React 侧通过 subscribeToken 订阅变化（见 auth-context 的 useAuthToken）。
const STORAGE_KEY = 'market.auth.token'

function readInitial(): string | null {
  try {
    return localStorage.getItem(STORAGE_KEY)
  } catch {
    return null
  }
}

let token: string | null = readInitial()
const listeners = new Set<() => void>()

export function getToken(): string | null {
  return token
}

export function setToken(next: string | null): void {
  token = next
  // A ticket belongs to the session that minted it: keeping one across a token change
  // would hand the next account the previous one's download credential.
  clearTicket()
  try {
    if (next) localStorage.setItem(STORAGE_KEY, next)
    else localStorage.removeItem(STORAGE_KEY)
  } catch {
    // 隐私模式等场景下 localStorage 不可用，内存态仍然生效
  }
  listeners.forEach((l) => l())
}

export function clearToken(): void {
  setToken(null)
}

// useSyncExternalStore 兼容签名：listener 无参。
export function subscribeToken(listener: () => void): () => void {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

/**
 * A short-lived credential for requests that cannot set an Authorization header.
 *
 * EventSource cannot set headers, and a browser download has to be a plain URL. Those
 * used to carry the session token as a query parameter — and nginx writes the full
 * request line into its access log, so every export left a live thirty-day credential
 * in a plaintext file. A ticket is good for two minutes and cannot administer
 * anything.
 */
let ticket = ''
let ticketExpiresAt = 0
let inFlight: Promise<string> | null = null

/** Renew this far before expiry, so a slow download does not start on a dead ticket. */
const TICKET_RENEW_MS = 30_000

/** Dropped on logout with the session, or the next account would inherit it. */
export function clearTicket(): void {
  ticket = ''
  ticketExpiresAt = 0
  inFlight = null
}

/**
 * ensureTicket returns a usable ticket, fetching one if the current one is missing or
 * nearly expired. Concurrent callers share one request.
 */
export async function ensureTicket(): Promise<string> {
  if (ticket && Date.now() < ticketExpiresAt - TICKET_RENEW_MS) return ticket
  if (inFlight) return inFlight
  const base = import.meta.env.VITE_API_BASE_URL ?? '/api'
  inFlight = (async () => {
    try {
      const res = await fetch(`${base}/stream-tickets`, {
        method: 'POST',
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      })
      if (!res.ok) throw new Error(String(res.status))
      const body = (await res.json()) as { ticket: string; expires_at: string }
      ticket = body.ticket
      ticketExpiresAt = new Date(body.expires_at).getTime()
      return ticket
    } finally {
      inFlight = null
    }
  })()
  return inFlight
}

/** Appends a ticket to a URL. The ticket is already URL-safe by construction. */
export function withTicket(url: string, value: string): string {
  if (!value) return url
  const sep = url.includes('?') ? '&' : '?'
  return `${url}${sep}ticket=${value}`
}

/**
 * Starts a browser download for an API path, fetching a ticket first.
 *
 * A temporary anchor rather than location.assign: the latter navigates away if the
 * response turns out not to be an attachment, which would lose whatever page the user
 * was on.
 */
export async function openDownload(url: string): Promise<void> {
  const value = await ensureTicket()
  const a = document.createElement('a')
  a.href = withTicket(url, value)
  a.rel = 'noopener'
  document.body.appendChild(a)
  a.click()
  a.remove()
}
