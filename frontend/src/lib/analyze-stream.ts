import type { AnalysisProgress, AnalyzeRequest, PortfolioAnalysis } from '../types'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? '/api'

type OnProgress = (progress: AnalysisProgress) => void

function parseFrame(frame: string): { event: string; data: string } {
  let event = 'message'
  const dataLines: string[] = []
  for (const line of frame.split('\n')) {
    if (line.startsWith('event:')) event = line.slice(6).trim()
    else if (line.startsWith('data:')) dataLines.push(line.slice(5).trimStart())
  }
  return { event, data: dataLines.join('\n') }
}

async function postStream<T>(path: string, body: unknown, onProgress?: OnProgress): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })

  const contentType = response.headers.get('content-type') ?? ''
  if (!response.ok || !contentType.includes('text/event-stream')) {
    const data = await response.json().catch(() => null)
    throw new Error(data?.message ?? data?.error ?? `请求失败 (${response.status})`)
  }
  if (!response.body) {
    throw new Error('当前浏览器不支持流式响应')
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let result: T | undefined
  let errorMessage = ''

  const handleFrame = (frame: string) => {
    const { event, data } = parseFrame(frame)
    if (!data) return
    const payload = JSON.parse(data)
    if (event === 'progress') onProgress?.(payload as AnalysisProgress)
    else if (event === 'result') result = payload as T
    else if (event === 'error') errorMessage = payload?.message ?? '分析失败'
  }

  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true })
    let boundary = buffer.indexOf('\n\n')
    while (boundary !== -1) {
      const frame = buffer.slice(0, boundary)
      buffer = buffer.slice(boundary + 2)
      if (frame.trim()) handleFrame(frame)
      boundary = buffer.indexOf('\n\n')
    }
  }

  if (errorMessage) throw new Error(errorMessage)
  if (result === undefined) throw new Error('分析连接中断，请重试')
  return result
}

export function analyzePortfolioStream(request: AnalyzeRequest, onProgress?: OnProgress): Promise<PortfolioAnalysis> {
  return postStream<PortfolioAnalysis>('/portfolio/analyze/stream', request, onProgress)
}

export function analyzePortfolioByIdStream(id: string, onProgress?: OnProgress): Promise<{ run_id: string }> {
  return postStream<{ run_id: string }>(`/portfolios/${id}/analyze/stream`, undefined, onProgress)
}
