import type { AlertPatchProposal } from '@/lib/assistant-api'
import { NumField } from './fields'

/**
 * A change to an existing alert rule, shown as before → after.
 *
 * Before comes from the server, and an absent before means the rule could not be
 * read — rendered as an em dash, never as 「关闭」 or 0, either of which would be a
 * claim about the rule rather than about what is known.
 */
export function AlertPatchFields({
  patch,
  onChange,
}: {
  patch: AlertPatchProposal
  onChange: (next: AlertPatchProposal) => void
}) {
  const state = (value?: boolean) => (value === undefined ? '—' : value ? '开启' : '关闭')

  return (
    <div className="space-y-2">
      <p className="text-sm font-medium">{patch.rule_name || '（这条告警没有名字）'}</p>
      {patch.enabled !== undefined && (
        <p className="text-xs text-muted-foreground">
          开关：{state(patch.before_enabled)} → <span className="text-foreground">{state(patch.enabled)}</span>
        </p>
      )}
      {patch.threshold !== undefined && (
        <>
          <p className="text-xs text-muted-foreground">
            阈值：{patch.before_threshold ?? '—'} → <span className="text-foreground">{patch.threshold}</span>
          </p>
          <NumField
            label="阈值改成"
            value={patch.threshold}
            onChange={(threshold) => onChange({ ...patch, threshold })}
          />
        </>
      )}
      {patch.enabled === undefined && patch.threshold === undefined && (
        <p className="text-xs text-destructive">这条提案没有说要改成什么</p>
      )}
    </div>
  )
}
