import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { deletePortfolio, getPortfolio } from '@/lib/portfolio-api'

export function PortfolioDetailPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { data, isLoading, isError } = useQuery({
    queryKey: ['portfolio', id],
    queryFn: () => getPortfolio(id!),
    enabled: !!id,
  })

  const del = useMutation({
    mutationFn: () => deletePortfolio(id!),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
      navigate('/portfolios')
    },
  })

  if (isLoading) return <p className="text-sm text-slate-500">加载中…</p>
  if (isError || !data) return <p className="text-sm text-red-600">加载失败</p>

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-slate-950">{data.name}</h1>
          <p className="mt-1 text-sm text-slate-500">{data.description || '无描述'}</p>
        </div>
        <div className="flex gap-2">
          <Button asChild>
            <Link to={`/portfolios/${id}/analyze`}>立即分析</Link>
          </Button>
          <Button asChild variant="outline">
            <Link to={`/portfolios/${id}/history`}>历史</Link>
          </Button>
          <Button asChild variant="outline">
            <Link to={`/portfolios/${id}/performance`}>绩效</Link>
          </Button>
          <Button asChild variant="outline">
            <Link to={`/portfolios/${id}/edit`}>编辑</Link>
          </Button>
          <Button
            variant="destructive"
            onClick={() => {
              if (confirm('确认删除该组合及其所有历史？')) del.mutate()
            }}
          >
            删除
          </Button>
        </div>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>持仓 ({data.holdings.length})</CardTitle>
        </CardHeader>
        <CardContent>
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-slate-500">
                <th className="py-1">代码</th>
                <th className="py-1">金额</th>
              </tr>
            </thead>
            <tbody>
              {data.holdings.map((h) => (
                <tr key={h.code} className="border-t border-slate-100">
                  <td className="py-1.5 font-medium">{h.code}</td>
                  <td className="py-1.5">{h.amount}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>
    </div>
  )
}
