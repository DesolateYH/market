import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Briefcase, Plus } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { listPortfolios } from '@/lib/portfolio-api'

export function PortfoliosPage() {
  const { data, isLoading, isError } = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-slate-950">组合</h1>
        <Button asChild>
          <Link to="/portfolios/new">
            <Plus className="h-4 w-4" /> 新建组合
          </Link>
        </Button>
      </div>

      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {isError && <p className="text-sm text-red-600">加载失败</p>}

      {data && data.length === 0 && (
        <Card>
          <CardContent className="flex flex-col items-center gap-3 py-12 text-center text-slate-500">
            <Briefcase className="h-8 w-8" />
            <p>还没有组合。点击「新建组合」开始。</p>
          </CardContent>
        </Card>
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
        {data?.map((p) => (
          <Link key={p.id} to={`/portfolios/${p.id}`}>
            <Card className="transition-colors hover:border-slate-400">
              <CardHeader>
                <CardTitle>{p.name}</CardTitle>
              </CardHeader>
              <CardContent>
                <p className="text-sm text-slate-500">{p.description || '无描述'}</p>
                <p className="mt-2 text-xs text-slate-400">{p.holdings_count} 个持仓</p>
              </CardContent>
            </Card>
          </Link>
        ))}
      </div>
    </div>
  )
}
