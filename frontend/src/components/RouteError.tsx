import { isRouteErrorResponse, useNavigate, useRouteError } from 'react-router-dom'
import { AlertCircle } from 'lucide-react'
import { Button } from '@/components/ui/button'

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
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-background px-6 text-center">
      <AlertCircle className="h-10 w-10 text-destructive" />
      <div>
        <p className="text-base font-medium text-foreground">页面出错了</p>
        <p className="mt-1 max-w-md break-words text-sm text-muted-foreground">{describe(error)}</p>
      </div>
      <div className="flex gap-3">
        <Button onClick={() => window.location.reload()}>重新加载</Button>
        <Button variant="outline" onClick={() => navigate('/', { replace: true })}>返回首页</Button>
      </div>
    </div>
  )
}
