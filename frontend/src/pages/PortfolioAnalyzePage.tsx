import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { ReportPanel } from '@/components/ReportPanel'
import { analyzePortfolioByIdStream } from '@/lib/analyze-stream'
import { getPortfolio, getRun } from '@/lib/portfolio-api'
import { fetchSettings, isAIConfigReady } from '@/lib/settings-api'
import { getApiErrorMessage } from '@/lib/api'
import type { AnalysisProgress } from '@/types'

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
            <ul className="list-disc pl-5 text-sm text-amber-700">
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
  const [runId, setRunId] = useState<string | null>(null)
  const [progress, setProgress] = useState<AnalysisProgress | null>(null)
  const [error, setError] = useState('')

  const { data: portfolio } = useQuery({ queryKey: ['portfolio', id], queryFn: () => getPortfolio(id!), enabled: !!id })
  const { data: settings } = useQuery({ queryKey: ['settings'], queryFn: fetchSettings })
  const aiConfigured = isAIConfigReady(settings?.ai_config)

  const analyze = useMutation({
    mutationFn: () => analyzePortfolioByIdStream(id!, setProgress),
    onMutate: () => setProgress(null),
    onSuccess: (res) => {
      toast.success('分析完成')
      setRunId(res.run_id)
      queryClient.invalidateQueries({ queryKey: ['runs', id] })
    },
    onError: (err) => {
      const message = getApiErrorMessage(err)
      setError(message)
      toast.error(message)
    },
  })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-foreground">分析 · {portfolio?.name ?? ''}</h1>
        <Button asChild variant="outline">
          <Link to={`/portfolios/${id}`}>返回</Link>
        </Button>
      </div>

      {!aiConfigured && (
        <div className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-800">
          尚未配置 AI。请前往 <Link to="/settings" className="font-medium underline">/settings</Link>。
        </div>
      )}

      <Card>
        <CardHeader>
          <CardTitle>触发一次分析</CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          <p className="text-sm text-muted-foreground">分析结果会自动存档到该组合的历史记录。</p>
          <Button onClick={() => { setError(''); analyze.mutate() }} disabled={analyze.isPending || !aiConfigured}>
            {analyze.isPending ? '分析中…' : '开始分析'}
          </Button>
          {error && <p className="text-sm text-destructive">{error}</p>}
        </CardContent>
      </Card>

      {analyze.isPending && <ReportPanel report="" isAnalyzing progress={progress} />}
      {!analyze.isPending && runId && <RunResult runId={runId} />}
    </div>
  )
}
