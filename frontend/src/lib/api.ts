import axios from 'axios'

import type { AnalyzeRequest, PortfolioAnalysis } from '../types'

type ApiErrorBody = {
  code?: string
  message?: string
  error?: string
}

const apiClient = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api',
  timeout: 120_000,
})

export async function analyzePortfolio(request: AnalyzeRequest): Promise<PortfolioAnalysis> {
  const response = await apiClient.post<PortfolioAnalysis>('/portfolio/analyze', request)
  return response.data
}

export function getApiErrorMessage(error: unknown): string {
  if (axios.isAxiosError<ApiErrorBody>(error)) {
    return error.response?.data?.message ?? error.response?.data?.error ?? error.message
  }
  if (error instanceof Error) {
    return error.message
  }
  return '请求失败'
}
