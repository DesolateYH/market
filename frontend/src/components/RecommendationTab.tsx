import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useConfirm } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { EmptyState, ErrorState } from '@/components/states'
import { useTaskCenter } from '@/components/task-center-context'
import { ConfidenceBar } from '@/components/ConfidenceBar'
import {
  executeRecommendation,
  getRecommendationRun,
  listRecommendations,
  type RecommendationAction,
  type RecommendationActionType,
  type RecommendationTarget,
} from '@/lib/recommendation-api'
import { RISK_LABELS } from '@/lib/portfolio-api'
import { diffRecommendationRuns } from '@/lib/recommendation-diff'
import { copyTradeList, tradeListText } from '@/lib/recommendation-export'
import { formatDateTime } from '@/lib/format-date'
import { runStatusLabel } from '@/lib/run-labels'
import { formatMoney } from '@/lib/format-number'
import { getApiErrorMessage } from '@/lib/api'

const ACTION_LABEL: Record<RecommendationActionType, string> = {
  buy: '买入',
  sell: '卖出',
  hold: '持有',
  watch: '观察',
}

const actionText = (t: RecommendationActionType | null) => (t ? ACTION_LABEL[t] : '无')

// hold/watch actions carry no amount server-side, so a ¥0 here reads as
// "sell everything" or "a broken number" instead of "leave it alone".
const AMOUNT_PLACEHOLDER: Partial<Record<RecommendationActionType, string>> = {
  hold: '无需调整',
  watch: '暂不建仓',
}

