import { getToken } from './auth-token'
import { notifyUnauthorized } from './http'
import { readNDJSON } from './ndjson'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? '/api'

export type StreamPostOptions = {
  signal?: AbortSignal
  /** Called with each piece of the answer as the model writes it. */
  onDelta?: (text: string) => void
  /** Called with each piece of the model's reasoning, where the server sends it. */
  onThought?: (text: string) => void
}

/**
 * POSTs JSON and reads the answer back on the same request.
 *
 * `fetch` rather than axios because axios in the browser cannot expose a
 * streaming response body (`responseType: 'stream'` is Node-only). The signal is
 * passed straight through, so the stop button keeps working exactly as it did:
 * abort drops the connection, the server's request context is cancelled, and the
 * ACP subprocess dies with it.
 *
 * Two response shapes are accepted. NDJSON is the streaming one; plain JSON is
 * what a server without streaming returns, and handling both is what lets the
 * frontend and backend be deployed in either order.
 */
export async function streamPostJSON<T>(path: string, body: unknown, opts: StreamPostOptions): Promise<T> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  const token = getToken()
  if (token) headers.Authorization = `Bearer ${token}`

  const res = await fetch(`${API_BASE}${path}`, {
    method: 'POST',
    headers,
    body: JSON.stringify(body),
    signal: opts.signal,
  })
  if (res.status === 401) notifyUnauthorized()
  if (!res.ok) throw await errorFrom(res)

  if (!res.headers.get('Content-Type')?.includes('application/x-ndjson')) {
    return (await res.json()) as T
  }

  let result: T | undefined
  let failure: Error | undefined
  await readNDJSON(res, (event) => {
    if (event.type === 'delta') {
      opts.onDelta?.(event.text)
      return
    }
    if (event.type === 'thought') {
      opts.onThought?.(event.text)
      return
    }
    if (event.type === 'done') {
      result = event.result as T
      return
    }
    failure = new Error(event.message || '回答中断了，请重试')
  })

  if (failure) throw failure
  if (result === undefined) {
    // The stream ended with neither a done nor an error line: the connection went
    // away mid-answer. Reporting that as a success with an undefined result would
    // render an empty answer as if the model had produced one.
    throw new Error('连接中断，回答没有传完，请重试')
  }
  return result
}

/**
 * The Error thrown for a failed response, carrying the server's own message where
 * there is one — getApiErrorMessage falls back to `error.message` for anything
 * that is not an AxiosError, so this is what the reader ends up seeing.
 */
async function errorFrom(res: Response): Promise<Error> {
  try {
    const body = (await res.json()) as { message?: string; error?: string }
    const fromServer = body.message ?? body.error
    if (fromServer) return new Error(fromServer)
  } catch {
    // Not JSON, or an empty body. Fall through to the status line.
  }
  if (res.status >= 500) return new Error(`服务器出错了（${res.status}），请稍后重试`)
  if (res.status === 404) return new Error('未找到请求的内容（404）')
  return new Error(`请求失败（${res.status}）`)
}
