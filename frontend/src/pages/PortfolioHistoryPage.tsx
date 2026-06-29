import { Link, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ErrorState } from '@/components/states'
import { listRuns } from '@/lib/portfolio-api'

const statusLabels: Record<string, string> = {
  running: '进行中',
  completed: '完成',
  failed: '失败',
}

export function PortfolioHistoryPage() {
  const { id } = useParams()
  const { data, isLoading, isError, refetch } = useQuery({ queryKey: ['runs', id], queryFn: () => listRuns(id!), enabled: !!id })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-foreground">分析历史</h1>
        <Button asChild variant="outline">
          <Link to={`/portfolios/${id}`}>返回</Link>
        </Button>
      </div>

      {isLoading && <Skeleton className="h-32 w-full" />}
      {isError && <ErrorState onRetry={() => refetch()} />}
      {data && data.length === 0 && <p className="text-sm text-muted-foreground">还没有分析记录。</p>}

      {data && data.length > 0 && (
      <Card>
        <CardHeader><CardTitle>运行记录</CardTitle></CardHeader>
        <CardContent>
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-muted-foreground">
                <th className="py-1">时间</th>
                <th className="py-1">状态</th>
                <th className="py-1">触发</th>
                <th className="py-1">持仓</th>
                <th className="py-1">警告</th>
                <th className="py-1"></th>
              </tr>
            </thead>
            <tbody>
              {data?.map((run) => (
                <tr key={run.id} className="border-t border-border">
                  <td className="py-1.5">{new Date(run.started_at).toLocaleString()}</td>
                  <td className="py-1.5">{statusLabels[run.status] ?? run.status}</td>
                  <td className="py-1.5">{run.triggered_by}</td>
                  <td className="py-1.5">{run.holdings_count}</td>
                  <td className="py-1.5">{run.warnings_count}</td>
                  <td className="py-1.5">
                    <Link className="text-primary underline" to={`/portfolios/${id}/runs/${run.id}`}>
                      查看
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>
      )}
    </div>
  )
}
