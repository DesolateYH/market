import { useMemo, useState } from 'react'
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import type { UseQueryResult } from '@tanstack/react-query'
import { Link, useNavigate } from 'react-router-dom'
import { Plus, RefreshCw, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Delta } from '@/components/Delta'
import { getQuote } from '@/lib/quote-api'
import { looksLikeAShare, toQuoteDisplay } from '@/lib/quote-display'
import { fetchSettings } from '@/lib/settings-api'
import {
  createWatchlist,
  deleteWatchlist,
  listWatchlists,
  type WatchlistItem,
} from '@/lib/watchlist-api'
import type { AssetQuote } from '@/types'

function QuoteRow({
  code,
  query,
  hasToken,
}: {
  code: string
  query?: UseQueryResult<AssetQuote>
  hasToken: boolean
}) {
  if (!query || query.isPending) {
    return (
      <>
        <span className="min-w-0 truncate text-sm">{code}</span>
        <span className="text-xs text-muted-foreground">加载中…</span>
      </>
    )
  }
  if (query.isError) {
    return (
      <>
        <span className="min-w-0 truncate text-sm">{code}</span>
        {!hasToken && looksLikeAShare(code) ? (
          <Link
            to="/settings"
            onClick={(e) => e.stopPropagation()}
            className="text-xs text-muted-foreground underline"
          >
            需配置 token
          </Link>
        ) : (
          <span className="text-xs text-muted-foreground">获取失败</span>
        )}
      </>
    )
  }
  const display = toQuoteDisplay(query.data)
  return (
    <>
      <span className="min-w-0 truncate text-sm font-medium text-foreground">{display.label}</span>
      <span className="flex shrink-0 items-center gap-3 tabular-nums">
        {display.value && <span className="text-sm text-foreground">{display.value}</span>}
        {display.changePct != null && <Delta value={display.changePct} percent arrow />}
      </span>
    </>
  )
}

export function WatchlistsPage() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const { data, isLoading } = useQuery({ queryKey: ['watchlists'], queryFn: listWatchlists })
  const { data: settings } = useQuery({ queryKey: ['settings'], queryFn: fetchSettings })
  const token = settings?.ai_config.tushare_token ?? ''

  const codes = useMemo(
    () => Array.from(new Set((data ?? []).flatMap((wl) => wl.items.map((it) => it.code)))),
    [data],
  )

  const quoteQueries = useQueries({
    queries: codes.map((code) => ({
      queryKey: ['quote', code, token],
      queryFn: () => getQuote(code, token),
      staleTime: 30_000,
      retry: false,
    })),
  })
  const quoteByCode = new Map<string, UseQueryResult<AssetQuote>>(
    codes.map((code, i) => [code, quoteQueries[i]]),
  )

  const [name, setName] = useState('')
  const [codesInput, setCodesInput] = useState('')
  const [error, setError] = useState('')

  const create = useMutation({
    mutationFn: () => {
      if (!name.trim()) throw new Error('请填写名称')
      const items: WatchlistItem[] = codesInput
        .split(/[,\s]+/)
        .map((c) => c.trim())
        .filter(Boolean)
        .map((code) => ({ code, note: '' }))
      return createWatchlist({ name: name.trim(), items })
    },
    onSuccess: () => {
      setName('')
      setCodesInput('')
      queryClient.invalidateQueries({ queryKey: ['watchlists'] })
    },
    onError: (err) => setError(err instanceof Error ? err.message : '创建失败'),
  })

  const del = useMutation({
    mutationFn: (id: string) => deleteWatchlist(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['watchlists'] }),
  })

  const goAnalyze = (code: string) => navigate(`/quick-analyze?code=${encodeURIComponent(code)}`)

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-foreground">观察名单</h1>
        <Button
          variant="outline"
          size="sm"
          onClick={() => queryClient.invalidateQueries({ queryKey: ['quote'] })}
        >
          <RefreshCw className="h-4 w-4" /> 刷新行情
        </Button>
      </div>

      <Card className="max-w-2xl">
        <CardHeader><CardTitle>新建观察名单</CardTitle></CardHeader>
        <CardContent>
          <form
            className="space-y-3"
            onSubmit={(e) => {
              e.preventDefault()
              setError('')
              create.mutate()
            }}
          >
            <Input placeholder="名称" value={name} onChange={(e) => setName(e.target.value)} />
            <Input
              placeholder="代码，逗号或空格分隔 (如 NVDA, TSM, 000001)"
              value={codesInput}
              onChange={(e) => setCodesInput(e.target.value)}
            />
            {error && <p className="text-sm text-destructive">{error}</p>}
            <Button type="submit" disabled={create.isPending}>
              <Plus className="h-4 w-4" /> 创建
            </Button>
          </form>
        </CardContent>
      </Card>

      {isLoading && <Skeleton className="h-32 w-full" />}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((wl) => (
          <Card key={wl.id}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle>{wl.name}</CardTitle>
              <Button variant="ghost" size="icon" onClick={() => del.mutate(wl.id)}>
                <Trash2 className="h-4 w-4" />
              </Button>
            </CardHeader>
            <CardContent>
              {wl.items.length === 0 ? (
                <span className="text-sm text-muted-foreground">无标的</span>
              ) : (
                <ul className="divide-y divide-border">
                  {wl.items.map((it) => (
                    <li key={it.code}>
                      <div
                        role="button"
                        tabIndex={0}
                        onClick={() => goAnalyze(it.code)}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter' || e.key === ' ') {
                            e.preventDefault()
                            goAnalyze(it.code)
                          }
                        }}
                        className="flex cursor-pointer items-center justify-between gap-3 rounded-md px-2 py-2 hover:bg-accent"
                      >
                        <QuoteRow code={it.code} query={quoteByCode.get(it.code)} hasToken={!!token} />
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}
