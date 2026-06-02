import { useQuery } from '@tanstack/react-query'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { listAlertEvents } from '@/lib/alert-api'

const severityLabels: Record<string, string> = { info: '信息', warning: '警告', critical: '严重' }

export function AlertEventsPage() {
  const { data, isLoading } = useQuery({ queryKey: ['alert-events'], queryFn: () => listAlertEvents() })

  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-bold text-slate-950">告警事件</h1>
      {isLoading && <p className="text-sm text-slate-500">加载中…</p>}
      {data && data.length === 0 && <p className="text-sm text-slate-500">还没有触发记录。</p>}
      <Card>
        <CardHeader><CardTitle>最近触发</CardTitle></CardHeader>
        <CardContent>
          <table className="w-full text-sm">
            <tbody>
              {data?.map((ev) => (
                <tr key={ev.id} className="border-t border-slate-100">
                  <td className="py-1.5 whitespace-nowrap">{new Date(ev.fired_at).toLocaleString()}</td>
                  <td className="py-1.5">{severityLabels[ev.severity] ?? ev.severity}</td>
                  <td className="py-1.5 text-slate-600">{ev.message}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </CardContent>
      </Card>
    </div>
  )
}
