import { useState } from 'react'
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
} from '@/lib/notification-api'
import { formatDateTime } from '@/lib/format-date'

export function NotificationsPage() {
  const queryClient = useQueryClient()
  const [unreadOnly, setUnreadOnly] = useState(false)
  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ['notifications', unreadOnly],
    queryFn: () => listNotifications(unreadOnly),
  })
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
        {data?.map((n) => (
          <Card key={n.id} className={n.read_at ? 'opacity-60' : ''}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle className="text-base">{n.title}{!n.read_at && <span className="ml-2 inline-block h-2 w-2 rounded-full bg-indigo-500 align-middle" />}</CardTitle>
              <div className="flex gap-2">
                {!n.read_at && <Button variant="ghost" size="sm" onClick={() => read.mutate(n.id)}>标记已读</Button>}
                <Button variant="ghost" size="icon" onClick={() => del.mutate(n.id)}><Trash2 className="h-4 w-4" /></Button>
              </div>
            </CardHeader>
            <CardContent>
              <p className="text-sm text-muted-foreground">{n.body_md}</p>
              <p className="mt-1 text-xs text-muted-foreground">{formatDateTime(n.created_at)}</p>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}
