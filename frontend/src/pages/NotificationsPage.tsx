import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { useConfirm } from '@/components/ui/dialog'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { ToggleButton } from '@/components/ui/toggle'
import { EmptyState, ErrorState, PageHeader } from '@/components/states'
import {
  deleteNotification,
  deleteReadNotifications,
  listNotifications,
  markAllRead,
  markRead,
  type Notification,
} from '@/lib/notification-api'
import { getApiErrorMessage } from '@/lib/api'
import { severityStyle } from '@/lib/severity'
import { formatDateTime } from '@/lib/format-date'
import { useIsMobile } from '@/hooks/use-mobile'
import { ListSkeleton } from '@/mobile/ListSkeleton'
import { NotificationList } from '@/mobile/NotificationList'

/** Where a notification came from, so the reader can jump straight to it. */
function detailLink(n: Notification): string | null {
  if (n.kind === 'alert') {
    // The portfolio's 告警 tab lists the *rules*, not the trigger this
    // notification is about; the event list is the record of what fired.
    //
    // The rule is the narrower answer and the one this notification is about: "has
    // this fired before, and how often" is the next question after reading it, and
    // a whole book's events for an account with a dozen rules is barely a filter.
    // The payload has carried the rule id all along, unused.
    if (n.payload?.rule_id) return `/alert-events?rule=${n.payload.rule_id}`
    return n.payload?.portfolio_id ? `/alert-events?portfolio=${n.payload.portfolio_id}` : '/alert-events'
  }
  return n.payload?.digest_id ? '/news' : null
}

// See AlertEventsPage: same one-page-at-a-time treatment.
const PAGE = 50

export function NotificationsPage() {
  const isMobile = useIsMobile()
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()
  const [unreadOnly, setUnreadOnly] = useState(false)
  const [limit, setLimit] = useState(PAGE)
  const { data, isLoading, isError, error, refetch } = useQuery({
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
  // Marking everything read leaves the list just as long; an inbox that can
  // only be emptied one row at a time never gets emptied.
  const clearRead = useMutation({
    mutationFn: () => deleteReadNotifications(),
    onSuccess: (n) => {
      toast.success(n > 0 ? `已清空 ${n} 条已读通知` : '没有已读通知')
      invalidate()
    },
  })
  const del = useMutation({
    mutationFn: (id: string) => deleteNotification(id),
    onSuccess: () => {
      toast.success('已删除通知')
      invalidate()
    },
    onError: (e) => toast.error(getApiErrorMessage(e)),
  })

  // Reading the inbox is what "read" means: without this the bell keeps its
  // count after the user has been through every row, and stops meaning anything.
  const autoMarked = useRef(new Set<string>())
  useEffect(() => {
    if (!data) return
    // Only the rows actually on screen — the unfetched tail stays unread.
    const ids = data.filter((n) => !n.read_at && !autoMarked.current.has(n.id)).map((n) => n.id)
    if (ids.length === 0) return
    for (const id of ids) autoMarked.current.add(id)
    void Promise.allSettled(ids.map((id) => markRead(id))).then(() => {
      // Only the badge is refreshed: refetching the list here would dim every
      // row (or empty 只看未读) under the reader mid-read.
      queryClient.invalidateQueries({ queryKey: ['unread-count'] })
    })
  }, [data, queryClient])

  return (
    <div className="space-y-5">
      {confirmDialog}
      <PageHeader
        title="通知"
        actions={
          <>
            <ToggleButton pressed={unreadOnly} onClick={() => setUnreadOnly((v) => !v)}>
              {unreadOnly ? '显示全部' : '只看未读'}
            </ToggleButton>
            <Button variant="outline" onClick={() => allRead.mutate()}>全部已读</Button>
            <Button
              variant="outline"
              disabled={clearRead.isPending}
              onClick={() => void confirm({
                title: '清空所有已读通知？',
                description: '未读的会保留。已清空的通知无法恢复。',
                confirmLabel: '清空已读',
                destructive: true,
              }).then((ok) => { if (ok) clearRead.mutate() })}
            >
              {clearRead.isPending ? '清空中…' : '清空已读'}
            </Button>
          </>
        }
      />
      {isLoading && (isMobile ? <ListSkeleton rows={5} label="正在加载通知" /> : <Skeleton className="h-32 w-full" />)}
      {isError && <ErrorState error={error} onRetry={() => refetch()} />}
      {data && data.length === 0 && <EmptyState title="暂无通知。" />}
      {/* Rows on a phone. A Card per notification fits two and a half to a screen
          for a list of one-line events — see mobile/NotificationList for what the
          row drops to give the title its width back. */}
      {isMobile && data && data.length > 0 && (
        <NotificationList
          notifications={data}
          linkOf={detailLink}
          onDelete={(n) => void confirm({
            title: '删除这条通知？',
            confirmLabel: '删除',
            destructive: true,
          }).then((ok) => { if (ok) del.mutate(n.id) })}
        />
      )}
      <div className="space-y-3">
        {!isMobile && data?.map((n) => {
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
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="删除通知"
                    // Same guard as 清空已读: deleting is not undoable.
                    onClick={() => void confirm({
                      title: '删除这条通知？',
                      confirmLabel: '删除',
                      destructive: true,
                    }).then((ok) => { if (ok) del.mutate(n.id) })}
                  >
                    <Trash2 className="h-4 w-4" />
                  </Button>
                </div>
              </CardHeader>
              <CardContent>
                <p className="text-sm text-muted-foreground">{n.body_md}</p>
                {/* The in-app copy always succeeds, so an email that never arrived
                    looks exactly like one that did. This is the only place the
                    reader would find out. */}
                {n.delivery_error ? (
                  <p className="mt-1 text-xs text-amber-700 dark:text-amber-400">
                    这条只到了站内：{n.delivery_error}
                  </p>
                ) : null}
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
