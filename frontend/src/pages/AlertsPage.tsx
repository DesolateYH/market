import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { BellRing, Plus, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useConfirm } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { ToggleButton } from '@/components/ui/toggle'
import { EmptyState, ErrorState, PageHeader } from '@/components/states'
import { useIsMobile } from '@/hooks/use-mobile'
import { AlertRuleList } from '@/mobile/AlertRuleList'
import { ListSkeleton } from '@/mobile/ListSkeleton'
import { formatDateTime } from '@/lib/format-date'
import { formatMetricValue } from '@/lib/format-number'
import {
  ALERT_FIRED_WINDOW_DAYS,
  METRIC_LABELS,
  createAlert,
  deleteAlert,
  listAlerts,
  testAlert,
  updateAlert,
  type AlertRule,
} from '@/lib/alert-api'
import { listPortfolios } from '@/lib/portfolio-api'
import { severityStyle } from '@/lib/severity'
import { getApiErrorMessage } from '@/lib/api'

// The API stores transport names; a rule card should read like the form that
// created it. Unknown channels fall through as-is rather than disappearing.
const CHANNEL_LABELS: Record<string, string> = { inapp: '站内通知', smtp: '邮件' }

/** Firings per window above which a rule is more noise than signal. */
const NOISY_THRESHOLD = 15

/**
 * How a rule notifies, as one line. Shared by both layouts so a phone and a
 * desktop can never describe the same rule differently.
 */
function channelText(rule: AlertRule) {
  return `渠道：${rule.channels.map((c) => CHANNEL_LABELS[c] ?? c).join('、')} · 冷却 ${rule.cooldown_minutes} 分钟`
    + (rule.quiet_from && rule.quiet_to ? ` · 免打扰 ${rule.quiet_from}–${rule.quiet_to}` : '')
}

/**
 * FiredCount is how often a rule has gone off lately.
 *
 * Both ends of the number are worth flagging: a rule firing daily is noise you
 * learn to ignore, and one that has never fired may have a threshold nothing can
 * reach. A rule younger than the window is exempt from the second reading — it has
 * not had time to fire, which is not the same as never firing.
 */
function FiredCount({ rule }: { rule: AlertRule }) {
  if (rule.fired_count_unknown) {
    // Not "0 次": nobody knows, and saying 0 would read as a rule that has never
    // gone off.
    return <p className="text-xs text-muted-foreground">近 {ALERT_FIRED_WINDOW_DAYS} 天的触发次数这次没读出来。</p>
  }
  const count = rule.recent_fired_count ?? 0
  // The window comes from the server, which has a clock. Deriving it here meant
  // calling Date.now() during render — an impure read that re-runs on every
  // re-render and can disagree with itself.
  const windowDays = rule.fired_window_days ?? ALERT_FIRED_WINDOW_DAYS
  const younger = windowDays < ALERT_FIRED_WINDOW_DAYS
  const window = younger ? `建规则以来的 ${windowDays} 天` : `近 ${ALERT_FIRED_WINDOW_DAYS} 天`

  // Created today: there is no window to judge it by yet, and 「0 天内没有触发过」
  // would be a sentence about nothing.
  if (windowDays === 0) {
    return <p className="text-xs text-muted-foreground">刚建好，还没有可比的时间窗。</p>
  }

  if (count === 0) {
    return (
      <p className="text-xs text-muted-foreground">
        {window}内没有触发过。
        {!younger && !rule.portfolio_archived && rule.enabled
          ? '如果本该响过，检查一下阈值和标的代码——试跑可以立刻验证。'
          : ''}
      </p>
    )
  }
  return (
    <p className={count >= NOISY_THRESHOLD ? 'text-xs text-amber-700 dark:text-amber-400' : 'text-xs text-muted-foreground'}>
      {window}内触发 {count} 次。
      {count >= NOISY_THRESHOLD ? '这个频率更像噪音——可以收紧阈值，或把冷却时间拉长。' : ''}
    </p>
  )
}

