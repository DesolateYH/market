import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { Copy, FlaskConical, History, MoreHorizontal, Trash2 } from 'lucide-react'
import { ToggleButton } from '@/components/ui/toggle'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { formatMetricValue } from '@/lib/format-number'
import { severityStyle } from '@/lib/severity'
import { METRIC_LABELS, type AlertRule } from '@/lib/alert-api'
import { ListSection } from './ListSection'

/**
 * 告警规则, as rows.
 *
 * On a desktop each rule is a card whose last line is four buttons —
 * 启用/停用, 试跑, 复制, 触发记录 — in an unwrapped flex. Their labels together
 * are wider than the ~310px a card leaves on a 390px screen, so 触发记录 ran off
 * the right edge, and 删除 was a fifth control in the card's header.
 *
 * The toggle stays in the row because it is the one thing anyone does to a rule
 * repeatedly: a rule that is firing too often gets turned off in the moment.
 * Everything else is occasional and goes behind ⋯, where 删除 can also stop
 * being an unlabelled bin icon.
 *
 * The two lines that explain a rule — how often it fired, and whether its book
 * is archived — are the reason to open this page at all, so they wrap rather
 * than truncate.
 */
export function AlertRuleList({ rules, portfolioNameOf, noteOf, channelText, onToggle, onTest, onDuplicate, onDelete }: {
  rules: AlertRule[]
  portfolioNameOf: (portfolioId: string) => string | undefined
  /** The 「近 N 天触发 M 次」 line, built by the page so both layouts agree. */
  noteOf: (rule: AlertRule) => ReactNode
  channelText: (rule: AlertRule) => string
  onToggle: (rule: AlertRule) => void
  onTest: (rule: AlertRule) => void
  onDuplicate: (rule: AlertRule) => void
  onDelete: (rule: AlertRule) => void
}) {
  return (
    <ListSection>
      {rules.map((rule) => {
        const severity = rule.severity ? severityStyle(rule.severity) : null
        const portfolio = portfolioNameOf(rule.portfolio_id)
        return (
          <div key={rule.id} className="px-4 py-3">
            <div className="flex items-start gap-3">
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <Link to={`/alerts/${rule.id}/edit`} className="min-w-0 truncate text-sm font-medium underline underline-offset-2">
                    {rule.name}
                  </Link>
                  {severity ? (
                    <span className={`shrink-0 rounded-full border px-1.5 py-0.5 text-[10px] leading-none ${severity.cls}`}>
                      {severity.label}
                    </span>
                  ) : null}
                </div>
                <p className="mt-0.5 truncate text-xs text-muted-foreground">
                  {METRIC_LABELS[rule.metric]}{rule.code ? ` · ${rule.code}` : ''} ·{' '}
                  {rule.comparator === 'lt' ? '低于' : '高于'} {formatMetricValue(rule.threshold)}
                  {portfolio ? ` · ${portfolio}` : ''}
                </p>
                <p className="mt-0.5 truncate text-xs text-muted-foreground">{channelText(rule)}</p>
              </div>
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <button
                    type="button"
                    aria-label={`${rule.name} 的操作`}
                    className="-mt-0.5 inline-flex size-11 shrink-0 items-center justify-center rounded-md text-muted-foreground active:bg-accent"
                  >
                    <MoreHorizontal className="size-4" />
                  </button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="w-40">
                  <DropdownMenuItem onSelect={() => onTest(rule)}>
                    <FlaskConical className="size-4" /> 试跑
                  </DropdownMenuItem>
                  <DropdownMenuItem onSelect={() => onDuplicate(rule)}>
                    <Copy className="size-4" /> 复制
                  </DropdownMenuItem>
                  <DropdownMenuItem asChild>
                    <Link to={`/alert-events?rule=${rule.id}`}>
                      <History className="size-4" /> 触发记录
                    </Link>
                  </DropdownMenuItem>
                  <DropdownMenuItem className="text-destructive focus:text-destructive" onSelect={() => onDelete(rule)}>
                    <Trash2 className="size-4" /> 删除规则
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
            {/* Both readings of this number are misconfigurations, and neither is
                visible anywhere else. It wraps. */}
            <div className="mt-1">{noteOf(rule)}</div>
            {rule.portfolio_archived ? (
              <p className="mt-0.5 text-xs text-amber-700 dark:text-amber-400">
                所属组合已归档，这条规则不会再触发。取消归档即可恢复。
              </p>
            ) : null}
            <div className="mt-2">
              <ToggleButton
                pressed={rule.enabled && !rule.portfolio_archived}
                size="sm"
                onClick={() => onToggle(rule)}
              >
                {rule.enabled ? '已启用 · 停用' : '已停用 · 启用'}
              </ToggleButton>
            </div>
          </div>
        )
      })}
    </ListSection>
  )
}
