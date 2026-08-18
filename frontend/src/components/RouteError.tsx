import { isRouteErrorResponse, useNavigate, useRouteError } from 'react-router-dom'
import { AlertCircle } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

function describe(error: unknown): string {
  if (isRouteErrorResponse(error)) return `${error.status} ${error.statusText}`
  if (error instanceof Error) return error.message
  return '未知错误'
}

/**
 * Route-level error element. Without one, a render error anywhere in the tree
 * unmounts the whole app and leaves a blank page with no way back.
 */
export function RouteError() {
  const error = useRouteError()
  const navigate = useNavigate()
  // A URL that matches no route is a typo, not a crash: reloading it would
  // only show the same page again.
  const missing = isRouteErrorResponse(error) && error.status === 404
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-background px-6 text-center">
      <AlertCircle className={cn('h-10 w-10', missing ? 'text-muted-foreground' : 'text-destructive')} />
      <div>
        <p className="text-base font-medium text-foreground">{missing ? '页面不存在' : '页面出错了'}</p>
        <p className="mt-1 max-w-md wrap-break-word text-sm text-muted-foreground">
          {missing ? '这个地址没有对应的页面，可能是链接过期或拼错了。' : describe(error)}
        </p>
      </div>
      <div className="flex gap-3">
        {!missing && <Button onClick={() => window.location.reload()}>重新加载</Button>}
        <Button variant={missing ? 'default' : 'outline'} onClick={() => navigate('/', { replace: true })}>
          返回首页
        </Button>
      </div>
    </div>
  )
}
