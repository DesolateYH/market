import { useCallback, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import { fetchMe, login as loginApi, logout as logoutApi } from '@/lib/auth-api'
import type { AuthUser } from '@/lib/auth-api'
import { setToken } from '@/lib/auth-token'
import { AuthContext, useAuthToken } from './auth-context'
import type { AuthContextValue, AuthStatus } from './auth-context'
import { queryClient } from '@/lib/query-client'

// 已校验通过的会话：记录它对应的 token，token 变化时需要重新校验。
type Validated = { token: string; user: AuthUser }

export function AuthProvider({ children }: { children: ReactNode }) {
  const token = useAuthToken()
  const [validated, setValidated] = useState<Validated | null>(null)
  // Token whose validation failed. Without this the status stays 'loading'
  // forever on a non-401 failure (the token survives, so the effect never
  // re-runs) and the app sits on a spinner with no way out.
  const [rejected, setRejected] = useState<string | null>(null)

  // 仅在 token 出现且尚未校验时调用 /auth/me；setState 都发生在异步回调里。
  useEffect(() => {
    if (!token || validated?.token === token || rejected === token) return
    let cancelled = false
    fetchMe()
      .then((user) => {
        if (!cancelled) setValidated({ token, user })
      })
      .catch(() => {
        // 401 已被拦截器清掉 token；其它错误按未登录处理，让用户重新登录，
        // 而不是停在加载态。
        if (!cancelled) setRejected(token)
      })
    return () => {
      cancelled = true
    }
  }, [token, validated, rejected])

  // user / status 均由 token 与校验结果派生，避免在 effect 中同步 setState。
  const user = token && validated?.token === token ? validated.user : null
  const status: AuthStatus = !token || rejected === token ? 'unauthenticated' : user ? 'authenticated' : 'loading'

  const login = useCallback(async (passphrase: string) => {
    const res = await loginApi(passphrase)
    // The QueryClient is a module singleton shared by every page. Whatever the
    // previous session left in it is another account's data — portfolios,
    // holdings, settings — and with a 30s staleTime it would be rendered
    // before any refetch could replace it.
    queryClient.clear()
    setRejected(null)
    setValidated({ token: res.token, user: res.account })
    setToken(res.token)
  }, [])

  const logout = useCallback(async () => {
    try {
      await logoutApi()
    } catch {
      // 即使后端登出失败，本地也要清掉会话。
    }
    queryClient.clear()
    setValidated(null)
    setToken(null)
  }, [])

  const value = useMemo<AuthContextValue>(
    () => ({ user, status, login, logout }),
    [user, status, login, logout],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
