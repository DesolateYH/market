import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from 'react-router-dom'
import { Briefcase, Pencil, Plus, RefreshCw, StickyNote, Trash2, X } from 'lucide-react'
import { toast } from 'sonner'
import { parseWatchlistPaste } from '@/lib/watchlist-paste'
import { aggregatePositions } from '@/lib/account-holdings'
import { formatMoney } from '@/lib/format-number'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useConfirm } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { Select } from '@/components/ui/select'
import { ToggleButton } from '@/components/ui/toggle'
import { EmptyState, ErrorState, PageHeader } from '@/components/states'
import { Delta } from '@/components/Delta'
import { useIsMobile } from '@/hooks/use-mobile'
import { WatchlistRowActions } from '@/mobile/WatchlistRowActions'
import { ListSkeleton } from '@/mobile/ListSkeleton'
import { relativeTime } from '@/lib/relative-time'
import { QUOTES_QUERY_KEY, useQuotes } from '@/lib/use-quotes'
import { addHolding, listPortfolios, type HoldingInput } from '@/lib/portfolio-api'
import { looksLikeAShare, staleChangeNote, todayChangePct, toQuoteDisplay } from '@/lib/quote-display'
import {
  createWatchlist,
  deleteWatchlist,
  listWatchlists,
  updateWatchlist,
  type Watchlist,
  type WatchlistItem,
} from '@/lib/watchlist-api'
import type { AssetQuote } from '@/types'
import { getApiErrorMessage } from '@/lib/api'
import { FormError } from '@/components/ui/form-error'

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
  // Same basis as 今日盈亏 / 今日异动: a fund's NAV change belongs to the session
  // it was published for, so before this morning's NAV lands there is no
  // today's change to show — and sorting must not rank it against live prices.
  const todayPct = todayChangePct(quote)
  const staleNote = staleChangeNote(quote)
  return (
    <>
      {label(display.label, true)}
      <span className="flex shrink-0 items-center gap-3 tabular-nums">
        {display.value && (
          <span className="flex flex-col items-end">
            <span className="text-sm text-foreground">{display.value}</span>
            {/* A fund's NAV is usually the previous session's; say which day it is. */}
            {display.asOf && <span className="text-xs text-muted-foreground">{display.asOf}</span>}
          </span>
        )}
        {display.change != null && <Delta value={display.change} digits={2} className="text-xs" />}
        {todayPct != null ? (
          <Delta value={todayPct} percent arrow />
        ) : (
          <span
            className="font-semibold tabular-nums text-muted-foreground"
            title={staleNote ?? '暂无今日涨跌'}
          >
            —
          </span>
        )}
      </span>
    </>
  )
}

