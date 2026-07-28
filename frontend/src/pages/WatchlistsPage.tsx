import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { Briefcase, Pencil, Plus, RefreshCw, StickyNote, Trash2, X } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { EmptyState } from '@/components/states'
import { Delta } from '@/components/Delta'
import { QUOTES_QUERY_KEY, useQuotes } from '@/lib/use-quotes'
import { getPortfolio, listPortfolios, updatePortfolio } from '@/lib/portfolio-api'
import { looksLikeAShare, toQuoteDisplay } from '@/lib/quote-display'
import {
  createWatchlist,
  deleteWatchlist,
  listWatchlists,
  updateWatchlist,
  type Watchlist,
  type WatchlistItem,
} from '@/lib/watchlist-api'
import type { AssetQuote } from '@/types'

function QuoteRow({
  code,
  note,
  quote,
  loading,
  failed,
}: {
  code: string
  note?: string
  quote?: AssetQuote
  loading: boolean
  /** The batch request itself failed — distinct from "this code wasn't priced". */
  failed?: boolean
}) {
  const label = (text: string, emphasize: boolean) => (
    <span className="flex min-w-0 flex-col">
      <span className={emphasize ? 'truncate text-sm font-medium text-foreground' : 'truncate text-sm'}>{text}</span>
      {note ? <span className="truncate text-xs text-muted-foreground">{note}</span> : null}
    </span>
  )
  if (loading) {
    return (
      <>
        {label(code, false)}
        <span className="text-xs text-muted-foreground">加载中…</span>
      </>
    )
  }
  if (failed && !quote) {
    return (
      <>
        {label(code, false)}
        <span className="text-xs text-muted-foreground">获取失败，请稍后重试</span>
      </>
    )
  }
  if (!quote) {
    return (
      <>
        {label(code, false)}
        {looksLikeAShare(code) ? (
          <span className="text-xs text-muted-foreground">获取失败（A 股需配置 TuShare token）</span>
        ) : (
          <span className="text-xs text-muted-foreground">获取失败</span>
        )}
      </>
    )
  }
  const display = toQuoteDisplay(quote)
  return (
    <>
      {label(display.label, true)}
      <span className="flex shrink-0 items-center gap-3 tabular-nums">
        {display.value && <span className="text-sm text-foreground">{display.value}</span>}
        {display.change != null && <Delta value={display.change} digits={2} className="text-xs" />}
        {display.changePct != null && <Delta value={display.changePct} percent arrow />}
      </span>
    </>
  )
}