export function AlertsPage() {
  const isMobile = useIsMobile()
  const queryClient = useQueryClient()
  const { confirm, confirmDialog } = useConfirm()
  const { data, isLoading, isError, error, refetch } = useQuery({ queryKey: ['alerts'], queryFn: () => listAlerts() })
  // Rules carry a portfolio_id only; without the name a card is unattributable.
  const portfolios = useQuery({ queryKey: ['portfolios'], queryFn: listPortfolios })
  const portfolioName = (id: string) => portfolios.data?.find((p) => p.id === id)?.name
  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['alerts'] })

  const toggle = useMutation({
    mutationFn: (rule: AlertRule) => updateAlert(rule.id, { ...rule, enabled: !rule.enabled }),
    onSuccess: invalidate,
  })
  const del = useMutation({ mutationFn: (id: string) => deleteAlert(id), onSuccess: invalidate })
  // A copy lands disabled: an untouched duplicate of a live rule would double
  // every notification it produces.
  const duplicate = useMutation({
    mutationFn: (rule: AlertRule) =>
      createAlert({
        portfolio_id: rule.portfolio_id,
        name: `${rule.name} 副本`,
        metric: rule.metric,
        comparator: rule.comparator,
        threshold: rule.threshold,
        code: rule.code,
        severity: rule.severity,
        channels: rule.channels,
        cooldown_minutes: rule.cooldown_minutes,
        quiet_from: rule.quiet_from ?? '',
        quiet_to: rule.quiet_to ?? '',
        enabled: false,
      }),
    onSuccess: () => {
      toast.success('已复制告警规则（默认停用）')
      invalidate()
    },
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })
  // One definition for both layouts: a confirmation that says different things
  // depending on which screen you are on is the worst kind of confirmation.
  async function confirmDelete(id: string) {
    const ok = await confirm({
      title: '删除该告警规则？',
      description: '它已经触发过的记录会保留在告警事件里，不会一起删掉。',
      confirmLabel: '删除',
      destructive: true,
    })
    if (ok) del.mutate(id)
  }

  const test = useMutation({
    mutationFn: (id: string) => testAlert(id),
    onSuccess: (res) => toast(res.would_trigger ? '会触发' : '不会触发', { description: res.message }),
    onError: (err) => toast.error(getApiErrorMessage(err)),
  })

  return (
    <div className="space-y-5">
      {confirmDialog}
      <PageHeader
        title="告警"
        actions={<Button asChild><Link to="/alerts/new"><Plus className="h-4 w-4" /> 新建告警</Link></Button>}
      />

      <p className="text-xs text-muted-foreground">
        启用的规则每 15 分钟自动检查一次，不需要额外配置调度。触发后按各自的冷却时间和免打扰时段决定是否通知。
      </p>

      {isLoading && (isMobile ? <ListSkeleton rows={4} label="正在加载告警规则" /> : <Skeleton className="h-32 w-full" />)}
      {isError && <ErrorState error={error} onRetry={() => refetch()} />}
      {data && data.length === 0 && (
        <EmptyState icon={<BellRing className="h-8 w-8" />} title="还没有告警规则。点击「新建告警」创建。" />
      )}

      {isMobile ? (
        <AlertRuleList
          rules={data ?? []}
          portfolioNameOf={portfolioName}
          noteOf={(rule) => <FiredCount rule={rule} />}
          channelText={channelText}
          onToggle={(rule) => toggle.mutate(rule)}
          onTest={(rule) => test.mutate(rule.id)}
          onDuplicate={(rule) => duplicate.mutate(rule)}
          onDelete={(rule) => void confirmDelete(rule.id)}
        />
      ) : (
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {data?.map((rule) => (
          <Card key={rule.id}>
            <CardHeader className="flex-row items-center justify-between">
              <CardTitle>
                <Link to={`/alerts/${rule.id}/edit`} className="hover:underline">{rule.name}</Link>
              </CardTitle>
              <Button variant="ghost" size="icon" aria-label="删除" onClick={() => void confirmDelete(rule.id)}>
                <Trash2 className="h-4 w-4" />
              </Button>
            </CardHeader>
            <CardContent className="space-y-2 text-sm">
              <div className="flex flex-wrap items-center gap-2">
                {rule.severity ? (
                  <span className={`inline-block rounded-full border px-2 py-0.5 text-xs ${severityStyle(rule.severity).cls}`}>
                    {severityStyle(rule.severity).label}
                  </span>
                ) : null}
                {portfolioName(rule.portfolio_id) ? (
                  <Link
                    to={`/portfolios/${rule.portfolio_id}?tab=overview`}
                    className="text-xs text-muted-foreground hover:underline"
                  >
                    {portfolioName(rule.portfolio_id)}
                  </Link>
                ) : null}
              </div>
              <p className="text-muted-foreground">
                {METRIC_LABELS[rule.metric]}{rule.code ? ` · ${rule.code}` : ''} · {rule.comparator === 'lt' ? '低于' : '高于'} {formatMetricValue(rule.threshold)}
              </p>
              <p className="text-xs text-muted-foreground">{channelText(rule)}</p>
              {rule.last_triggered_at ? (
                <p className="text-xs text-muted-foreground">上次触发 {formatDateTime(rule.last_triggered_at)}</p>
              ) : null}
              {/* Both ends of this number are misconfigurations: a rule firing daily
                  is noise you will learn to ignore, and one that has never fired may
                  have a threshold nothing can reach. Neither was visible without
                  reading the events page by eye. */}
              <FiredCount rule={rule} />
              {/* An enabled rule on an archived book reads as working and is not:
                  archiving drops the book out of the sweep. A silently dead alert
                  someone is relying on is worse than one never created. */}
              {rule.portfolio_archived ? (
                <p className="text-xs text-amber-700 dark:text-amber-400">
                  所属组合已归档，这条规则不会再触发。取消归档即可恢复。
                </p>
              ) : null}
              <div className="flex gap-2">
                <ToggleButton pressed={rule.enabled && !rule.portfolio_archived} size="sm" onClick={() => toggle.mutate(rule)}>
                  {rule.enabled ? '已启用 · 停用' : '已停用 · 启用'}
                </ToggleButton>
                <Button variant="outline" size="sm" onClick={() => test.mutate(rule.id)} disabled={test.isPending}>试跑</Button>
                <Button variant="ghost" size="sm" onClick={() => duplicate.mutate(rule)} disabled={duplicate.isPending}>复制</Button>
                <Button variant="ghost" size="sm" asChild>
                  <Link to={`/alert-events?rule=${rule.id}`}>触发记录</Link>
                </Button>
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
      )}
    </div>
  )
}