export function WatchlistsPage() {
  const isMobile = useIsMobile()
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()
  const navigate = useNavigate()
  const { data, isLoading, isError, error: listError, refetch } = useQuery({ queryKey: ['watchlists'], queryFn: listWatchlists })
  const codes = useMemo(
    () => Array.from(new Set((data ?? []).flatMap((wl) => wl.items.map((it) => it.code)))),
    [data],
  )
  // One batched request for the whole page; the TuShare token stays server-side.
  // Ask the hook, don't infer from the map: an empty map also means "the
  // request failed" and "nothing could be priced", and both used to render as
  // a permanent 加载中… — including the A-share-without-a-token case this page
  // writes a message for.
  const {
    byCode: quotes,
    isPending: quotesLoading,
    isError: quotesFailed,
    isFetching: quotesFetching,
    dataUpdatedAt: quotesUpdatedAt,
  } = useQuotes(codes)
  // Only when the batch itself came back: a failed request says nothing about
  // the token.
  const missingAShares =
    !quotesLoading && !quotesFailed && codes.some((c) => looksLikeAShare(c) && !quotes.has(c))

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
    onError: (err) => setError(getApiErrorMessage(err)),
  })

  const del = useMutation({
    mutationFn: (id: string) => deleteWatchlist(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['watchlists'] }),
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  const [sortByChange, setSortByChange] = useState(false)
  const pctOf = (code: string): number | null => {
    const q = quotes.get(code)
    return q ? todayChangePct(q) : null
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
    onError: (err) => toast.error(getApiErrorMessage(err)),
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
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })
  // A single icon click removing a watched code deserves a way back; an undo
  // beats a confirm dialog on every removal.
  const removeCode = (wl: Watchlist, code: string) => {
    const before = wl.items
    updateItems.mutate(
      { wl, items: before.filter((it) => it.code !== code) },
      {
        onSuccess: () =>
          toast.success(`已移除 ${code}`, {
            action: { label: '撤销', onClick: () => updateItems.mutate({ wl, items: before }) },
          }),
      },
    )
  }
  const saveNote = (wl: Watchlist, code: string) => {
    const note = noteDraft.trim()
    setEditingNote(null)
    const current = wl.items.find((it) => it.code === code)
    if (!current || current.note === note) return
    updateItems.mutate({ wl, items: wl.items.map((it) => (it.code === code ? { ...it, note } : it)) })
  }
  // One box, one submit, however many codes: pasting a screener's output used to
  // be twenty separate adds. A single code is just the one-entry case of this.
  const addCode = (wl: Watchlist) => {
    const raw = addInputs[wl.id] ?? ''
    setAddInputs((prev) => ({ ...prev, [wl.id]: '' }))
    if (!raw.trim()) return
    const parsed = parseWatchlistPaste(raw, wl.items.map((it) => it.code))
    // Clearing the input silently looks the same as a successful add, so every
    // code that did not land says so.
    const skipped = [
      parsed.duplicates.length ? `${parsed.duplicates.join('、')} 已在该名单中` : '',
      parsed.repeated.length ? `${parsed.repeated.join('、')} 在这次粘贴里重复，只取第一条` : '',
    ].filter(Boolean)
    if (parsed.items.length === 0) {
      toast(skipped.join('；') || '没有解析出可添加的代码')
      return
    }
    if (skipped.length) toast(skipped.join('；'))
    if (parsed.items.length > 1) toast(`已添加 ${parsed.items.length} 个标的`)
    updateItems.mutate({ wl, items: [...wl.items, ...parsed.items] })
  }

  const goAnalyze = (code: string) => navigate(`/quick-analyze?code=${encodeURIComponent(code)}`)

  const portfolios = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })
  // A watchlist is "tracked but not held", and the most common thing that happens
  // to an entry is that you buy it — after which nothing here said so, and it went
  // on being watched as if it were still a candidate.
  const heldByCode = useMemo(() => {
    const map = new Map<string, { amount: number; books: string[] }>()
    for (const position of aggregatePositions(portfolios.data ?? [], new Map())) {
      map.set(position.code, { amount: position.amount, books: position.books.map((b) => b.name) })
    }
    return map
  }, [portfolios.data])
  const [portfolioId, setPortfolioId] = useState('')
  // Which code is being added, and the two numbers for it. A window.prompt can
  // only ask for one value, so the cost basis — what the stop-loss alert and the
  // 持有收益 columns read — had nowhere to go.
  const [adding, setAdding] = useState<string | null>(null)
  const [addAmount, setAddAmount] = useState('')
  const [addCost, setAddCost] = useState('')
  const closeAddForm = () => {
    setAdding(null)
    setAddAmount('')
    setAddCost('')
  }
  const addToPortfolio = useMutation({
    mutationFn: async (code: string) => {
      const amount = Number(addAmount)
      if (addAmount.trim() === '' || !Number.isFinite(amount) || amount <= 0) {
        throw new Error('买入金额需为正数')
      }
      const holding: HoldingInput = { code, amount }
      if (addCost.trim() !== '') {
        const cost = Number(addCost)
        if (!Number.isFinite(cost) || cost <= 0) throw new Error('成本需为正数')
        holding.cost_amount = cost
        // A position's return is read as holding_gain / cost_amount, so deriving
        // the gain here is what makes the 持有收益 columns and a stop-loss alert
        // work for a position added this way.
        holding.holding_gain = Number((amount - cost).toFixed(2))
      }
      // One append, not read-the-book-and-write-it-all-back: that overwrote any
      // other change made in between, and its duplicate check raced the server's.
      await addHolding(portfolioId, holding)
      return portfolios.data?.find((p) => p.id === portfolioId)?.name ?? ''
    },
    onSuccess: (portfolioName) => {
      toast.success(portfolioName ? `已加入组合「${portfolioName}」` : '已加入组合')
      closeAddForm()
      queryClient.invalidateQueries({ queryKey: ['portfolios'] })
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })
  const handleAddToPortfolio = (code: string) => {
    if (!portfolioId) {
      toast.error('先选择目标组合')
      return
    }
    setAdding(code)
    setAddAmount('')
    setAddCost('')
  }

  return (
    <div className="space-y-5">
      {confirmDialog}
      <PageHeader
        title="观察名单"
        actions={
          <>
            <Select
              size="sm"
              className="w-auto"
              value={portfolioId}
              onChange={(e) => setPortfolioId(e.target.value)}
              aria-label="加入组合目标"
            >
              <option value="">选择目标组合…</option>
              {portfolios.data?.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </Select>
            <ToggleButton
              pressed={sortByChange}
              size="sm"
              onClick={() => setSortByChange((v) => !v)}
            >
              {sortByChange ? '默认排序' : '按涨跌幅排序'}
            </ToggleButton>
            {quotesUpdatedAt > 0 && (
              <span className="text-xs text-muted-foreground">
                行情更新于 {relativeTime(Math.floor(quotesUpdatedAt / 1000))}
              </span>
            )}
            <Button
              variant="outline"
              size="sm"
              disabled={quotesFetching}
              onClick={() => queryClient.invalidateQueries({ queryKey: [QUOTES_QUERY_KEY] })}
            >
              <RefreshCw className={quotesFetching ? 'h-4 w-4 animate-spin' : 'h-4 w-4'} /> 刷新行情
            </Button>
          </>
        }
      />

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
            <FormError error={error} />
            <Button type="submit" disabled={create.isPending}>
              <Plus className="h-4 w-4" /> 创建
            </Button>
          </form>
        </CardContent>
      </Card>

      {isLoading && (isMobile ? <ListSkeleton rows={4} label="正在加载观察名单" /> : <Skeleton className="h-32 w-full" />)}

      {isError && <ErrorState error={listError} onRetry={() => refetch()} />}

      {data && data.length === 0 && (
        <EmptyState title="还没有观察名单" hint="用上面的表单建一个，把关注的代码放进来" />
      )}

      {/* The per-row hint says a token is needed but not where it lives, and it
          cannot carry the link itself: each row is a role="button" that jumps to
          quick-analyze, and a nested link would be both unreachable and
          hijacked by the row's click handler. */}
      {missingAShares && (
        <p className="rounded-md border border-border bg-muted/40 px-3 py-2 text-sm text-muted-foreground">
          部分 A 股行情取不到：TuShare Token 按账号配置，不在「全局设置」里。
          <Link to="/accounts" className="ml-1 font-medium text-foreground underline underline-offset-2">
            前往账号管理 → AI 与数据源配置
          </Link>
        </p>
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((wl) => (
          <Card key={wl.id}>
            <CardHeader className="flex-row items-center justify-between gap-2">
              {editingId === wl.id ? (
                <Input
                  aria-label="重命名观察名单"
                  autoFocus
                  className="h-8 max-w-48"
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
                <Button variant="ghost" size="icon" aria-label="删除" onClick={() => void confirm({ title: '删除该观察名单？', confirmLabel: '删除', destructive: true }).then((ok) => { if (ok) del.mutate(wl.id) })}>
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
                    <li key={it.code} className={isMobile ? 'flex flex-wrap items-start gap-1' : 'flex items-center gap-1'}>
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
                      {/* One menu instead of three glyphs: at ~310px of row the
                          three icon buttons took a third of the width before the
                          fund was named, and 「已在哪几本账里持有」 lived in a
                          title attribute no phone can open. */}
                      {isMobile && (
                        <WatchlistRowActions
                          code={it.code}
                          addDisabled={addToPortfolio.isPending}
                          onEditNote={() => {
                            setEditingNote(`${wl.id}:${it.code}`)
                            setNoteDraft(it.note ?? '')
                          }}
                          onAddToPortfolio={() => handleAddToPortfolio(it.code)}
                          onRemove={() => removeCode(wl, it.code)}
                        />
                      )}
                      {heldByCode.has(it.code) ? (
                        <span
                          className={
                            isMobile
                              ? 'w-full px-2 pb-2 text-xs text-muted-foreground'
                              : 'shrink-0 rounded-full border border-border bg-muted px-2 py-0.5 text-xs text-muted-foreground'
                          }
                          title={isMobile ? undefined : `已在 ${heldByCode.get(it.code)!.books.join('、')} 持有`}
                        >
                          已持有 {formatMoney(heldByCode.get(it.code)!.amount)}
                          {isMobile ? `（${heldByCode.get(it.code)!.books.join('、')}）` : ''}
                        </span>
                      ) : null}
                      {isMobile && editingNote === `${wl.id}:${it.code}` ? (
                        <Input
                          aria-label={`备注 ${it.code}`}
                          autoFocus
                          className="mb-2 w-full"
                          value={noteDraft}
                          onChange={(e) => setNoteDraft(e.target.value)}
                          onBlur={() => saveNote(wl, it.code)}
                          onKeyDown={(e) => {
                            if (e.key === 'Enter') saveNote(wl, it.code)
                            else if (e.key === 'Escape') setEditingNote(null)
                          }}
                        />
                      ) : null}
                      {!isMobile && editingNote === `${wl.id}:${it.code}` ? (
                        <Input
                          aria-label={`备注 ${it.code}`}
                          autoFocus
                          className="h-8 max-w-40 shrink-0"
                          value={noteDraft}
                          onChange={(e) => setNoteDraft(e.target.value)}
                          onBlur={() => saveNote(wl, it.code)}
                          onKeyDown={(e) => {
                            if (e.key === 'Enter') saveNote(wl, it.code)
                            else if (e.key === 'Escape') setEditingNote(null)
                          }}
                        />
                      ) : !isMobile ? (
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={`编辑备注 ${it.code}`}
                          title="编辑备注"
                          className="shrink-0 text-muted-foreground hover:text-primary"
                          onClick={() => {
                            setEditingNote(`${wl.id}:${it.code}`)
                            setNoteDraft(it.note ?? '')
                          }}
                        >
                          <StickyNote className="h-4 w-4" />
                        </Button>
                      ) : null}
                      {!isMobile && (
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`加入组合 ${it.code}`}
                        title="加入组合"
                        className="shrink-0 text-muted-foreground hover:text-primary"
                        onClick={() => handleAddToPortfolio(it.code)}
                        disabled={addToPortfolio.isPending}
                      >
                        <Briefcase className="h-4 w-4" />
                      </Button>
                      )}
                      {!isMobile && (
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`移除 ${it.code}`}
                        title="从名单移除"
                        className="shrink-0 text-muted-foreground hover:text-destructive"
                        onClick={() => removeCode(wl, it.code)}
                      >
                        <X className="h-4 w-4" />
                      </Button>
                      )}
                      {adding === it.code && (
                        <form
                          className="flex w-full flex-wrap items-center gap-2 pl-2"
                          onSubmit={(e) => {
                            e.preventDefault()
                            addToPortfolio.mutate(it.code)
                          }}
                        >
                          <Input
                            aria-label={`买入金额 ${it.code}`}
                            placeholder="买入金额"
                            autoFocus
                            className="h-8 max-w-32"
                            value={addAmount}
                            onChange={(e) => setAddAmount(e.target.value)}
                          />
                          <Input
                            aria-label={`成本 ${it.code}`}
                            placeholder="成本（选填）"
                            className="h-8 max-w-32"
                            value={addCost}
                            onChange={(e) => setAddCost(e.target.value)}
                          />
                          <Button type="submit" size="sm" aria-label={`确认加入 ${it.code}`} disabled={addToPortfolio.isPending}>
                            {addToPortfolio.isPending ? '加入中…' : '确认'}
                          </Button>
                          <Button type="button" variant="ghost" size="sm" aria-label={`取消加入 ${it.code}`} onClick={closeAddForm}>
                            取消
                          </Button>
                        </form>
                      )}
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
                {/* A textarea, not an Input: <input type="text"> strips newlines
                    from a pasted value, so a pasted list would silently collapse
                    into one code with a very long note. */}
                <textarea
                  rows={1}
                  placeholder="添加代码（可一次粘贴多个，换行或逗号分隔；「代码 备注」也认）"
                  aria-label={`添加代码到 ${wl.name}`}
                  className="min-h-8 w-full rounded-md border border-input bg-transparent px-2 py-1 text-sm max-md:text-base"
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
