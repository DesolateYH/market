import { useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Save } from 'lucide-react'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { HoldingsEditor } from '@/components/HoldingsEditor'
import { ReportPanel } from '@/components/ReportPanel'
import { SourceResultsPanel } from '@/components/SourceResultsPanel'
import { useTaskCenter } from '@/components/task-center-context'
import { getApiErrorMessage } from '@/lib/api'
import { createPortfolio, getRun } from '@/lib/portfolio-api'
import { getMyAIModel } from '@/lib/me-api'
import { parseHoldingDrafts } from '@/lib/holdings'
import type { AnalysisProgress, HoldingDraft } from '@/types'

export function QuickAnalyzePage() {
  const { data: aiModel, isSuccess: aiModelLoaded } = useQuery({ queryKey: ['me-ai-model'], queryFn: getMyAIModel })
  const { enqueueQuickAnalysis, getTask } = useTaskCenter()
  const navigate = useNavigate()

  const [searchParams] = useSearchParams()
  const [holdings, setHoldings] = useState<HoldingDraft[]>(() => [
    { code: searchParams.get('code') ?? '', amount: '' },
  ])
  const [taskId, setTaskId] = useState<string | null>(null)
  const [error, setError] = useState('')

  // Treat AI as configured until the query settles, so the warning banner
  // doesn't flash for users who are configured.
  const aiConfigured = aiModelLoaded ? aiModel.ready : true

  const task = getTask(taskId)
  const isAnalyzing = task?.status === 'queued' || task?.status === 'running'
  const progress: AnalysisProgress | null = task && task.stage
    ? {
        stage: task.stage as AnalysisProgress['stage'],
        message: task.stage_message ?? '',
        current: task.current,
        total: task.total,
      }
    : null
  const runId = task?.status === 'succeeded' ? task.result_run_id ?? null : null
  const { data: run } = useQuery({ queryKey: ['run', runId], queryFn: () => getRun(runId!), enabled: !!runId })

  const save = useMutation({
    mutationFn: (input: { name: string; holdings: ReturnType<typeof parseHoldingDrafts>['holdings'] }) =>
      createPortfolio({
        name: input.name,
        description: '',
        cash_amount: 0,
        risk_profile: 'balanced',
        holdings: input.holdings,
      }),
    onSuccess: (res) => {
      toast.success('组合已保存')
      navigate(`/portfolios/${res.id}`)
    },
    onError: (err) => {
      const message = getApiErrorMessage(err)
      setError(message)
      toast.error(message)
    },
  })

  const handleSaveAsPortfolio = () => {
    const parsed = parseHoldingDrafts(holdings)
    if (parsed.error) {
      setError(parsed.error)
      return
    }
    const name = window.prompt('组合名称')
    if (!name?.trim()) return
    setError('')
    save.mutate({ name: name.trim(), holdings: parsed.holdings })
  }

  const handleAnalyze = async () => {
    if (!aiConfigured) {
      setError('尚未配置 AI，请联系管理员')
      return
    }
    const parsed = parseHoldingDrafts(holdings)
    if (parsed.error) {
      setError(parsed.error)
      return
    }
    setError('')
    try {
      // AI + source config are resolved server-side from the user's per-user
      // config and the global source config.
      const id = await enqueueQuickAnalysis({ holdings: parsed.holdings })
      setTaskId(id)
    } catch (err) {
      const message = getApiErrorMessage(err)
      setError(message)
      toast.error(message)
    }
  }

  return (
    <div className="space-y-5">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-normal text-foreground md:text-3xl">快速分析</h1>
          <p className="mt-2 max-w-2xl text-sm text-muted-foreground">
            单次组合分析（不会保存历史）。满意的话可以把持仓保存为正式组合。
          </p>
        </div>
        <Button variant="outline" size="sm" onClick={handleSaveAsPortfolio} disabled={save.isPending}>
          <Save className="h-4 w-4" /> 保存为组合
        </Button>
      </header>

      {!aiConfigured && (
        <div className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-800 dark:border-amber-500/40 dark:bg-amber-950/40 dark:text-amber-200">
          尚未配置 AI，请联系管理员在账号管理中为你配置。
        </div>
      )}

      <div className="grid grid-cols-1 gap-5 lg:grid-cols-[360px_minmax(0,1fr)]">
        <HoldingsEditor
          holdings={holdings}
          error={error}
          isAnalyzing={isAnalyzing}
          onChange={setHoldings}
          onAnalyze={handleAnalyze}
        />
        <div className="space-y-5">
          {run ? <SourceResultsPanel sourceResults={run.source_results} /> : null}
          <ReportPanel report={run?.report ?? ''} isAnalyzing={isAnalyzing} progress={progress} />
        </div>
      </div>
    </div>
  )
}
