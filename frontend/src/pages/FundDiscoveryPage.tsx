import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { toast } from 'sonner'
import { Copy, Download } from 'lucide-react'
import { AIDisclaimer } from '@/components/AIDisclaimer'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Select } from '@/components/ui/select'
import { FilterChip } from '@/components/ui/toggle'
import { EmptyState, ErrorState, PageHeader } from '@/components/states'
import { BacktestCard } from '@/components/BacktestCard'
import { BacktestOverviewCard } from '@/components/BacktestOverviewCard'
import { useTaskCenter } from '@/components/task-center-context'
import { cn } from '@/lib/utils'
import { getIndustryRun, listIndustries, listIndustryRuns, type IndustryFundPick } from '@/lib/industry-api'
import { listWatchlists, updateWatchlist } from '@/lib/watchlist-api'
import { fmtPct } from '@/lib/format-pct'
import { copyReportMarkdown, downloadReportMarkdown } from '@/lib/report-export'
import { formatDateTime } from '@/lib/format-date'
import { runStatusLabel } from '@/lib/run-labels'
import { getApiErrorMessage } from '@/lib/api'

export function FundDiscoveryPage() {
  const queryClient = useQueryClient()
  const { enqueueIndustryRecommendation, getTask } = useTaskCenter()
  const [industry, setIndustry] = useState<string | null>(null)
  const [taskId, setTaskId] = useState<string | null>(null)
  const [runId, setRunId] = useState<string | null>(null)
  const [watchlistId, setWatchlistId] = useState<string>('')

  const industries = useQuery({ queryKey: ['industries'], queryFn: listIndustries })
  const runs = useQuery({ queryKey: ['industry-runs'], queryFn: () => listIndustryRuns() })
  const watchlists = useQuery({ queryKey: ['watchlists'], queryFn: listWatchlists })

  const task = getTask(taskId)
  const isGenerating = task?.status === 'queued' || task?.status === 'running'
  // Reflect the just-succeeded task's run during render (instead of setState in
  // an effect); a manual history selection still takes precedence.
  const succeededRunId = task?.status === 'succeeded' ? task.result_run_id : undefined

  const activeRunId = runId ?? succeededRunId ?? runs.data?.[0]?.id
  const detail = useQuery({
    queryKey: ['industry-run', activeRunId],
    queryFn: () => getIndustryRun(activeRunId!),
    enabled: !!activeRunId,
  })

  useEffect(() => {
    if (task?.status === 'succeeded') {
      queryClient.invalidateQueries({ queryKey: ['industry-runs'] })
    }
  }, [task?.status, queryClient])

  const onGenerate = async () => {
    if (!industry) {
      toast.error('请先选择一个行业')
      return
    }
    // Clear any history selection first: it takes precedence over the new run,
    // so generating while an old run was selected showed the old picks and a
    // "完成" toast — reading as if the generation had produced them.
    setRunId(null)
    try {
      const id = await enqueueIndustryRecommendation(industry)
      setTaskId(id)
    } catch (err) {
      toast.error(getApiErrorMessage(err))
    }
  }

  const onAddToWatchlist = async (pick: IndustryFundPick) => {
    const wl = watchlists.data?.find((w) => w.id === watchlistId)
    if (!wl) {
      toast.error('请先在上方选择一个自选列表')
      return
    }
    if (wl.items.some((it) => it.code === pick.code)) {
      toast('该基金已在自选列表中')
      return
    }
    try {
      await updateWatchlist(wl.id, { name: wl.name, items: [...wl.items, { code: pick.code, note: pick.name }] })
      toast.success('已加入自选')
      queryClient.invalidateQueries({ queryKey: ['watchlists'] })
    } catch (err) {
      toast.error(getApiErrorMessage(err))
    }
  }

  const picks = detail.data?.picks ?? []
  const warnings = detail.data?.warnings ?? []

  return (
    <div className="space-y-6">
      <PageHeader title="基金发现" subtitle="选择一个行业，AI 会从真实候选池中为你精选优秀基金。" />

      <Card>
        <CardHeader><CardTitle className="text-base">选择行业</CardTitle></CardHeader>
        <CardContent className="space-y-3">
          {industries.isLoading ? <Skeleton className="h-9 w-full" /> : null}
          {industries.isError ? <ErrorState error={industries.error} onRetry={() => industries.refetch()} /> : null}
          <div className="flex flex-wrap gap-2">
            {industries.data?.map((ind) => (
              <FilterChip key={ind.key} active={industry === ind.key} onClick={() => setIndustry(ind.key)}>
                {ind.label}
              </FilterChip>
            ))}
          </div>
          <div className="flex flex-wrap items-center gap-3">
            <Button onClick={onGenerate} disabled={isGenerating}>{isGenerating ? '生成中...' : '推荐优秀基金'}</Button>
            <Select
              size="sm"
              className="w-auto"
              value={watchlistId}
              onChange={(e) => setWatchlistId(e.target.value)}
              aria-label="加入自选目标列表"
            >
              <option value="">选择自选列表…</option>
              {watchlists.data?.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
            </Select>
          </div>
        </CardContent>
      </Card>

      {/* The run list picks which run is shown, so it has to land before we can
          say anything: without this the page flashes "还没有推荐" at people whose
          history is fine, then swaps it for the real picks. */}
      {runs.isLoading ? <Skeleton data-testid="runs-loading" className="h-48 w-full" /> : null}
      {runs.isError ? <ErrorState error={runs.error} onRetry={() => runs.refetch()} /> : null}
      {detail.isLoading ? <Skeleton className="h-48 w-full" /> : null}
      {detail.isError ? <ErrorState error={detail.error} onRetry={() => detail.refetch()} /> : null}
      {!detail.data && !detail.isLoading && !detail.isError && !runs.isLoading && !runs.isError ? (
        <EmptyState title="还没有推荐" hint="选择行业并点击「推荐优秀基金」后，结果会显示在这里" />
      ) : null}

      {detail.data ? (
        <div className="space-y-4">
          <div className="text-sm text-muted-foreground">
            {detail.data.industry_label} · {formatDateTime(detail.data.created_at)} · {runStatusLabel(detail.data.status)}
          </div>
          {detail.data.status === 'completed' && detail.data.picks.length > 0 ? (
            <BacktestCard runId={detail.data.id} />
          ) : null}
          {detail.data.status === 'failed' ? (
            <Card className="border-destructive/30 bg-destructive/5">
              <CardHeader className="pb-2"><CardTitle className="text-base">生成失败</CardTitle></CardHeader>
              <CardContent className="space-y-2 text-sm text-muted-foreground">
                <p>{detail.data.error_message || '未记录失败原因，可在设置中检查 AI 配置后重试。'}</p>
                <Button size="sm" variant="outline" onClick={onGenerate} disabled={isGenerating}>重新生成</Button>
              </CardContent>
            </Card>
          ) : null}
          {picks.map((pick) => (
            <Card key={pick.code}>
              {/* The two buttons are 150px of a 390px screen, and the name they
                  sit opposite is 「招商中证白酒指数（LOF）A」. On a phone they get
                  their own row under it: the fund's name and code are what the
                  card is for, and they were the part being squeezed. */}
              <CardHeader className="gap-2 md:flex-row md:items-start md:justify-between md:space-y-0">
                <CardTitle className="min-w-0 text-base">
                  {pick.name}
                  <span className="ml-2 text-xs font-normal text-muted-foreground">{pick.code}{pick.fund_type ? ` · ${pick.fund_type}` : ''}</span>
                </CardTitle>
                <div className="flex gap-2 md:shrink-0">
                  <Button asChild variant="outline" size="sm" className="max-md:flex-1">
                    <Link to={`/quick-analyze?code=${encodeURIComponent(pick.code)}`}>快速分析</Link>
                  </Button>
                  <Button variant="outline" size="sm" className="max-md:flex-1" onClick={() => onAddToWatchlist(pick)}>加入自选</Button>
                </div>
              </CardHeader>
              <CardContent className="space-y-2 text-sm">
                <div className="grid grid-cols-2 gap-1 text-muted-foreground md:grid-cols-4">
                  <div>近1月 {fmtPct(pick.return_1m)}</div>
                  <div>近3月 {fmtPct(pick.return_3m)}</div>
                  <div>近6月 {fmtPct(pick.return_6m)}</div>
                  <div>近1年 {fmtPct(pick.return_1y)}</div>
                </div>
                <div className="text-xs text-muted-foreground">
                  {pick.manager ? `经理 ${pick.manager}（${pick.manager_star ?? 0}★）· ` : ''}
                  {pick.rank_in_category && pick.category_total ? `同类 ${pick.rank_in_category}/${pick.category_total} · ` : ''}
                  {pick.scale_yi ? `规模 ${pick.scale_yi}亿` : ''}
                  {pick.drawdown_from_recent_high_pct != null ? `${pick.scale_yi ? ' · ' : ''}距近期高点 ${pick.drawdown_from_recent_high_pct}%` : ''}
                </div>
                {pick.position_note ? <p><span className="font-medium">位置判断：</span>{pick.position_note}</p> : null}
                <p><span className="font-medium">推荐理由：</span>{pick.reason}</p>
                {pick.risk_note ? <p className="text-muted-foreground"><span className="font-medium">风险提示：</span>{pick.risk_note}</p> : null}
              </CardContent>
            </Card>
          ))}

          {detail.data.report ? (
            <Card>
              <CardHeader className="gap-2 md:flex-row md:items-center md:justify-between md:space-y-0">
                <CardTitle className="text-base">整体说明</CardTitle>
                <div className="flex gap-2">
                  <Button variant="outline" size="sm" onClick={() => copyReportMarkdown(detail.data!.report)}>
                    <Copy className="h-4 w-4" /> 复制
                  </Button>
                  <Button variant="outline" size="sm" onClick={() => downloadReportMarkdown(detail.data!.report, '基金发现报告')}>
                    <Download className="h-4 w-4" /> 下载
                  </Button>
                </div>
              </CardHeader>
              <CardContent className="markdown">
                <ReactMarkdown remarkPlugins={[remarkGfm]}>{detail.data.report}</ReactMarkdown>
                <AIDisclaimer />
              </CardContent>
            </Card>
          ) : null}

          {warnings.length > 0 ? (
            <Card>
              <CardHeader><CardTitle className="text-base">注意事项</CardTitle></CardHeader>
              <CardContent className="space-y-1 text-sm text-muted-foreground">
                {warnings.map((w) => <p key={w}>{w}</p>)}
              </CardContent>
            </Card>
          ) : null}
        </div>
      ) : null}

      {/* Above the run list rather than inside a run: the question it answers —
          是不是整体靠谱、哪个行业更靠谱 — is about all of them at once. */}
      {runs.data && runs.data.length > 0 ? <BacktestOverviewCard /> : null}

      {runs.data && runs.data.length > 0 ? (
        <Card>
          <CardHeader><CardTitle className="text-base">历史推荐</CardTitle></CardHeader>
          <CardContent className="space-y-2">
            {runs.data.map((run) => (
              <button
                key={run.id}
                type="button"
                aria-pressed={activeRunId === run.id}
                className={cn('block w-full rounded-md border px-3 py-2 text-left text-sm', activeRunId === run.id ? 'border-primary bg-primary/5' : 'border-border')}
                onClick={() => setRunId(run.id)}
              >
                <div>{run.industry_label} · {formatDateTime(run.created_at)}</div>
                <div className="text-xs text-muted-foreground">{runStatusLabel(run.status)} · {run.picks_count} 只</div>
              </button>
            ))}
          </CardContent>
        </Card>
      ) : null}
    </div>
  )
}
