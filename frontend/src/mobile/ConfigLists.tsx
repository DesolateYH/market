import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { Copy, MoreHorizontal, Play, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { ToggleButton } from '@/components/ui/toggle'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import type { JobKind } from '@/lib/schedule-api'
import { ListSection } from './ListSection'

/**
 * The ⋯ every configuration row ends with.
 *
 * Both lists below have one action worth a tap and the rest worth a menu, and
 * they should not disagree about where the menu is or how big its target is.
 */
function RowMenu({ label, children }: { label: string; children: ReactNode }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          aria-label={label}
          className="-mt-0.5 inline-flex size-11 shrink-0 items-center justify-center rounded-md text-muted-foreground active:bg-accent"
        >
          <MoreHorizontal className="size-4" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-40">{children}</DropdownMenuContent>
    </DropdownMenu>
  )
}

/**
 * 调度任务, as rows.
 *
 * The desktop card is a name, three explanatory lines and two buttons. On a
 * phone the card grid collapses to one column, so each task became a 180px box
 * for four short lines — five tasks filled the screen twice over before the one
 * that has been failing every night came into view.
 *
 * The enable toggle stays in the row: turning off a job that is failing nightly
 * is the reason anyone opens this page in a hurry. 立即执行 and 删除 go behind ⋯,
 * where 删除 stops being an unlabelled bin icon in the header.
 */
export function ScheduleList({ schedules, kindLabelOf, cadenceOf, statusLineOf, nextRunOf, onToggle, onRunNow, onDelete }: {
  schedules: { id: string; name: string; kind: JobKind; cron_expr: string; enabled: boolean }[]
  kindLabelOf: (kind: JobKind) => string
  cadenceOf: (cronExpr: string) => string
  /** 上次运行 + 结果 + 连续失败次数, built by the page so both layouts agree. */
  statusLineOf: (id: string) => ReactNode
  nextRunOf: (id: string) => ReactNode
  onToggle: (id: string, enabled: boolean) => void
  onRunNow: (id: string) => void
  onDelete: (id: string) => void
}) {
  return (
    <ListSection>
      {schedules.map((s) => (
        <div key={s.id} className="px-4 py-3">
          <div className="flex items-start gap-3">
            <div className="min-w-0 flex-1">
              <Link to={`/schedules/${s.id}`} className="block truncate text-sm font-medium underline underline-offset-2">
                {s.name}
              </Link>
              {/* The raw cron lives in `title` on the desktop, which is a tooltip
                  no phone can open — so the plain-language cadence has to be the
                  whole of what a phone gets, and it is the readable one anyway. */}
              <p className="mt-0.5 truncate text-xs text-muted-foreground">
                {kindLabelOf(s.kind)} · {cadenceOf(s.cron_expr)}
              </p>
              <p className="mt-0.5 text-xs text-muted-foreground">{statusLineOf(s.id)}</p>
              {nextRunOf(s.id)}
            </div>
            <RowMenu label={`${s.name} 的操作`}>
              <DropdownMenuItem onSelect={() => onRunNow(s.id)}>
                <Play className="size-4" /> 立即执行
              </DropdownMenuItem>
              <DropdownMenuItem className="text-destructive focus:text-destructive" onSelect={() => onDelete(s.id)}>
                <Trash2 className="size-4" /> 删除任务
              </DropdownMenuItem>
            </RowMenu>
          </div>
          <div className="mt-2">
            <ToggleButton pressed={s.enabled} size="sm" onClick={() => onToggle(s.id, s.enabled)}>
              {s.enabled ? '已启用 · 点击停用' : '已停用 · 点击启用'}
            </ToggleButton>
          </div>
        </div>
      ))}
    </ListSection>
  )
}

/**
 * 报表模板, as rows.
 *
 * 立即生成 stays in the row because it is the only reason to be on this page
 * rather than on 生成记录 — everything else here is editing, which the name
 * already links to.
 */
export function ReportTemplateList({ templates, summaryOf, onRender, onDuplicate, onDelete, renderPending, duplicatePending }: {
  templates: { id: string; name: string; email_recipients: string[] }[]
  summaryOf: (id: string) => string
  onRender: (id: string) => void
  onDuplicate: (id: string) => void
  onDelete: (id: string) => void
  renderPending: boolean
  duplicatePending: boolean
}) {
  return (
    <ListSection>
      {templates.map((t) => (
        <div key={t.id} className="px-4 py-3">
          <div className="flex items-start gap-3">
            <div className="min-w-0 flex-1">
              <Link to={`/reports/${t.id}/edit`} className="block truncate text-sm font-medium underline underline-offset-2">
                {t.name}
              </Link>
              <p className="mt-0.5 truncate text-xs text-muted-foreground">{summaryOf(t.id)}</p>
              {/* Who a scheduled report reaches is the field most worth checking
                  before pressing 立即生成, so it is not dropped on a phone. */}
              {t.email_recipients.length > 0 ? (
                <p className="mt-0.5 truncate text-xs text-muted-foreground">邮件：{t.email_recipients.join('、')}</p>
              ) : null}
            </div>
            <RowMenu label={`${t.name} 的操作`}>
              <DropdownMenuItem disabled={duplicatePending} onSelect={() => onDuplicate(t.id)}>
                <Copy className="size-4" /> 复制模板
              </DropdownMenuItem>
              <DropdownMenuItem className="text-destructive focus:text-destructive" onSelect={() => onDelete(t.id)}>
                <Trash2 className="size-4" /> 删除模板
              </DropdownMenuItem>
            </RowMenu>
          </div>
          <div className="mt-2">
            <Button size="sm" onClick={() => onRender(t.id)} disabled={renderPending}>立即生成</Button>
          </div>
        </div>
      ))}
    </ListSection>
  )
}
