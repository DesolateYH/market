import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { PageHeader } from '@/components/states'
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
  const [deep, setDeep] = useState(false)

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
      const label = (deep ? '组合分析（深度） · ' : '组合分析 · ') + (portfolio?.name ?? '')
      const newTaskId = await enqueuePortfolioAnalysis(id!, label, deep ? 'debate' : 'standard')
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
      <PageHeader
        title={`分析 · ${portfolio?.name ?? ''}`}
        actions={
          <Button asChild variant="outline">
            <Link to={`/portfolios/${id}`}>返回</Link>
          </Button>
        }
      />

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
          <div className="rounded-md border border-border p-3">
            <label className="flex items-start gap-2 text-sm">
              <input
                type="checkbox"
                className="mt-0.5"
                checked={deep}
                onChange={(e) => setDeep(e.target.checked)}
                disabled={isAnalyzing}
              />
              <span>
                <span className="font-medium text-foreground">深度分析（多空辩论）</span>
                {/* The cost is stated before the click, not discovered during the
                    wait: three sequential model calls is a materially different
                    thing to start than one. */}
                <span className="mt-0.5 block text-muted-foreground">
                  先由看多方论证、看空方逐条反驳，再由裁决方综合成报告。约需常规分析三倍的时间与 token；
                  某一轮失败会自动退回常规分析并说明是哪一轮。
                </span>
              </span>
            </label>
          </div>
          <Button onClick={onAnalyze} disabled={isAnalyzing || !aiConfigured}>
            {isAnalyzing ? '分析中…' : deep ? '开始深度分析' : '开始分析'}
          </Button>
          {error && <p className="text-sm text-destructive">{error}</p>}
        </CardContent>
      </Card>

      {isAnalyzing && <ReportPanel report="" isAnalyzing progress={progress} />}
      {!isAnalyzing && runId && <RunResult runId={runId} />}
    </div>
  )
}
