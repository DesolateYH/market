import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { ReportPanel } from '@/components/ReportPanel'
import { useAuth } from '@/components/auth-context'
import { useTaskCenter } from '@/components/task-center-context'
import { getPortfolio, getRun } from '@/lib/portfolio-api'
import { getMyAIModel } from '@/lib/me-api'
import { getApiErrorMessage } from '@/lib/api'
import { isAnalysisStage, type AnalysisProgress } from '@/types'

function RunResult({ runId }: { runId: string }) {
  const { data: run } = useQuery({
    queryKey: ['run', runId],
    queryFn: () => getRun(runId),
    refetchInterval: (query) => (query.state.data?.status === 'running' ? 1500 : false),
  })

  if (!run) return <p className="text-sm text-muted-foreground">加载运行结果…</p>
  if (run.status === 'running') return <p className="text-sm text-muted-foreground">分析进行中…</p>
  if (run.status === 'failed') {
    return <p className="text-sm text-destructive">分析失败：{run.error_message}</p>
  }
  return (
    <div className="space-y-3">
      {run.warnings.length > 0 && (
        <Card>
          <CardHeader><CardTitle>警告 ({run.warnings.length})</CardTitle></CardHeader>
          <CardContent>
            <ul className="list-disc pl-5 text-sm text-amber-700 dark:text-amber-400">
              {run.warnings.map((w, i) => <li key={i}>{w}</li>)}
            </ul>
          </CardContent>
        </Card>
      )}
      <ReportPanel report={run.report} isAnalyzing={false} />
    </div>
  )
}

export function PortfolioAnalyzePage() {
  const { id } = useParams()
  const queryClient = useQueryClient()
  const { enqueuePortfolioAnalysis, getTask } = useTaskCenter()
  const { user } = useAuth()
  const [taskId, setTaskId] = useState<string | null>(null)
  const [error, setError] = useState('')

  const { data: portfolio } = useQuery({ queryKey: ['portfolio', id], queryFn: () => getPortfolio(id!), enabled: !!id })
  const { data: aiModel, isSuccess: aiModelLoaded } = useQuery({ queryKey: ['me-ai-model'], queryFn: getMyAIModel })
  // Treat AI as configured until the query settles, so the warning banner
  // doesn't flash (and the button isn't disabled) for users who are configured.
  const aiConfigured = aiModelLoaded ? aiModel.ready : true

  const task = getTask(taskId)
  const isAnalyzing = task?.status === 'queued' || task?.status === 'running'
  const progress: AnalysisProgress | null = task && isAnalysisStage(task.stage)
    ? {
        stage: task.stage,
        message: task.stage_message ?? '',
        current: task.current,
        total: task.total,
      }
    : null
  const runId = task?.status === 'succeeded' ? task.result_run_id ?? null : null

  const onAnalyze = async () => {
    setError('')
    try {
      const newTaskId = await enqueuePortfolioAnalysis(id!, '组合分析 · ' + (portfolio?.name ?? ''))
      setTaskId(newTaskId)
      queryClient.invalidateQueries({ queryKey: ['runs', id] })
    } catch (err) {
      const message = getApiErrorMessage(err)
      setError(message)
      toast.error(message)
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-foreground">分析 · {portfolio?.name ?? ''}</h1>
        <Button asChild variant="outline">
          <Link to={`/portfolios/${id}`}>返回</Link>
        </Button>
      </div>

      {!aiConfigured && (
        <div className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-800 dark:border-amber-500/40 dark:bg-amber-950/40 dark:text-amber-200">
          {/* This is a self-hosted single-user tool more often than not: telling the
              admin to contact the admin is a dead end, so send them to the page. */}
          {user?.role === 'admin' ? (
            <>尚未配置 AI，去 <Link to="/accounts" className="underline">账号管理</Link> 配置。</>
          ) : (
            '尚未配置 AI，请联系管理员在账号管理中为你配置。'
          )}
        </div>
      )}

      <Card>
        <CardHeader>
          <CardTitle>触发一次分析</CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          <p className="text-sm text-muted-foreground">分析结果会自动存档到该组合的历史记录。</p>
          <Button onClick={onAnalyze} disabled={isAnalyzing || !aiConfigured}>
            {isAnalyzing ? '分析中…' : '开始分析'}
          </Button>
          {error && <p className="text-sm text-destructive">{error}</p>}
        </CardContent>
      </Card>

      {isAnalyzing && <ReportPanel report="" isAnalyzing progress={progress} />}
      {!isAnalyzing && runId && <RunResult runId={runId} />}
    </div>
  )
}
