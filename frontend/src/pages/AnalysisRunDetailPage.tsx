import { Link, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { ReportPanel } from '@/components/ReportPanel'
import { HoldingsAnalysisPanel } from '@/components/HoldingsAnalysisPanel'
import { SourceResultsPanel } from '@/components/SourceResultsPanel'
import { Skeleton } from '@/components/ui/skeleton'
import { ErrorState } from '@/components/states'
import { getRun } from '@/lib/portfolio-api'
import { runStatusLabel, triggerLabel } from '@/lib/run-labels'
import { formatDateTime } from '@/lib/format-date'

export function AnalysisRunDetailPage() {
  const { id, runId } = useParams()
  const { data: run, isLoading, isError, refetch } = useQuery({
    queryKey: ['run', runId],
    queryFn: () => getRun(runId!),
    enabled: !!runId,
  })

  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (isError || !run) return <ErrorState onRetry={() => refetch()} />

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-foreground">运行详情</h1>
        <Button asChild variant="outline">
          <Link to={id ? `/portfolios/${id}/history` : '/quick-analyze'}>返回</Link>
        </Button>
      </div>

      <Card>
        <CardHeader><CardTitle>概要</CardTitle></CardHeader>
        <CardContent className="space-y-1 text-sm">
          <p>状态：{runStatusLabel(run.status)}</p>
          <p>触发方式：{triggerLabel(run.triggered_by)}</p>
          <p>开始：{formatDateTime(run.started_at)}</p>
          {run.completed_at && <p>完成：{formatDateTime(run.completed_at)}</p>}
          <p>总额：¥{run.summary.total_amount.toLocaleString('en-US')}</p>
          <p>持仓数：{run.summary.holdings_count}</p>
          {run.error_message && <p className="text-destructive">错误：{run.error_message}</p>}
        </CardContent>
      </Card>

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

      {run.holdings?.length > 0 && <HoldingsAnalysisPanel holdings={run.holdings} />}

      {run.source_results?.length > 0 && <SourceResultsPanel sourceResults={run.source_results} />}

      <ReportPanel report={run.report} isAnalyzing={false} />
    </div>
  )
}
