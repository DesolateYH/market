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

// SSE（EventSource 无法设请求头）与 <a> 直链下载只能把 token 放在查询参数里，
// 后端 bearerToken() 支持从 access_token 查询参数读取。
export function withAccessToken(url: string): string {
  if (!token) return url
  const sep = url.includes('?') ? '&' : '?'
  return `${url}${sep}access_token=${encodeURIComponent(token)}`
}
