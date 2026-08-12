import type { AnalysisMode } from '@/lib/task-api'
import { createContext, useContext } from 'react'
import type { AnalyzeRequest, Task } from '@/types'

export type TaskCenterValue = {
  tasks: Task[]
  enqueuePortfolioAnalysis: (id: string, label?: string, mode?: AnalysisMode) => Promise<string>
  enqueueRecommendation: (id: string, label?: string) => Promise<string>
  enqueueIndustryRecommendation: (industry: string, label?: string) => Promise<string>
  enqueueQuickAnalysis: (request: AnalyzeRequest) => Promise<string>
  getTask: (id: string | null | undefined) => Task | undefined
  cancel: (id: string) => Promise<void>
  retry: (id: string) => Promise<string>
  clear: (id: string) => Promise<void>
  clearFinished: () => Promise<void>
}

export const TaskCenterContext = createContext<TaskCenterValue | null>(null)

export function useTaskCenter(): TaskCenterValue {
  const ctx = useContext(TaskCenterContext)
  if (!ctx) throw new Error('useTaskCenter must be used within TaskCenterProvider')
  return ctx
}
