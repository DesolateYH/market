import axios from 'axios'
import type { AxiosError, AxiosInstance } from 'axios'

import { clearToken, getToken } from './auth-token'

const baseURL = import.meta.env.VITE_API_BASE_URL ?? '/api'

// 401 时的全局回调（由 router 注册，跳转到登录页）。放在 React 树之外，
// 这样拦截器在任何上下文里都能触发跳转。
let onUnauthorized: (() => void) | null = null

export function setUnauthorizedHandler(fn: (() => void) | null): void {
  onUnauthorized = fn
}

// 清掉本地会话并通知上层跳登录；裸 fetch（task-api）也复用这个。
export function notifyUnauthorized(): void {
  clearToken()
  onUnauthorized?.()
}

function attachInterceptors(instance: AxiosInstance): AxiosInstance {
  // 单测里 axios 被 mock，create 返回的实例可能没有 interceptors。
  if (!instance.interceptors) return instance

  instance.interceptors.request.use((config) => {
    const token = getToken()
    if (token) config.headers.set('Authorization', `Bearer ${token}`)
    return config
  })

  instance.interceptors.response.use(
    (res) => res,
    (error: AxiosError) => {
      const status = error.response?.status
      const url = error.config?.url ?? ''
      // 登录接口的 401 = 用户名/密码错误，交给登录页内联提示，不触发全局跳转。
      if (status === 401 && !url.includes('/auth/login')) {
        notifyUnauthorized()
      }
      return Promise.reject(error)
    },
  )

  return instance
}

// 统一创建带认证拦截器的 axios 实例；各业务模块只需指定自己的超时时间。
export function createClient(timeout = 30_000): AxiosInstance {
  return attachInterceptors(axios.create({ baseURL, timeout }))
}

export { baseURL as apiBaseURL }
