import axios from 'axios'

import type { AnalyzeRequest, PortfolioAnalysis } from '../types'
import { createClient } from './http'

type ApiErrorBody = {
  code?: string
  message?: string
  error?: string
}

const apiClient = createClient(120_000)

/**
 * Unused by the app (checked 2026-08-17): every analysis now goes through
 * portfolio-api's async path, which returns a task id instead of holding the
 * request open. Kept because the endpoint behind it is still served — see the
 * note on those routes in the backend router — and its test is the only thing
 * pinning that client-side shape.
 */
export async function analyzePortfolio(request: AnalyzeRequest): Promise<PortfolioAnalysis> {
  const response = await apiClient.post<PortfolioAnalysis>('/portfolio/analyze', request)
  return response.data
}

/**
 * The message shown to the user for a failed request. The server's own message
 * always wins — it is written for this audience. What is left are the
 * transport failures, where axios hands back English strings like
 * "Network Error" or "timeout of 30000ms exceeded"; those tell the user
 * nothing they can act on.
 */
/** Whether a failure was the server asking a question rather than reporting a fault.
 *  A 409 from a write means "this conflicts with something that already exists" —
 *  the caller can re-send with an override once the user has answered. */
export function isConflictError(error: unknown): boolean {
  return axios.isAxiosError(error) && error.response?.status === 409
}

export function getApiErrorMessage(error: unknown): string {
  if (axios.isAxiosError<ApiErrorBody>(error)) {
    const fromServer = error.response?.data?.message ?? error.response?.data?.error
    if (fromServer) return fromServer

    if (!error.response) {
      if (error.code === 'ECONNABORTED' || /timeout/i.test(error.message)) {
        return '请求超时，服务器响应太慢，请稍后重试'
      }
      return '无法连接到服务器，请检查网络后重试'
    }

    const status = error.response.status
    if (status >= 500) return `服务器出错了（${status}），请稍后重试`
    if (status === 404) return '未找到请求的内容（404）'
    return `请求失败（${status}）`
  }
  if (error instanceof Error) {
    return error.message
  }
  return '请求失败'
}
