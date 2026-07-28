import { useState } from 'react'
import { Loader2, Trash2, Upload } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { importPortfolioScreenshot, type ImportedHoldingPreview } from '@/lib/portfolio-import-api'
import type { HoldingInput } from '@/lib/portfolio-api'
import { getApiErrorMessage } from '@/lib/api'

type DraftRow = ImportedHoldingPreview & { code: string; amountText: string }
type ApplyMode = 'append' | 'replace'

type Props = {
  mode: 'create' | 'edit'
  onApply: (holdings: HoldingInput[], mode: ApplyMode) => void
}

export function PortfolioScreenshotImport({ mode, onApply }: Props) {
  const [rows, setRows] = useState<DraftRow[]>([])
  const [warnings, setWarnings] = useState<string[]>([])
  const [error, setError] = useState('')
  const [isUploading, setIsUploading] = useState(false)

  const upload = async (file: File | undefined) => {
    if (!file) return
    setError('')
    setIsUploading(true)
    try {
      const preview = await importPortfolioScreenshot(file)
      setWarnings(preview.warnings ?? [])
      setRows(preview.items.map((item) => ({
        ...item,
        code: item.recommended_code ?? '',
        amountText: String(item.amount),
      })))
    } catch (err) {
      setError(getApiErrorMessage(err))
    } finally {
      setIsUploading(false)
    }
  }

  const updateRow = (idx: number, patch: Partial<DraftRow>) => {
    setRows((current) => current.map((row, rowIdx) => (rowIdx === idx ? { ...row, ...patch } : row)))
  }

  const removeRow = (idx: number) => {
    setRows((current) => current.filter((_, rowIdx) => rowIdx !== idx))
  }

  const apply = (applyMode: ApplyMode) => {
    const holdings = rows
      .map((row) => ({ code: row.code.trim().toUpperCase(), amount: Number(row.amountText) }))
      .filter((row) => row.code && Number.isFinite(row.amount) && row.amount > 0)
    if (holdings.length === 0) {
      setError('请至少保留一条有效的代码和金额')
      return
    }
    onApply(holdings, applyMode)
  }

  return (
    <section className="space-y-3 rounded-lg border border-border p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h3 className="text-sm font-semibold text-foreground">截图导入</h3>
          <p className="text-xs text-muted-foreground">收益数据仅用于核对，不会保存到组合。</p>
        </div>
        <label className="inline-flex cursor-pointer items-center gap-2 rounded-md border border-input px-3 py-2 text-sm font-medium hover:bg-accent">
          {isUploading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Upload className="h-4 w-4" />}
          上传截图
          <input
            aria-label="上传截图"
            type="file"
            accept="image/png,image/jpeg"
            className="sr-only"
            onChange={(event) => void upload(event.target.files?.[0])}
          />
        </label>
      </div>

      {warnings.map((warning) => <p key={warning} className="text-xs text-amber-600">{warning}</p>)}
      {error && <p className="text-sm text-destructive">{error}</p>}

      {rows.length > 0 && (
        <div className="space-y-2">
          {rows.map((row, idx) => (
            <div
              key={`${row.name}-${idx}`}
              className="grid grid-cols-1 gap-2 rounded-md border border-border p-3 md:grid-cols-[1.4fr_.8fr_.8fr_.8fr_40px]"
            >
              <div>
                <div className="text-sm font-medium">{row.name}</div>
                <div className="text-xs text-muted-foreground">
                  昨日 {row.yesterday_gain ?? '-'} · 持有 {row.holding_gain ?? '-'}
                </div>
              </div>
              <Input
                aria-label={`${row.name} 代码`}
                value={row.code}
                placeholder="基金代码"
                onChange={(event) => updateRow(idx, { code: event.target.value })}
              />
              <Input
                aria-label={`${row.name} 金额`}
                value={row.amountText}
                onChange={(event) => updateRow(idx, { amountText: event.target.value })}
              />
              <div className="text-xs text-muted-foreground">
                置信度 {row.match_confidence ? `${Math.round(row.match_confidence * 100)}%` : '需确认'}
              </div>
              <Button type="button" variant="ghost" size="icon" onClick={() => removeRow(idx)} aria-label={`删除 ${row.name}`}>
                <Trash2 className="h-4 w-4" />
              </Button>
              {row.warnings?.map((warning) => <p key={warning} className="text-xs text-amber-600 md:col-span-5">{warning}</p>)}
            </div>
          ))}
          <div className="flex flex-wrap gap-2">
            {mode === 'edit' && <Button type="button" variant="outline" onClick={() => apply('append')}>追加到当前持仓</Button>}
            <Button type="button" onClick={() => apply('replace')}>{mode === 'edit' ? '覆盖当前持仓' : '应用到表单'}</Button>
          </div>
        </div>
      )}
    </section>
  )
}
