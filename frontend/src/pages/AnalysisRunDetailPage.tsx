import { useMemo } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { ReportPanel } from '@/components/ReportPanel'
import { VerdictPanel } from '@/components/VerdictPanel'
import { DebatePanel } from '@/components/DebatePanel'
import { HoldingsAnalysisPanel } from '@/components/HoldingsAnalysisPanel'
import { SourceResultsPanel } from '@/components/SourceResultsPanel'
import { Skeleton } from '@/components/ui/skeleton'
import { ErrorState, PageHeader } from '@/components/states'
import { useIsMobile } from '@/hooks/use-mobile'
import { StatRow } from '@/mobile/StatRow'
import { HoldingChangeList } from '@/mobile/RunHistoryList'
import { getRun, listRuns } from '@/lib/portfolio-api'
import { diffHoldings } from '@/lib/holdings-diff'
import { Delta } from '@/components/Delta'
import { runStatusClass, runStatusLabel, triggerLabel } from '@/lib/run-labels'
import { formatDateTime } from '@/lib/format-date'
import { formatAmount, formatMoney } from '@/lib/format-number'

export function AnalysisRunDetailPage() {
  const isMobile = useIsMobile()
  const { id, runId } = useParams()
  const { data: run, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['run', runId],
    queryFn: () => getRun(runId!),
    enabled: !!runId,
    // A run reached from the history list may still be going (scheduled runs
    // especially); without polling the page stays on its first snapshot until
    // the user reloads the browser.
    refetchInterval: (query) => (query.state.data?.status === 'running' ? 3000 : false),
  })

  // Within a portfolio, the run immediately before this one gives the reader a
  // "what changed since last time" view instead of a bare snapshot.
  const runs = useQuery({ queryKey: ['runs', id], queryFn: () => listRuns(id!), enabled: !!id })
  const prevRunId = useMemo(() => {
    if (!run) return undefined
    const older = (runs.data ?? [])
      .filter((r) => r.id !== run.id && r.status === 'completed' && r.started_at < run.started_at)
      .sort((a, b) => (a.started_at < b.started_at ? 1 : -1))
    return older[0]?.id
  }, [runs.data, run])
  const prevRun = useQuery({
    queryKey: ['run', prevRunId],
    queryFn: () => getRun(prevRunId!),
    enabled: !!prevRunId,
  })
  const changes = useMemo(
    () => (run && prevRun.data ? diffHoldings(toDiffRows(prevRun.data.holdings), toDiffRows(run.holdings)) : []),
    [run, prevRun.data],
  )

  if (isLoading) return <Skeleton className="h-32 w-full" />
  if (isError || !run) return <ErrorState error={error} onRetry={() => refetch()} />

  return (
    <div className="space-y-5">
      <PageHeader
        title="运行详情"
        actions={
          <Button asChild variant="outline">
            <Link to={id ? `/portfolios/${id}/history` : '/quick-analyze'}>返回</Link>
          </Button>
        }
      />

      {/* Seven 「标签：值」 sentences stacked is a paragraph you have to read to
          find one number in. As rows the labels line up on the left and the
          values on the right, which is how the rest of the phone UI reads. */}
      {isMobile ? (
        <section className="space-y-1">
          <h2 className="text-xs font-medium text-muted-foreground">概要</h2>
          <div>
            <StatRow label="状态" value={<span className={runStatusClass(run.status)}>{runStatusLabel(run.status)}</span>} />
            <StatRow label="触发方式" value={triggerLabel(run.triggered_by)} />
            <StatRow label="开始" value={formatDateTime(run.started_at)} />
            {run.completed_at ? <StatRow label="完成" value={formatDateTime(run.completed_at)} /> : null}
            <StatRow label="总额" value={formatMoney(run.summary.total_amount)} />
            <StatRow label="持仓数" value={run.summary.holdings_count} />
          </div>
          {/* Wraps rather than being squeezed into a value column: the reason a
              run failed is the only actionable thing on this card. */}
          {run.error_message ? <p className="pt-2 text-sm text-destructive">错误：{run.error_message}</p> : null}
        </section>
      ) : (
      <Card>
        <CardHeader><CardTitle>概要</CardTitle></CardHeader>
        <CardContent className="space-y-1 text-sm">
          <p>状态：<span className={runStatusClass(run.status)}>{runStatusLabel(run.status)}</span></p>
          <p>触发方式：{triggerLabel(run.triggered_by)}</p>
          <p>开始：{formatDateTime(run.started_at)}</p>
          {run.completed_at && <p>完成：{formatDateTime(run.completed_at)}</p>}
          <p>总额：{formatMoney(run.summary.total_amount)}</p>
          <p>持仓数：{run.summary.holdings_count}</p>
          {run.error_message && <p className="text-destructive">错误：{run.error_message}</p>}
        </CardContent>
      </Card>
      )}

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

      {prevRun.data && changes.length > 0 ? (
        <Card>
          <CardHeader>
            <CardTitle>与上次分析对比</CardTitle>
          </CardHeader>
          <CardContent className="space-y-1 text-sm">
            <p className="text-xs text-muted-foreground">对比 {formatDateTime(prevRun.data.started_at)} 的那次分析</p>
            {isMobile ? (
              <HoldingChangeList changes={changes} />
            ) : (
              changes.map((c) => (
                <div key={c.code} className="flex items-center justify-between border-b border-border pb-1">
                  <span className="min-w-0 truncate">
                    {c.name}
                    <span className="ml-1 text-xs text-muted-foreground">{c.code}</span>
                  </span>
                  <span className="flex shrink-0 items-center gap-3 tabular-nums">
                    <span className="text-xs text-muted-foreground">
                      {formatAmount(c.prev)} → {formatAmount(c.curr)}
                    </span>
                    <Delta value={c.delta} digits={0} />
                  </span>
                </div>
              ))
            )}
          </CardContent>
        </Card>
      ) : null}

      {run.holdings?.length > 0 && <HoldingsAnalysisPanel holdings={run.holdings} />}

      {run.source_results?.length > 0 && <SourceResultsPanel sourceResults={run.source_results} />}

      {run.status === 'failed' ? (
        // ReportPanel's empty state tells the reader to configure a model,
        // which is misleading for a run that did start and then broke.
        <Card>
          <CardHeader><CardTitle>未生成报告</CardTitle></CardHeader>
          <CardContent className="space-y-3 text-sm">
            <p className="text-muted-foreground">
              这次运行失败，未生成报告。{run.error_message ? `原因：${run.error_message}` : ''}
            </p>
            <Button asChild variant="outline">
              <Link to={id ? `/portfolios/${id}/analyze` : '/quick-analyze'}>重新分析</Link>
            </Button>
          </CardContent>
        </Card>
      ) : (
        <>
          <VerdictPanel runId={runId!} />
          <ReportPanel report={run.report} isAnalyzing={run.status === 'running'} />
          {run.debate ? (
            // mode falls back to 'standard' when a round failed, so a transcript
            // on a standard run is exactly the partial case worth flagging.
            <DebatePanel debate={run.debate} fellBack={run.mode !== 'debate'} />
          ) : null}
        </>
      )}
    </div>
  )
}

/** Analysed holdings carry their display name on the quote. */
function toDiffRows(holdings: { code: string; amount: number; quote?: { name?: string } }[]) {
  return (holdings ?? []).map((h) => ({ code: h.code, name: h.quote?.name, amount: h.amount }))
}
