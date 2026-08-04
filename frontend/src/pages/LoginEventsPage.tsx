import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { listLoginEvents, type LoginEventType } from '@/lib/login-events-api'
import { listAccounts } from '@/lib/accounts-api'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Select } from '@/components/ui/select'
import { ErrorState, PageHeader } from '@/components/states'
import { formatDateTime } from '@/lib/format-date'

const PAGE_SIZE = 50

const TYPE_LABEL: Record<LoginEventType, string> = {
  login_success: '登录成功',
  login_failure: '登录失败',
  logout: '登出',
}

const TYPE_CLASS: Record<LoginEventType, string> = {
  login_success: 'text-green-600',
  login_failure: 'text-red-600',
  logout: 'text-muted-foreground',
}

export function LoginEventsPage() {
  const [userId, setUserId] = useState('')
  const [onlyFailures, setOnlyFailures] = useState(false)
  const [page, setPage] = useState(0)

  const { data: accounts } = useQuery({ queryKey: ['accounts'], queryFn: listAccounts })
  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ['login-events', userId, onlyFailures, page],
    queryFn: () =>
      listLoginEvents({
        userId: userId || undefined,
        onlyFailures: onlyFailures || undefined,
        limit: PAGE_SIZE,
        offset: page * PAGE_SIZE,
      }),
  })

  const items = data?.items ?? []
  const total = data?.total ?? 0
  const maxPage = Math.max(0, Math.ceil(total / PAGE_SIZE) - 1)

  return (
    <div className="space-y-4">
      <PageHeader title="登录访问记录" />

      <Card>
        <CardHeader>
          <CardTitle>筛选</CardTitle>
        </CardHeader>
        <CardContent className="flex flex-wrap items-center gap-4">
          <label className="flex items-center gap-2 text-sm">
            用户
            <Select
              size="sm"
              className="w-auto"
              value={userId}
              onChange={(e) => {
                setUserId(e.target.value)
                setPage(0)
              }}
            >
              <option value="">全部</option>
              {accounts?.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </Select>
          </label>
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={onlyFailures}
              onChange={(e) => {
                setOnlyFailures(e.target.checked)
                setPage(0)
              }}
            />
            仅失败尝试
          </label>
        </CardContent>
      </Card>

      <Card>
        <CardContent className="overflow-x-auto p-0">
          {/* An empty table after a failed request reads as "you have no login
              history", which for an audit log is the wrong thing to believe. */}
          {isError ? (
            <ErrorState hint="无法读取访问记录" onRetry={() => void refetch()} className="m-4" />
          ) : (
          <table className="w-full min-w-[720px] text-sm">
            <thead>
              <tr className="border-b text-left text-muted-foreground">
                <th className="px-4 py-2">时间</th>
                <th className="px-4 py-2">用户</th>
                <th className="px-4 py-2">事件</th>
                <th className="px-4 py-2">IP</th>
                <th className="px-4 py-2">设备</th>
              </tr>
            </thead>
            <tbody>
              {items.map((e) => (
                <tr key={e.id} className="border-b">
                  <td className="px-4 py-2 whitespace-nowrap">
                    {formatDateTime(e.createdAt)}
                  </td>
                  <td className="px-4 py-2">
                    {e.userName ?? <span className="text-muted-foreground">匿名</span>}
                  </td>
                  <td className={`px-4 py-2 ${TYPE_CLASS[e.eventType]}`}>
                    {TYPE_LABEL[e.eventType]}
                  </td>
                  <td className="px-4 py-2">{e.ip}</td>
                  <td className="max-w-xs truncate px-4 py-2" title={e.userAgent}>
                    {e.userAgent}
                  </td>
                </tr>
              ))}
              {isLoading && (
                <tr>
                  <td colSpan={5} className="px-4 py-6 text-center text-muted-foreground">
                    加载中…
                  </td>
                </tr>
              )}
              {!isLoading && items.length === 0 && (
                <tr>
                  <td colSpan={5} className="px-4 py-6 text-center text-muted-foreground">
                    暂无记录
                  </td>
                </tr>
              )}
            </tbody>
          </table>
          )}
        </CardContent>
      </Card>

      <div className="flex items-center justify-between text-sm">
        <span className="text-muted-foreground">共 {total} 条</span>
        <div className="flex items-center gap-2">
          <Button variant="outline" disabled={page <= 0} onClick={() => setPage((p) => p - 1)}>
            上一页
          </Button>
          <span>
            {page + 1} / {maxPage + 1}
          </span>
          <Button variant="outline" disabled={page >= maxPage} onClick={() => setPage((p) => p + 1)}>
            下一页
          </Button>
        </div>
      </div>
    </div>
  )
}