export function RecommendationTab({ portfolioId }: { portfolioId: string }) {
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()
  const { enqueueRecommendation, getTask } = useTaskCenter()
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [taskId, setTaskId] = useState<string | null>(null)
  const [comparing, setComparing] = useState(false)
  const list = useQuery({ queryKey: ['recommendations', portfolioId], queryFn: () => listRecommendations(portfolioId) })
  const activeId = selectedId ?? list.data?.[0]?.id
  const detail = useQuery({ queryKey: ['recommendation-run', activeId], queryFn: () => getRecommendationRun(activeId!), enabled: !!activeId })

  // The run immediately older than the active one (list is newest-first).
  const runs = list.data ?? []
  const activeIndex = runs.findIndex((r) => r.id === activeId)
  const prevRunId = activeIndex >= 0 && activeIndex + 1 < runs.length ? runs[activeIndex + 1].id : undefined
  const prevDetail = useQuery({
    queryKey: ['recommendation-run', prevRunId],
    queryFn: () => getRecommendationRun(prevRunId!),
    enabled: comparing && !!prevRunId,
  })
  const diff = useMemo(
    () => (prevDetail.data && detail.data ? diffRecommendationRuns(prevDetail.data.actions, detail.data.actions) : []),
    [prevDetail.data, detail.data],
  )

  const generateTask = getTask(taskId)
  const isGenerating = generateTask?.status === 'queued' || generateTask?.status === 'running'

  useEffect(() => {
    if (generateTask?.status === 'succeeded') {
      queryClient.invalidateQueries({ queryKey: ['recommendations', portfolioId] })
    }
  }, [generateTask?.status, portfolioId, queryClient])

  const onGenerate = async () => {
    try {
      const id = await enqueueRecommendation(portfolioId, '调仓建议')
      setTaskId(id)
    } catch (err) {
      toast.error(getApiErrorMessage(err))
    }
  }

  const execute = useMutation({
    mutationFn: (id: string) => executeRecommendation(id),
    onSuccess: () => {
      toast.success('已按建议执行：持仓和现金已被覆盖，成本基准需要重新录入')
      queryClient.invalidateQueries({ queryKey: ['portfolio', portfolioId] })
      queryClient.invalidateQueries({ queryKey: ['recommendations', portfolioId] })
      queryClient.invalidateQueries({ queryKey: ['recommendation-run', activeId] })
      // Executing rewrites the holdings server-side, so the list card's
      // 持仓/现金 and the dashboard's 总投入/今日盈亏 are now stale too.
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
      queryClient.invalidateQueries({ queryKey: ['dashboard'] })
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  const grouped = useMemo(() => groupActions(detail.data?.actions ?? []), [detail.data?.actions])
  // Actions have no risk_note of their own; it lives on the target with the same code.
  const targetsByCode = useMemo(
    () => new Map((detail.data?.targets ?? []).map((t) => [t.code, t])),
    [detail.data?.targets],
  )

  if (list.isLoading) return <Skeleton className="h-40 w-full" />
  if (list.isError) return <ErrorState error={list.error} onRetry={() => list.refetch()} />

  return (
    <div className="space-y-4">
      {confirmDialog}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="text-sm text-muted-foreground">
          {detail.data
            ? `总资产 ${formatMoney(detail.data.total_asset_amount)} · 现金 ${formatMoney(detail.data.cash_amount)} · 风险档位 ${RISK_LABELS[detail.data.risk_profile] ?? detail.data.risk_profile}`
            : '暂无最新建议'}
        </div>
        <Button onClick={onGenerate} disabled={isGenerating}>{isGenerating ? '生成中...' : '生成今日建议'}</Button>
      </div>

      {list.data?.length === 0 ? (
        <EmptyState title="暂无调仓建议" hint="生成一次建议后会在这里展示买入、卖出、持有和观察项" />
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-[260px_1fr]">
          <Card>
            <CardHeader><CardTitle className="text-base">历史建议</CardTitle></CardHeader>
            <CardContent className="space-y-2">
              {list.data?.map((run) => (
                <button
                  key={run.id}
                  type="button"
                  className={`block w-full rounded-md border px-3 py-2 text-left text-sm ${activeId === run.id ? 'border-primary bg-primary/5' : 'border-border'}`}
                  onClick={() => setSelectedId(run.id)}
                >
                  <div>{formatDateTime(run.created_at)}</div>
                  <div className="text-xs text-muted-foreground">{runStatusLabel(run.status)} · {run.actions_count} 个动作</div>
                </button>
              ))}
            </CardContent>
          </Card>

          <div className="space-y-4">
            {detail.isLoading ? <Skeleton className="h-48 w-full" /> : null}
            {detail.isError ? <ErrorState error={detail.error} onRetry={() => detail.refetch()} /> : null}
            {detail.data?.status === 'failed' ? (
              <Card className="border-destructive/30 bg-destructive/5">
                <CardHeader className="pb-2"><CardTitle className="text-base">生成失败</CardTitle></CardHeader>
                <CardContent className="space-y-2 text-sm text-muted-foreground">
                  <p>{detail.data.error_message || '未记录失败原因，可在设置中检查 AI 配置后重试。'}</p>
                  <Button size="sm" variant="outline" onClick={onGenerate} disabled={isGenerating}>重新生成</Button>
                </CardContent>
              </Card>
            ) : null}
            {detail.data && detail.data.status !== 'failed' ? (
              <>
                {detail.data.report ? (
                  <Card>
                    <CardHeader><CardTitle className="text-base">AI 调仓说明</CardTitle></CardHeader>
                    <CardContent>
                      <div className="markdown">
                        <ReactMarkdown remarkPlugins={[remarkGfm]}>{detail.data.report}</ReactMarkdown>
                      </div>
                    </CardContent>
                  </Card>
                ) : null}

                <p className="text-sm text-muted-foreground">
                  {(() => {
                    const buy = grouped.buy.reduce((s, a) => s + a.amount, 0)
                    const sell = grouped.sell.reduce((s, a) => s + a.amount, 0)
                    return `买入合计 ${formatMoney(buy)} · 卖出合计 ${formatMoney(sell)} · 净现金变动 ${formatMoney(sell - buy)}`
                  })()}
                </p>

                <div className="flex flex-wrap gap-2">
                  {tradeListText(detail.data.actions) ? (
                    <Button variant="outline" onClick={() => void copyTradeList(detail.data.actions)}>
                      复制交易清单
                    </Button>
                  ) : null}
                  {detail.data.status === 'completed' ? (
                    <Button
                      variant="outline"
                      onClick={() => void confirm({
                        // Executing replaces the whole holdings table server-side: the
                        // manually entered cost basis is dropped and cannot be restored,
                        // so the prompt has to name that instead of sounding like a flag.
                        title: '确认改写这个组合的持仓？',
                        description: `将执行 ${grouped.buy.length} 笔买入、${grouped.sell.length} 笔卖出，直接覆盖当前持仓和现金，成本基准会丢失，此操作无法撤销。\n建议先在组合页导出备份。`,
                        confirmLabel: '改写持仓',
                        destructive: true,
                      }).then((ok) => { if (ok) execute.mutate(detail.data.id) })}
                      disabled={execute.isPending}
                    >
                      按建议更新持仓
                    </Button>
                  ) : null}
                  {prevRunId ? (
                    <Button variant="ghost" onClick={() => setComparing((v) => !v)}>
                      {comparing ? '收起对比' : '对比上一份'}
                    </Button>
                  ) : null}
                </div>

                {comparing && prevRunId ? (
                  <Card>
                    <CardHeader><CardTitle className="text-base">变化对比</CardTitle></CardHeader>
                    <CardContent className="space-y-1 text-sm">
                      {prevDetail.isLoading ? <Skeleton className="h-16 w-full" /> : null}
                      {prevDetail.isError ? <ErrorState error={prevDetail.error} onRetry={() => prevDetail.refetch()} /> : null}
                      {prevDetail.data && diff.length === 0 ? (
                        <p className="text-muted-foreground">与上一份建议相比无动作变化。</p>
                      ) : null}
                      {diff.map((d) => (
                        <div key={d.code} className="flex items-center justify-between border-b border-border pb-1">
                          <span className="text-foreground">{d.name}<span className="ml-1 text-xs text-muted-foreground">{d.code}</span></span>
                          <span className="text-muted-foreground">{actionText(d.prev)} → {actionText(d.curr)}</span>
                        </div>
                      ))}
                    </CardContent>
                  </Card>
                ) : null}
                {(['buy', 'sell', 'hold', 'watch'] as RecommendationActionType[]).map((type) => (
                  <ActionGroup key={type} type={type} actions={grouped[type]} targets={targetsByCode} />
                ))}
                {detail.data.warnings.length > 0 ? (
                  <Card>
                    <CardHeader><CardTitle className="text-base">警告 ({detail.data.warnings.length})</CardTitle></CardHeader>
                    <CardContent className="space-y-1 text-sm text-muted-foreground">
                      {detail.data.warnings.map((warning) => <p key={warning}>{warning}</p>)}
                    </CardContent>
                  </Card>
                ) : null}
              </>
            ) : null}
          </div>
        </div>
      )}
    </div>
  )
}

function groupActions(actions: RecommendationAction[]): Record<RecommendationActionType, RecommendationAction[]> {
  return {
    buy: actions.filter((a) => a.type === 'buy'),
    sell: actions.filter((a) => a.type === 'sell'),
    hold: actions.filter((a) => a.type === 'hold'),
    watch: actions.filter((a) => a.type === 'watch'),
  }
}

function ActionGroup({
  type,
  actions,
  targets,
}: {
  type: RecommendationActionType
  actions: RecommendationAction[]
  targets: Map<string, RecommendationTarget>
}) {
  if (actions.length === 0) return null
  const placeholder = AMOUNT_PLACEHOLDER[type]
  return (
    <Card>
      <CardHeader><CardTitle className="text-base">{ACTION_LABEL[type]}</CardTitle></CardHeader>
      <CardContent className="space-y-2">
        {actions.map((action) => {
          const target = targets.get(action.code)
          const riskNote = target?.risk_note
          return (
            <div key={`${action.type}-${action.code}`} className="grid grid-cols-1 gap-1 border-b border-border pb-2 text-sm md:grid-cols-[120px_1fr_120px]">
              <div className="font-medium">
                {action.name || action.code}
                {target?.is_new_sector ? (
                  <span className="ml-1 rounded bg-primary/10 px-1 py-0.5 text-[10px] text-primary">新领域</span>
                ) : null}
                <div className="text-xs text-muted-foreground">{action.code}</div>
              </div>
              <div className="text-muted-foreground">
                {/* Reads as "this call, at NN confidence: <reason>". It belongs
                    with the claim, not with the money column on the right —
                    that one answers how much to invest, not how hard the
                    argument is. `!= null` because a confidence of 0 is a
                    statement the model made and the one most worth seeing. */}
                {target?.confidence != null ? (
                  <div className="mb-0.5"><ConfidenceBar value={target.confidence} /></div>
                ) : null}
                {action.reason}
                {/* The AI's reason and what the risk rules then did to the
                    amount are two different claims. Run together after a 「·」
                    they read as one sentence from the model, which is the
                    opposite of the point — these say the number on the right is
                    not the number the model asked for. */}
                {action.warning ? (
                  <div className="mt-0.5 text-xs text-foreground/70">{action.warning}</div>
                ) : null}
                {riskNote ? <div>风险提示：{riskNote}</div> : null}
              </div>
              <div className="text-right">
                {placeholder ? <span className="text-muted-foreground">{placeholder}</span> : formatMoney(action.amount)}
                <div className="text-xs text-muted-foreground">{(action.current_weight * 100).toFixed(1)}% → {(action.target_weight * 100).toFixed(1)}%</div>
              </div>
            </div>
          )
        })}
      </CardContent>
    </Card>
  )
}