export function WatchlistsPage() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const { data, isLoading } = useQuery({ queryKey: ['watchlists'], queryFn: listWatchlists })
  const codes = useMemo(
    () => Array.from(new Set((data ?? []).flatMap((wl) => wl.items.map((it) => it.code)))),
    [data],
  )
  // One batched request for the whole page; the TuShare token stays server-side.
  // Ask the hook, don't infer from the map: an empty map also means "the
  // request failed" and "nothing could be priced", and both used to render as
  // a permanent 加载中… — including the A-share-without-a-token case this page
  // writes a message for.
  const { byCode: quotes, isPending: quotesLoading, isError: quotesFailed } = useQuotes(codes)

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
    onError: (err) => toast.error(err instanceof Error ? err.message : '删除失败'),
  })

  const [sortByChange, setSortByChange] = useState(false)
  const pctOf = (code: string): number | null => {
    const q = quotes.get(code)
    return q ? toQuoteDisplay(q).changePct ?? null : null
  }
  const orderItems = (items: WatchlistItem[]): WatchlistItem[] =>
    sortByChange
      ? [...items].sort((a, b) => (pctOf(b.code) ?? -Infinity) - (pctOf(a.code) ?? -Infinity))
      : items

  const [editingId, setEditingId] = useState<string | null>(null)
  const [editName, setEditName] = useState('')
  const rename = useMutation({
    mutationFn: ({ wl, name }: { wl: Watchlist; name: string }) => updateWatchlist(wl.id, { name, items: wl.items }),
    onSuccess: () => {
      setEditingId(null)
      queryClient.invalidateQueries({ queryKey: ['watchlists'] })
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : '重命名失败'),
  })
  const submitRename = (wl: Watchlist) => {
    const name = editName.trim()
    if (name && name !== wl.name) rename.mutate({ wl, name })
    else setEditingId(null)
  }

  // Inline note editing, keyed by "<watchlist id>:<code>" so only one row is
  // open at a time across all cards.
  const [editingNote, setEditingNote] = useState<string | null>(null)
  const [noteDraft, setNoteDraft] = useState('')

  const [addInputs, setAddInputs] = useState<Record<string, string>>({})
  const updateItems = useMutation({
    mutationFn: ({ wl, items }: { wl: Watchlist; items: WatchlistItem[] }) =>
      updateWatchlist(wl.id, { name: wl.name, items }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['watchlists'] }),
    onError: (err) => toast.error(err instanceof Error ? err.message : '更新观察名单失败'),
  })
  const removeCode = (wl: Watchlist, code: string) =>
    updateItems.mutate({ wl, items: wl.items.filter((it) => it.code !== code) })
  const saveNote = (wl: Watchlist, code: string) => {
    const note = noteDraft.trim()
    setEditingNote(null)
    const current = wl.items.find((it) => it.code === code)
    if (!current || current.note === note) return
    updateItems.mutate({ wl, items: wl.items.map((it) => (it.code === code ? { ...it, note } : it)) })
  }
  const addCode = (wl: Watchlist) => {
    const code = (addInputs[wl.id] ?? '').trim()
    setAddInputs((prev) => ({ ...prev, [wl.id]: '' }))
    if (!code || wl.items.some((it) => it.code === code)) return
    updateItems.mutate({ wl, items: [...wl.items, { code, note: '' }] })
  }

  const goAnalyze = (code: string) => navigate(`/quick-analyze?code=${encodeURIComponent(code)}`)

  const portfolios = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })
  const [portfolioId, setPortfolioId] = useState('')
  const addToPortfolio = useMutation({
    mutationFn: async (code: string) => {
      const raw = window.prompt(`买入金额（${code}）`)
      if (!raw?.trim()) return null
      const amount = Number(raw)
      if (!Number.isFinite(amount) || amount <= 0) throw new Error('金额需为正数')
      const p = await getPortfolio(portfolioId)
      if (p.holdings.some((h) => h.code === code)) throw new Error(`组合「${p.name}」已持有 ${code}`)
      await updatePortfolio(p.id, {
        name: p.name,
        description: p.description,
        cash_amount: p.cash_amount,
        risk_profile: p.risk_profile,
        holdings: [...p.holdings, { code, amount }],
      })
      return p.name
    },
    onSuccess: (portfolioName) => {
      if (!portfolioName) return
      toast.success(`已加入组合「${portfolioName}」`)
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : '加入组合失败'),
  })
  const handleAddToPortfolio = (code: string) => {
    if (!portfolioId) {
      toast.error('先选择目标组合')
      return
    }
    addToPortfolio.mutate(code)
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-2xl font-bold text-foreground">观察名单</h1>
        <div className="flex items-center gap-2">
          <select
            className="rounded-md border border-border bg-background px-2 py-1.5 text-sm"
            value={portfolioId}
            onChange={(e) => setPortfolioId(e.target.value)}
            aria-label="加入组合目标"
          >
            <option value="">选择目标组合…</option>
            {portfolios.data?.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
          <Button
            variant={sortByChange ? 'secondary' : 'outline'}
            size="sm"
            onClick={() => setSortByChange((v) => !v)}
          >
            {sortByChange ? '默认排序' : '按涨跌幅排序'}
          </Button>
          <Button
            variant="outline"
            size="sm"
            onClick={() => queryClient.invalidateQueries({ queryKey: [QUOTES_QUERY_KEY] })}
          >
            <RefreshCw className="h-4 w-4" /> 刷新行情
          </Button>
        </div>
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

      {data && data.length === 0 && (
        <EmptyState title="还没有观察名单" hint="用上面的表单建一个，把关注的代码放进来" />
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((wl) => (
          <Card key={wl.id}>
            <CardHeader className="flex-row items-center justify-between gap-2">
              {editingId === wl.id ? (
                <Input
                  aria-label="重命名观察名单"
                  autoFocus
                  className="h-8 max-w-[12rem]"
                  value={editName}
                  onChange={(e) => setEditName(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') submitRename(wl)
                    else if (e.key === 'Escape') setEditingId(null)
                  }}
                />
              ) : (
                <CardTitle className="min-w-0 truncate">{wl.name}</CardTitle>
              )}
              <div className="flex shrink-0 items-center gap-1">
                {editingId === wl.id ? (
                  <>
                    <Button size="sm" onClick={() => submitRename(wl)} disabled={rename.isPending}>保存</Button>
                    <Button variant="ghost" size="sm" onClick={() => setEditingId(null)}>取消</Button>
                  </>
                ) : (
                  <Button variant="ghost" size="icon" aria-label="重命名" onClick={() => { setEditingId(wl.id); setEditName(wl.name) }}>
                    <Pencil className="h-4 w-4" />
                  </Button>
                )}
                <Button variant="ghost" size="icon" aria-label="删除" onClick={() => { if (confirm('确认删除该观察名单？')) del.mutate(wl.id) }}>
                  <Trash2 className="h-4 w-4" />
                </Button>
              </div>
            </CardHeader>
            <CardContent className="space-y-3">
              {wl.items.length === 0 ? (
                <span className="text-sm text-muted-foreground">无标的</span>
              ) : (
                <ul className="divide-y divide-border">
                  {orderItems(wl.items).map((it) => (
                    <li key={it.code} className="flex items-center gap-1">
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
                        className="flex min-w-0 flex-1 cursor-pointer items-center justify-between gap-3 rounded-md px-2 py-2 hover:bg-accent"
                      >
                        <QuoteRow code={it.code} note={it.note} quote={quotes.get(it.code)} loading={quotesLoading} failed={quotesFailed} />
                      </div>
                      {editingNote === `${wl.id}:${it.code}` ? (
                        <Input
                          aria-label={`备注 ${it.code}`}
                          autoFocus
                          className="h-8 max-w-[10rem] shrink-0"
                          value={noteDraft}
                          onChange={(e) => setNoteDraft(e.target.value)}
                          onBlur={() => saveNote(wl, it.code)}
                          onKeyDown={(e) => {
                            if (e.key === 'Enter') saveNote(wl, it.code)
                            else if (e.key === 'Escape') setEditingNote(null)
                          }}
                        />
                      ) : (
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={`编辑备注 ${it.code}`}
                          className="shrink-0 text-muted-foreground hover:text-primary"
                          onClick={() => {
                            setEditingNote(`${wl.id}:${it.code}`)
                            setNoteDraft(it.note ?? '')
                          }}
                        >
                          <StickyNote className="h-4 w-4" />
                        </Button>
                      )}
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`加入组合 ${it.code}`}
                        className="shrink-0 text-muted-foreground hover:text-primary"
                        onClick={() => handleAddToPortfolio(it.code)}
                        disabled={addToPortfolio.isPending}
                      >
                        <Briefcase className="h-4 w-4" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`移除 ${it.code}`}
                        className="shrink-0 text-muted-foreground hover:text-destructive"
                        onClick={() => removeCode(wl, it.code)}
                      >
                        <X className="h-4 w-4" />
                      </Button>
                    </li>
                  ))}
                </ul>
              )}
              <form
                className="flex gap-2"
                onSubmit={(e) => {
                  e.preventDefault()
                  addCode(wl)
                }}
              >
                <Input
                  placeholder="添加代码"
                  className="h-8"
                  value={addInputs[wl.id] ?? ''}
                  onChange={(e) => setAddInputs((prev) => ({ ...prev, [wl.id]: e.target.value }))}
                />
                <Button type="submit" variant="outline" size="sm" disabled={updateItems.isPending}>添加</Button>
              </form>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}
