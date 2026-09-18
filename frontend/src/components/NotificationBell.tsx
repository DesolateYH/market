import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Bell } from 'lucide-react'
import { unreadCount } from '@/lib/notification-api'

export function NotificationBell() {
  const { data: count } = useQuery({
    queryKey: ['unread-count'],
    queryFn: unreadCount,
    refetchInterval: 30_000,
  })
  return (
    <Link to="/notifications" className="relative inline-flex h-9 w-9 max-md:size-11 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-accent-foreground" aria-label="通知">
      <Bell className="h-5 w-5" />
      {!!count && count > 0 && (
        <span className="absolute -right-0.5 -top-0.5 inline-flex min-w-4 items-center justify-center rounded-full bg-destructive px-1 text-[10px] font-medium text-destructive-foreground">
          {count > 99 ? '99+' : count}
        </span>
      )}
    </Link>
  )
}
