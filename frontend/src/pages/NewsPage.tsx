import { useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ExternalLink, RefreshCw } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { EmptyState, ErrorState, PageHeader } from '@/components/states'
import { useAuth } from '@/components/auth-context'
import { cn } from '@/lib/utils'
import { listNews, listNewsFilters, refreshNews } from '@/lib/news-api'

function relativeTime(unixSeconds: number): string {
  if (!unixSeconds) return ''
  const diffMs = Date.now() - unixSeconds * 1000
  const mins = Math.floor(diffMs / 60_000)
  if (mins < 1) return '刚刚'
  if (mins < 60) return `${mins} 分钟前`
  const hours = Math.floor(mins / 60)
  if (hours < 24) return `${hours} 小时前`
  const days = Math.floor(hours / 24)
  if (days < 7) return `${days} 天前`
  return new Date(unixSeconds * 1000).toLocaleDateString()
}

function FilterChip({ active, onClick, children }: { active: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        'rounded-full border px-3 py-1 text-sm transition-colors',
        active ? 'border-primary bg-primary/10 text-primary' : 'border-border text-foreground/70 hover:bg-accent',
      )}
    >
      {children}
    </button>
  )
}

export function NewsPage() {
  const [source, setSource] = useState<string>('')
  const [category, setCategory] = useState<string>('')
  const { user } = useAuth()
  const queryClient = useQueryClient()

  const filters = useQuery({ queryKey: ['news-filters'], queryFn: listNewsFilters })
  const news = useQuery({
    queryKey: ['news', source, category],
    queryFn: () => listNews({ source: source || undefined, category: category || undefined, limit: 80 }),
    staleTime: 5 * 60_000,
    // The backend fetcher runs every ~20 min; keep an open page in sync.
    refetchInterval: 5 * 60_000,
  })

  const refresh = useMutation({
    mutationFn: refreshNews,
    onSuccess: (res) => {
      toast.success(`已抓取 ${res.fetched} 条资讯`)
      queryClient.invalidateQueries({ queryKey: ['news'] })
    },
    onError: () => toast.error('刷新失败，请稍后再试'),
  })

  return (
    <div className="space-y-6">
      <PageHeader
        title="财经资讯"
        subtitle="聚合各大财经网站的最新资讯，点击标题查看原文。"
        actions={
          user?.role === 'admin' ? (
            <Button variant="outline" size="sm" onClick={() => refresh.mutate()} disabled={refresh.isPending}>
              <RefreshCw className={cn('h-4 w-4', refresh.isPending && 'animate-spin')} /> 刷新
            </Button>
          ) : undefined
        }
      />

      <div className="space-y-2">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-xs text-muted-foreground">来源</span>
          <FilterChip active={source === ''} onClick={() => setSource('')}>全部</FilterChip>
          {filters.data?.sources.map((s) => (
            <FilterChip key={s.key} active={source === s.key} onClick={() => setSource(s.key)}>{s.label}</FilterChip>
          ))}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-xs text-muted-foreground">分类</span>
          <FilterChip active={category === ''} onClick={() => setCategory('')}>全部</FilterChip>
          {filters.data?.categories.map((c) => (
            <FilterChip key={c} active={category === c} onClick={() => setCategory(c)}>{c}</FilterChip>
          ))}
        </div>
      </div>

      {news.isLoading ? (
        <div className="space-y-3">
          {Array.from({ length: 6 }).map((_, i) => <Skeleton key={i} className="h-24 w-full" />)}
        </div>
      ) : null}
      {news.isError ? <ErrorState onRetry={() => news.refetch()} /> : null}
      {news.data && news.data.length === 0 ? (
        <EmptyState title="暂无资讯" hint="换个来源或分类，或稍后再试" />
      ) : null}

      {news.data && news.data.length > 0 ? (
        <div className="space-y-3">
          {news.data.map((item) => (
            <Card key={item.id} className="transition-colors hover:bg-accent/40">
              <CardContent className="p-4">
                <a href={item.url} target="_blank" rel="noopener noreferrer" className="group block space-y-1">
                  <div className="flex items-start justify-between gap-2">
                    <h2 className="text-base font-medium text-foreground group-hover:text-primary">{item.title}</h2>
                    <ExternalLink className="mt-1 h-4 w-4 shrink-0 text-muted-foreground" />
                  </div>
                  {item.summary ? <p className="line-clamp-2 text-sm text-muted-foreground">{item.summary}</p> : null}
                  <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                    <span className="rounded bg-muted px-1.5 py-0.5">{item.source_label}</span>
                    <span className="rounded bg-muted px-1.5 py-0.5">{item.category}</span>
                    <span>{relativeTime(item.published_at)}</span>
                  </div>
                </a>
              </CardContent>
            </Card>
          ))}
        </div>
      ) : null}
    </div>
  )
}
