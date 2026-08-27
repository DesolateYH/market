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

/**
 * Whether a request was abandoned by this client rather than having failed.
 *
 * Needed apart from the message, because a stop is not something to report as a
 * fault: the assistant shows it as a grey line under the question with a resend
 * button, not as the red 「AI 没连上」 block that means something actually broke.
 *
 * Only a deliberate abort counts. A timeout (`ECONNABORTED`) also arrives with
 * no response and is also, technically, the client giving up — but the reader
 * did not choose it, and conflating the two would let a request that died on its
 * own claim the user stopped it.
 *
 * Both transports are checked. The streaming answer paths use `fetch`, which
 * throws a `DOMException` named `AbortError`; everything else still uses axios,
 * which sets `ERR_CANCELED`. Without the first branch, pressing 停止 on a
 * streaming answer would surface as 「无法连接到服务器，请检查网络后重试」 — the
 * exact defect the stop button shipped with a fix for.
 *
 * The first branch reads `name` off the object rather than testing
 * `instanceof Error`: jsdom's `DOMException` does not inherit from `Error`, so an
 * instanceof check passes in the browser and fails in the tests that are supposed
 * to be guarding it. Nothing else in either transport is named `AbortError` —
 * axios cancellations are `CanceledError`.
 */
export function isAbortError(error: unknown): boolean {
  if (typeof error === 'object' && error !== null && (error as { name?: unknown }).name === 'AbortError') {
    return true
  }
  return axios.isAxiosError(error) && error.code === 'ERR_CANCELED'
}

export function getApiErrorMessage(error: unknown): string {
  if (axios.isAxiosError<ApiErrorBody>(error)) {
    const fromServer = error.response?.data?.message ?? error.response?.data?.error
    if (fromServer) return fromServer

    if (!error.response) {
      // Before the two below, and specifically before the network line: an
      // abort has no response either, so without this it told someone who had
      // just pressed 停止 to go and check a connection that was never wrong.
      if (isAbortError(error)) {
        return '请求已停止'
      }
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
