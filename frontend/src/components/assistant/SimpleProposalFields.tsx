import { Link } from 'react-router-dom'
import { Input } from '@/components/ui/input'
import { METRIC_LABELS } from '@/lib/alert-api'
import { comparatorLabel } from '@/lib/alert-preview'
import type { Proposal } from '@/lib/assistant-api'
import { NumField } from './fields'

/**
 * The three kinds whose payload is small enough to read at a glance: a watchlist,
 * an alert rule, and a screenshot import that hands off to the preview.
 */
export function SimpleProposalFields({
  proposal,
  onChange,
}: {
  proposal: Proposal
  onChange: (next: Proposal) => void
}) {
  if (proposal.kind === 'watchlist_add' && proposal.watchlist) {
    const list = proposal.watchlist
    return (
      <div className="space-y-2">
        <label className="block text-xs text-muted-foreground">
          名单名字
          <Input
            aria-label="名单名字"
            className="mt-1"
            value={list.name}
            onChange={(event) => onChange({ ...proposal, watchlist: { ...list, name: event.target.value } })}
          />
        </label>
        <ul className="space-y-1">
          {list.items.map((item, idx) => (
            <li key={item.code} className="flex items-center gap-2 text-sm">
              <span className="font-mono">{item.code}</span>
              {item.note ? <span className="text-xs text-muted-foreground">{item.note}</span> : null}
              <button
                type="button"
                className="ml-auto text-xs text-muted-foreground underline"
                onClick={() =>
                  onChange({
                    ...proposal,
                    watchlist: { ...list, items: list.items.filter((_, itemIdx) => itemIdx !== idx) },
                  })
                }
              >
                去掉 {item.code}
              </button>
            </li>
          ))}
        </ul>
        {list.items.length === 0 && (
          <p className="text-xs text-destructive">一个都不剩了，这条提案没有内容可写</p>
        )}
      </div>
    )
  }

  if (proposal.kind === 'create_alert' && proposal.alert) {
    const rule = proposal.alert.rule
    return (
      <div className="space-y-2">
        <label className="block text-xs text-muted-foreground">
          规则名字
          <Input
            aria-label="规则名字"
            className="mt-1"
            value={rule.name}
            onChange={(event) =>
              onChange({ ...proposal, alert: { rule: { ...rule, name: event.target.value } } })
            }
          />
        </label>
        {/* 同一套指标措辞和告警表单共用，省得两处各说一套。 */}
        <p className="text-sm">
          {METRIC_LABELS[rule.metric]} {comparatorLabel(rule.metric, rule.comparator)}
        </p>
        <NumField
          label="阈值"
          value={rule.threshold}
          onChange={(threshold) =>
            onChange({ ...proposal, alert: { rule: { ...rule, threshold: threshold ?? 0 } } })
          }
        />
        {rule.code ? <p className="text-xs text-muted-foreground">标的 {rule.code}</p> : null}
      </div>
    )
  }

  if (proposal.kind === 'import_holdings' && proposal.import) {
    const info = proposal.import
    // Name-to-code matching has candidates, confidence and a manual override. Redoing
    // that in a chat bubble would be a worse copy of a UI that already works, so the
    // card sends the user there instead of confirming anything itself.
    const target = proposal.portfolio_id
      ? `/portfolios/${proposal.portfolio_id}/edit?import=${encodeURIComponent(info.import_id)}`
      : `/portfolios/new?import=${encodeURIComponent(info.import_id)}`
    return (
      <div className="space-y-1">
        <p className="text-sm">认出 {info.recognized} 个持仓</p>
        {/* The preview's own words. It already reports which slices it could not read;
            a second count computed here would be a second answer to one question. */}
        {info.warnings?.map((warning) => (
          <p key={warning} className="text-xs text-amber-600 dark:text-amber-400">{warning}</p>
        ))}
        <Link to={target} className="text-sm underline">去导入预览确认</Link>
      </div>
    )
  }

  return <p className="text-xs text-destructive">这条提案没有可以显示的内容</p>
}
