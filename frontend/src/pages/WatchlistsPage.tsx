import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import {
  createWatchlist,
  deleteWatchlist,
  listWatchlists,
  type WatchlistItem,
} from '@/lib/watchlist-api'

export function WatchlistsPage() {
  const queryClient = useQueryClient()
  const { data, isLoading } = useQuery({ queryKey: ['watchlists'], queryFn: listWatchlists })

  const [name, setName] = useState('')
  const [codes, setCodes] = useState('')
  const [error, setError] = useState('')

  const create = useMutation({
    mutationFn: () => {
      if (!name.trim()) throw new Error('请填写名称')
      const items: WatchlistItem[] = codes
        .split(/[,\s]+/)
        .map((c) => c.trim())
        .filter(Boolean)
        .map((code) => ({ code, note: '' }))
      return createWatchlist({ name: name.trim(), items })
    },
    onSuccess: () => {
      setName('')
      setCodes('')
      queryClient.invalidateQueries({ queryKey: ['watchlists'] })
    },
    onError: (err) => setError(err instanceof Error ? err.message : '创建失败'),
  })

  const del = useMutation({
    mutationFn: (id: string) => deleteWatchlist(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['watchlists'] }),
  })

  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-bold text-foreground">观察名单</h1>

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
              value={codes}
              onChange={(e) => setCodes(e.target.value)}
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
              <div className="flex flex-wrap gap-2">
                {wl.items.map((it) => (
                  <span key={it.code} className="rounded-md bg-muted px-2 py-1 text-xs">
                    {it.code}
                  </span>
                ))}
                {wl.items.length === 0 && <span className="text-sm text-muted-foreground">无标的</span>}
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}
