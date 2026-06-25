import { useCallback, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import { fetchMe, login as loginApi, logout as logoutApi } from '@/lib/auth-api'
import type { AuthUser } from '@/lib/auth-api'
import { setToken } from '@/lib/auth-token'
import { AuthContext, useAuthToken } from './auth-context'
import type { AuthContextValue, AuthStatus } from './auth-context'

// 已校验通过的会话：记录它对应的 token，token 变化时需要重新校验。
type Validated = { token: string; user: AuthUser }

export function AuthProvider({ children }: { children: ReactNode }) {
  const token = useAuthToken()
  const [validated, setValidated] = useState<Validated | null>(null)

  // 仅在 token 出现且尚未校验时调用 /auth/me；setState 都发生在异步回调里。
  useEffect(() => {
    if (!token || validated?.token === token) return
    let cancelled = false
    fetchMe()
      .then((user) => {
        if (!cancelled) setValidated({ token, user })
      })
      .catch(() => {
        // 401 已被拦截器清掉 token；其它错误也按未登录处理。
        if (!cancelled) setValidated(null)
      })
    return () => {
      cancelled = true
    }
  }, [token, validated])

  // user / status 均由 token 与校验结果派生，避免在 effect 中同步 setState。
  const user = token && validated?.token === token ? validated.user : null
  const status: AuthStatus = !token ? 'unauthenticated' : user ? 'authenticated' : 'loading'

  const login = useCallback(async (username: string, password: string) => {
    const res = await loginApi(username, password)
    setValidated({ token: res.token, user: res.user })
    setToken(res.token)
  }, [])

  const logout = useCallback(async () => {
    try {
      await logoutApi()
    } catch {
      // 即使后端登出失败，本地也要清掉会话。
    }
    setValidated(null)
    setToken(null)
  }, [])

  const value = useMemo<AuthContextValue>(
    () => ({ user, status, login, logout }),
    [user, status, login, logout],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
