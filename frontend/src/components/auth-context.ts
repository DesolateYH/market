import { createContext, useContext, useSyncExternalStore } from 'react'
import type { AuthUser } from '@/lib/auth-api'
import { getToken, subscribeToken } from '@/lib/auth-token'

export type AuthStatus = 'loading' | 'authenticated' | 'unauthenticated'

export type AuthContextValue = {
  user: AuthUser | null
  status: AuthStatus
  login: (username: string, password: string) => Promise<void>
  logout: () => Promise<void>
}

export const AuthContext = createContext<AuthContextValue | null>(null)

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}

// 直接订阅 token 存储，不依赖 AuthContext —— 供 TaskCenterProvider 等
// 需要感知登录态但不在 AuthProvider 之下的场景使用。
export function useAuthToken(): string | null {
  return useSyncExternalStore(subscribeToken, getToken, getToken)
}
