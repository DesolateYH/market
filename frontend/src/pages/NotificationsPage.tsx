import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { EmptyState, ErrorState } from '@/components/states'
import {
  deleteNotification,
  listNotifications,
  markAllRead,
  markRead,
  type Notification,
} from '@/lib/notification-api'
import { severityStyle } from '@/lib/severity'
import { formatDateTime } from '@/lib/format-date'

/** Where a notification came from, so the reader can jump straight to it. */
function detailLink(n: Notification): string | null {
  if (n.kind === 'alert') {
    return n.payload?.portfolio_id ? `/portfolios/${n.payload.portfolio_id}?tab=alerts` : '/alert-events'
  }
  return n.payload?.digest_id ? '/news' : null
}

// See AlertEventsPage: same one-page-at-a-time treatment.
const PAGE = 50

export function NotificationsPage() {
  const queryClient = useQueryClient()
  const [unreadOnly, setUnreadOnly] = useState(false)
  const [limit, setLimit] = useState(PAGE)
  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ['notifications', unreadOnly, limit],
    queryFn: () => listNotifications(unreadOnly, limit),
    // Only while paging — switching the unread filter must not keep the old list.
    placeholderData: (prev, prevQuery) => {
      const key = prevQuery?.queryKey as unknown[] | undefined
      return key && key[1] === unreadOnly ? prev : undefined
    },
  })
  const hasMore = (data?.length ?? 0) >= limit
  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ['notifications'] })
    queryClient.invalidateQueries({ queryKey: ['unread-count'] })
  }
  const read = useMutation({ mutationFn: (id: string) => markRead(id), onSuccess: invalidate })
  const allRead = useMutation({ mutationFn: () => markAllRead(), onSuccess: invalidate })
  const del = useMutation({ mutationFn: (id: string) => deleteNotification(id), onSuccess: invalidate })

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-foreground">通知</h1>
        <div className="flex gap-2">
          <Button variant={unreadOnly ? 'secondary' : 'outline'} onClick={() => setUnreadOnly((v) => !v)}>
            {unreadOnly ? '显示全部' : '只看未读'}
          </Button>
          <Button variant="outline" onClick={() => allRead.mutate()}>全部已读</Button>
        </div>
      </div>
      {isLoading && <Skeleton className="h-32 w-full" />}
      {isError && <ErrorState onRetry={() => refetch()} />}
      {data && data.length === 0 && <EmptyState title="暂无通知。" />}
      <div className="space-y-3">
        {data?.map((n) => {
          const severity = severityStyle(n.severity)
          const link = detailLink(n)
          return (
            <Card key={n.id} className={n.read_at ? 'opacity-60' : ''}>
              <CardHeader className="flex-row items-center justify-between gap-2">
                <CardTitle className="flex min-w-0 items-center gap-2 text-base">
                  <span className={`shrink-0 rounded-full border px-2 py-0.5 text-xs ${severity.cls}`}>{severity.label}</span>
                  <span className="truncate">{n.title}</span>
                  {!n.read_at && <span className="inline-block h-2 w-2 shrink-0 rounded-full bg-indigo-500 align-middle" />}
                </CardTitle>
                <div className="flex shrink-0 gap-2">
                  {!n.read_at && <Button variant="ghost" size="sm" onClick={() => read.mutate(n.id)}>标记已读</Button>}
                  <Button variant="ghost" size="icon" aria-label="删除通知" onClick={() => del.mutate(n.id)}><Trash2 className="h-4 w-4" /></Button>
                </div>
              </CardHeader>
              <CardContent>
                <p className="text-sm text-muted-foreground">{n.body_md}</p>
                <p className="mt-1 text-xs text-muted-foreground">{formatDateTime(n.created_at)}</p>
                {link ? <Link to={link} className="mt-1 inline-block text-xs text-primary hover:underline">查看详情 →</Link> : null}
              </CardContent>
            </Card>
          )
        })}
      </div>
      {hasMore && (
        <div className="flex justify-center">
          <Button variant="outline" size="sm" onClick={() => setLimit((l) => l + PAGE)}>
            加载更多
          </Button>
        </div>
      )}
    </div>
  )
}
