import { Link, useLocation } from 'react-router-dom'
import { Compass } from 'lucide-react'
import { EmptyState } from '@/components/states'
import { Button } from '@/components/ui/button'

/**
 * Catch-all inside the app layout, so a mistyped URL keeps the navigation
 * instead of dropping the user on a full-screen error with no way around.
 */
export function NotFoundPage() {
  const { pathname } = useLocation()
  return (
    <EmptyState
      icon={<Compass className="h-8 w-8" />}
      title="页面不存在"
      hint={`没有找到 ${pathname}，可能是链接过期或地址拼错了。`}
      action={
        <Button asChild>
          <Link to="/">返回仪表盘</Link>
        </Button>
      }
    />
  )
}
