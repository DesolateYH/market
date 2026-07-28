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
      // 这两个接口的 401 说的是「口令不对」，不是「会话过期」：
      // 登录页和修改口令弹窗各自内联提示，不能触发全局跳转——
      // 否则输错一次当前口令就把有效会话踢掉了。
      const passphraseCheck = url.includes('/auth/login') || url.includes('/auth/change-passphrase')
      if (status === 401 && !passphraseCheck) {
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
