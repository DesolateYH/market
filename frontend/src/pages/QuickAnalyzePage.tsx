import { useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Save } from 'lucide-react'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { usePrompt } from '@/components/ui/dialog'
import { Select } from '@/components/ui/select'
import { PageHeader } from '@/components/states'
import { HoldingsEditor } from '@/components/HoldingsEditor'
import { ReportPanel } from '@/components/ReportPanel'
import { SourceResultsPanel } from '@/components/SourceResultsPanel'
import { useAuth } from '@/components/auth-context'
import { useTaskCenter } from '@/components/task-center-context'
import { getApiErrorMessage } from '@/lib/api'
import { createPortfolio, getRun, listPortfolios, listQuickRuns, type RunSummary } from '@/lib/portfolio-api'
import { formatDateTime } from '@/lib/format-date'
import { runStatusLabel } from '@/lib/run-labels'
import { getMyAIModel } from '@/lib/me-api'
import { parseHoldingDrafts } from '@/lib/holdings'
import type { AnalysisProgress, HoldingDraft } from '@/types'

/**
 * runLabel describes one past analysis in the space beside its date.
 *
 * The count stays in the label because the names are capped: "等 8 个持仓" tells the
 * reader that what they can see is not all of it.
 */
function runLabel(run: RunSummary): string {
  const labels = run.holding_labels ?? []
  if (labels.length === 0) return `${run.holdings_count} 个持仓`
  if (labels.length >= run.holdings_count) return labels.join('、')
  return `${labels.join('、')} 等 ${run.holdings_count} 个持仓`
}

export function QuickAnalyzePage() {
  const { data: aiModel, isSuccess: aiModelLoaded } = useQuery({ queryKey: ['me-ai-model'], queryFn: getMyAIModel })
  const { enqueueQuickAnalysis, getTask } = useTaskCenter()
  const { user } = useAuth()
  const navigate = useNavigate()
  const { prompt, promptDialog } = usePrompt()

  const [searchParams] = useSearchParams()
  const [holdings, setHoldings] = useState<HoldingDraft[]>(() => [
    { code: searchParams.get('code') ?? '', amount: '' },
  ])
  const [taskId, setTaskId] = useState<string | null>(null)
  const [error, setError] = useState('')

  // "What if I swapped A for B" starts from a book you already have; retyping
  // twenty positions to try one change is why nobody tries it.
  const portfolios = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios, staleTime: 60_000 })
  const loadFromPortfolio = (id: string) => {
    const chosen = portfolios.data?.find((p) => p.id === id)
    if (!chosen) return
    setHoldings(chosen.holdings.map((h) => ({ code: h.code, amount: String(h.amount) })))
    setError('')
  }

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
  const failed = task?.status === 'failed'
  const runId = task?.status === 'succeeded' ? task.result_run_id ?? null : null
  const { data: run } = useQuery({ queryKey: ['run', runId], queryFn: () => getRun(runId!), enabled: !!runId })
  // Quick analyses are archived like any run; without this list the only way
  // back to one was to have kept its URL. Key on the task rather than on a
  // successful run id so a failed attempt also refreshes the list.
  const quickRuns = useQuery({ queryKey: ['quick-runs', task?.id, task?.status], queryFn: () => listQuickRuns() })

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

  const handleSaveAsPortfolio = async () => {
    const parsed = parseHoldingDrafts(holdings)
    if (parsed.error) {
      setError(parsed.error)
      return
    }
    const name = await prompt({
      title: '保存为组合',
      description: '这次快速分析里的持仓会存成一个新组合，之后可以继续跟踪。',
      label: '组合名称',
      placeholder: '例如：核心仓',
      confirmLabel: '保存',
    })
    if (name == null) return
    setError('')
    save.mutate({ name, holdings: parsed.holdings })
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
      {promptDialog}
      <PageHeader
        title="快速分析"
        subtitle="单次组合分析，结果会存档在下方「最近的快速分析」。满意的话可以把持仓保存为正式组合。"
        actions={
          <>
            {portfolios.data && portfolios.data.length > 0 && (
              // The wrapping label is the whole accessible name: the select used to
              // repeat it in an aria-label, which only hid the visible text from
              // anyone who reads the name aloud.
              <label className="flex items-center gap-1.5 text-sm text-muted-foreground">
                从组合载入
                <Select
                  size="sm"
                  className="w-auto text-foreground"
                  value=""
                  onChange={(e) => loadFromPortfolio(e.target.value)}
                >
                  <option value="">— 选择 —</option>
                  {portfolios.data.map((p) => (
                    <option key={p.id} value={p.id}>{p.name}</option>
                  ))}
                </Select>
              </label>
            )}
            <Button variant="outline" size="sm" onClick={() => void handleSaveAsPortfolio()} disabled={save.isPending}>
              <Save className="h-4 w-4" /> 保存为组合
            </Button>
          </>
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
          {/* Without this the page falls back to the "nothing started yet" panel,
              so a failed run looks exactly like never having pressed the button. */}
          {failed ? (
            <Card className="border-destructive/30 bg-destructive/5">
              <CardHeader className="pb-2"><CardTitle className="text-base">分析失败</CardTitle></CardHeader>
              <CardContent className="space-y-2 text-sm text-muted-foreground">
                <p>{task?.error || '分析失败，未记录原因'}</p>
                <Button size="sm" variant="outline" onClick={() => void handleAnalyze()}>重新分析</Button>
              </CardContent>
            </Card>
          ) : (
            <ReportPanel report={run?.report ?? ''} isAnalyzing={isAnalyzing} progress={progress} />
          )}
          {quickRuns.data && quickRuns.data.length > 0 ? (
            <Card>
              <CardHeader><CardTitle className="text-base">最近的快速分析</CardTitle></CardHeader>
              <CardContent className="space-y-2 text-sm">
                {quickRuns.data.map((r) => (
                  <div key={r.id} className="flex items-center justify-between border-b border-border pb-1">
                    {/* "3 个持仓" gave no way back to the run you wanted; naming
                        the first few is what makes the list navigable. */}
                    <span className="text-muted-foreground">
                      {formatDateTime(r.started_at)} · {runLabel(r)}
                      {r.status !== 'completed' ? ` · ${runStatusLabel(r.status)}` : ''}
                    </span>
                    <Link to={`/runs/${r.id}`} className="shrink-0 text-primary hover:underline">查看 →</Link>
                  </div>
                ))}
              </CardContent>
            </Card>
          ) : null}
        </div>
      </div>
    </div>
  )
}
