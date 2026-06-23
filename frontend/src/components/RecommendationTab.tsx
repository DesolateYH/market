import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { EmptyState, ErrorState } from '@/components/states'
import { useTaskCenter } from '@/components/task-center-context'
import {
  executeRecommendation,
  getRecommendationRun,
  listRecommendations,
  type RecommendationAction,
  type RecommendationActionType,
} from '@/lib/recommendation-api'

const ACTION_LABEL: Record<RecommendationActionType, string> = {
  buy: '买入',
  sell: '卖出',
  hold: '持有',
  watch: '观察',
}

export function RecommendationTab({ portfolioId }: { portfolioId: string }) {
  const queryClient = useQueryClient()
  const { enqueueRecommendation, getTask } = useTaskCenter()
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [taskId, setTaskId] = useState<string | null>(null)
  const list = useQuery({ queryKey: ['recommendations', portfolioId], queryFn: () => listRecommendations(portfolioId) })
  const activeId = selectedId ?? list.data?.[0]?.id
  const detail = useQuery({ queryKey: ['recommendation-run', activeId], queryFn: () => getRecommendationRun(activeId!), enabled: !!activeId })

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
      toast.error(err instanceof Error ? err.message : '生成失败')
    }
  }

  const execute = useMutation({
    mutationFn: (id: string) => executeRecommendation(id),
    onSuccess: () => {
      toast.success('已按建议更新组合')
      queryClient.invalidateQueries({ queryKey: ['portfolio', portfolioId] })
      queryClient.invalidateQueries({ queryKey: ['recommendations', portfolioId] })
      queryClient.invalidateQueries({ queryKey: ['recommendation-run', activeId] })
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : '执行失败'),
  })

  const grouped = useMemo(() => groupActions(detail.data?.actions ?? []), [detail.data?.actions])

  if (list.isLoading) return <Skeleton className="h-40 w-full" />
  if (list.isError) return <ErrorState onRetry={() => list.refetch()} />

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="text-sm text-muted-foreground">
          {detail.data ? `总资产 ¥${detail.data.total_asset_amount.toLocaleString()} · 现金 ¥${detail.data.cash_amount.toLocaleString()} · ${detail.data.risk_profile}` : '暂无最新建议'}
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
                  <div>{new Date(run.created_at).toLocaleString()}</div>
                  <div className="text-xs text-muted-foreground">{run.status} · {run.actions_count} 个动作</div>
                </button>
              ))}
            </CardContent>
          </Card>

          <div className="space-y-4">
            {detail.isLoading ? <Skeleton className="h-48 w-full" /> : null}
            {detail.isError ? <ErrorState onRetry={() => detail.refetch()} /> : null}
            {detail.data ? (
              <>
                {detail.data.status === 'completed' ? (
                  <Button variant="outline" onClick={() => execute.mutate(detail.data.id)} disabled={execute.isPending}>
                    标记已执行
                  </Button>
                ) : null}
                {(['buy', 'sell', 'hold', 'watch'] as RecommendationActionType[]).map((type) => (
                  <ActionGroup key={type} type={type} actions={grouped[type]} />
                ))}
                {detail.data.warnings.length > 0 ? (
                  <Card>
                    <CardHeader><CardTitle className="text-base">Warnings</CardTitle></CardHeader>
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

function ActionGroup({ type, actions }: { type: RecommendationActionType; actions: RecommendationAction[] }) {
  if (actions.length === 0) return null
  return (
    <Card>
      <CardHeader><CardTitle className="text-base">{ACTION_LABEL[type]}</CardTitle></CardHeader>
      <CardContent className="space-y-2">
        {actions.map((action) => (
          <div key={`${action.type}-${action.code}`} className="grid grid-cols-1 gap-1 border-b border-border pb-2 text-sm md:grid-cols-[120px_1fr_120px]">
            <div className="font-medium">
              {action.name || action.code}
              <div className="text-xs text-muted-foreground">{action.code}</div>
            </div>
            <div className="text-muted-foreground">{action.reason}{action.warning ? ` · ${action.warning}` : ''}</div>
            <div className="text-right">
              ¥{action.amount.toLocaleString()}
              <div className="text-xs text-muted-foreground">{(action.current_weight * 100).toFixed(1)}% → {(action.target_weight * 100).toFixed(1)}%</div>
            </div>
          </div>
        ))}
      </CardContent>
    </Card>
  )
}
