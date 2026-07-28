import { useEffect, useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ExternalLink, RefreshCw, Sparkles } from 'lucide-react'
import { toast } from 'sonner'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { AIDisclaimer } from '@/components/AIDisclaimer'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { EmptyState, ErrorState, PageHeader } from '@/components/states'
import { useAuth } from '@/components/auth-context'
import { cn } from '@/lib/utils'
import { listNews, listNewsFilters, refreshNews, getNewsDigest, listNewsDigests, refreshNewsDigest, listRelevantNews, type IndustryImpact } from '@/lib/news-api'
import { relativeTime } from '@/lib/relative-time'
import { formatDateTime } from '@/lib/format-date'
import { getApiErrorMessage } from '@/lib/api'

// 红涨绿跌, same as every price on the screen: a green 利好 next to a red gain
// reads as a contradiction to a CN investor.
const SENTIMENT_STYLE: Record<IndustryImpact['sentiment'], { label: string; cls: string }> = {
  positive: { label: '利好', cls: 'border-up/40 bg-up/10 text-up' },
  negative: { label: '利空', cls: 'border-down/40 bg-down/10 text-down' },
  neutral: { label: '中性', cls: 'border-border bg-muted text-muted-foreground' },
}

function DigestPanel() {
  const digest = useQuery({ queryKey: ['news-digest'], queryFn: getNewsDigest, staleTime: 5 * 60_000 })
  const history = useQuery({ queryKey: ['news-digests'], queryFn: () => listNewsDigests(20), staleTime: 5 * 60_000 })
  const [selectedId, setSelectedId] = useState('')
  const { user } = useAuth()
  const queryClient = useQueryClient()
  const generate = useMutation({
    mutationFn: refreshNewsDigest,
    onSuccess: (res) => {
      if (res.skipped) {
        toast.info('暂无新文章可解读，或未配置全局解读 AI')
        return
      }
      toast.success('已生成新的资讯解读')
      queryClient.invalidateQueries({ queryKey: ['news-digest'] })
      queryClient.invalidateQueries({ queryKey: ['news-digests'] })
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })
  const generateButton =
    user?.role === 'admin' ? (
      <Button variant="outline" size="sm" onClick={() => generate.mutate()} disabled={generate.isPending}>
        <Sparkles className={cn('h-4 w-4', generate.isPending && 'animate-pulse')} /> 生成解读
      </Button>
    ) : null
  if (digest.isLoading) return null
  if (digest.isError) {
    return (
      <Card>
        <CardContent className="flex items-center justify-between p-4 text-sm text-muted-foreground">
          <span>解读加载失败。</span>
          <Button variant="outline" size="sm" onClick={() => digest.refetch()}>重试</Button>
        </CardContent>
      </Card>
    )
  }
  const completedHistory = (history.data ?? []).filter((it) => it.status === 'completed')
  const d = (selectedId && completedHistory.find((it) => it.id === selectedId)) || digest.data
  if (!d || d.status !== 'completed') {
    // /news/digest only returns completed digests, so a failed nightly run is
    // only visible through the history list — say so instead of implying that
    // nothing has run yet.
    const lastFailure = (history.data ?? []).find((it) => it.status === 'failed')
    return (
      <Card>
        <CardContent className="flex flex-wrap items-center justify-between gap-2 p-4 text-sm text-muted-foreground">
          {lastFailure ? (
            <span>
              上次生成失败（{formatDateTime(lastFailure.created_at)}）：
              {lastFailure.error_message || '未记录原因'}
            </span>
          ) : (
            <span>暂无资讯解读，等待下次定时生成。</span>
          )}
          {generateButton}
        </CardContent>
      </Card>
    )
  }
  return (
    <Card>
      <CardContent className="space-y-4 p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-base font-semibold">资讯解读</h2>
          <div className="flex items-center gap-2">
            {completedHistory.length > 1 && (
              <select
                className="rounded-md border border-border bg-background px-2 py-1 text-xs"
                value={selectedId}
                onChange={(e) => setSelectedId(e.target.value)}
                aria-label="往期解读"
              >
                <option value="">最新解读</option>
                {completedHistory.map((it) => (
                  <option key={it.id} value={it.id}>{formatDateTime(it.created_at)}</option>
                ))}
              </select>
            )}
            <span className="text-xs text-muted-foreground">
              更新于 {relativeTime(Math.floor(new Date(d.created_at).getTime() / 1000))} · 基于 {d.article_count} 篇
            </span>
            {generateButton}
          </div>
        </div>
        <div className="prose prose-sm max-w-none dark:prose-invert">
          <ReactMarkdown remarkPlugins={[remarkGfm]}>{d.summary}</ReactMarkdown>
        </div>
        {/* Disclaimer goes after the industry cards, i.e. at the end of the
            AI-written block. */}
        {d.industries.length > 0 ? (
          <div className="grid gap-2 sm:grid-cols-2">
            {d.industries.map((imp, i) => {
              const style = SENTIMENT_STYLE[imp.sentiment] ?? SENTIMENT_STYLE.neutral
              return (
                <div key={`${imp.industry}-${i}`} className={cn('rounded-lg border p-3', style.cls)}>
                  <div className="flex items-center justify-between">
                    <span className="font-medium text-foreground">{imp.industry}</span>
                    <span className="rounded px-1.5 py-0.5 text-xs">{style.label}</span>
                  </div>
                  <p className="mt-1 text-sm text-foreground/80">{imp.impact}</p>
                  {imp.articles.length > 0 ? (
                    <ul className="mt-1.5 space-y-0.5">
                      {imp.articles.slice(0, 3).map((title, j) => (
                        <li key={j} className="truncate text-xs text-muted-foreground">· {title}</li>
                      ))}
                    </ul>
                  ) : null}
                </div>
              )
            })}
          </div>
        ) : null}
        <AIDisclaimer />
      </CardContent>
    </Card>
  )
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
  const [keyword, setKeyword] = useState<string>('')
  const { user } = useAuth()
  const queryClient = useQueryClient()

  // The keyword is matched server-side across the whole cached feed, so debounce
  // the input instead of firing a query per keystroke.
  const [query, setQuery] = useState('')
  useEffect(() => {
    const timer = setTimeout(() => setQuery(keyword.trim()), 300)
    return () => clearTimeout(timer)
  }, [keyword])

  // "Mine" swaps the whole feed for items mentioning one of the user's
  // holdings; the source/category/keyword filters don't apply to it.
  const [scope, setScope] = useState<'all' | 'mine'>('all')
  const relevant = useQuery({
    queryKey: ['news-relevant'],
    queryFn: () => listRelevantNews(40),
    enabled: scope === 'mine',
    staleTime: 5 * 60_000,
  })

  const filters = useQuery({ queryKey: ['news-filters'], queryFn: listNewsFilters })
  const news = useQuery({
    queryKey: ['news', source, category, query],
    queryFn: () => listNews({ source: source || undefined, category: category || undefined, q: query || undefined, limit: 80 }),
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

  // One of the two feeds drives the list, depending on the scope chip.
  const active = scope === 'mine' ? relevant : news
  const visible = active.data ?? []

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

      <DigestPanel />

      <div className="space-y-2">
        {filters.isError && (
          <p className="text-xs text-muted-foreground">筛选选项加载失败，仅显示全部资讯。</p>
        )}
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-xs text-muted-foreground">范围</span>
          <FilterChip active={scope === 'all'} onClick={() => setScope('all')}>全部资讯</FilterChip>
          <FilterChip active={scope === 'mine'} onClick={() => setScope('mine')}>与我持仓相关</FilterChip>
        </div>
        <div className={cn('flex flex-wrap items-center gap-2', scope === 'mine' && 'hidden')}>
          <span className="text-xs text-muted-foreground">来源</span>
          <FilterChip active={source === ''} onClick={() => setSource('')}>全部</FilterChip>
          {filters.data?.sources.map((s) => (
            <FilterChip key={s.key} active={source === s.key} onClick={() => setSource(s.key)}>{s.label}</FilterChip>
          ))}
        </div>
        <div className={cn('flex flex-wrap items-center gap-2', scope === 'mine' && 'hidden')}>
          <span className="text-xs text-muted-foreground">分类</span>
          <FilterChip active={category === ''} onClick={() => setCategory('')}>全部</FilterChip>
          {filters.data?.categories.map((c) => (
            <FilterChip key={c} active={category === c} onClick={() => setCategory(c)}>{c}</FilterChip>
          ))}
        </div>
        <Input
          type="search"
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          placeholder="搜索标题或摘要"
          aria-label="搜索资讯"
          className={cn('max-w-xs', scope === 'mine' && 'hidden')}
        />
      </div>

      {active.isLoading ? (
        <div className="space-y-3">
          {Array.from({ length: 6 }).map((_, i) => <Skeleton key={i} className="h-24 w-full" />)}
        </div>
      ) : null}
      {active.isError ? <ErrorState onRetry={() => active.refetch()} /> : null}
      {active.data && visible.length === 0 ? (
        scope === 'mine' ? (
          <EmptyState title="暂无与持仓相关的资讯" hint="资讯里还没提到你的持仓；补全持仓中文名可以提高匹配率" />
        ) : query ? (
          <EmptyState title="没有匹配的资讯" hint="换个关键词试试" />
        ) : source || category ? (
          <EmptyState title="没有匹配的资讯" hint="换个来源或分类试试" />
        ) : (
          <EmptyState title="暂无资讯" hint="稍后再试，或等待下次自动抓取" />
        )
      ) : null}

      {active.data && visible.length > 0 ? (
        <div className="space-y-3">
          {visible.map((item) => (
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
