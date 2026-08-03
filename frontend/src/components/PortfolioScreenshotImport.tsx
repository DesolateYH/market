import { useState } from 'react'
import { Loader2, Trash2, Upload } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { importPortfolioScreenshot, importPortfolioText, type ImportedHoldingPreview, type PortfolioImportPreview } from '@/lib/portfolio-import-api'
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
  const [totalText, setTotalText] = useState('')
  const [pasteText, setPasteText] = useState('')
  const [isPasting, setIsPasting] = useState(false)
  const [totals, setTotals] = useState<{ items?: number; declared?: number; diff?: number }>({})
  const [engine, setEngine] = useState('')
  const [hasPreview, setHasPreview] = useState(false)

  // Pasted rows are appended: they exist to fill the gaps recognition left, so
  // replacing the preview would undo the work they are meant to complete.
  const applyPreview = (preview: PortfolioImportPreview, mode: ApplyMode) => {
    const incoming = preview.items.map((item) => ({
      ...item,
      code: item.recommended_code ?? '',
      amountText: String(item.amount),
    }))
    setRows((current) => (mode === 'append' ? [...current, ...incoming] : incoming))
    setHasPreview(true)
    setWarnings(preview.warnings ?? [])
    setEngine(preview.engine ?? '')
    setTotals({ items: preview.items_total, declared: preview.declared_total, diff: preview.total_diff })
  }

  const upload = async (file: File | undefined) => {
    if (!file) return
    setError('')
    setIsUploading(true)
    try {
      const declared = Number(totalText)
      const preview = await importPortfolioScreenshot(
        file,
        totalText.trim() !== '' && Number.isFinite(declared) ? declared : undefined,
      )
      applyPreview(preview, 'replace')
    } catch (err) {
      setError(getApiErrorMessage(err))
    } finally {
      setIsUploading(false)
    }
  }

  const appendPasted = async () => {
    if (pasteText.trim() === '') return
    setError('')
    setIsPasting(true)
    try {
      const preview = await importPortfolioText(pasteText)
      applyPreview(preview, 'append')
      setPasteText('')
    } catch (err) {
      setError(getApiErrorMessage(err))
    } finally {
      setIsPasting(false)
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
        <label className="inline-flex cursor-pointer items-center gap-2 rounded-md border border-input px-3 py-2 text-sm font-medium hover:bg-accent focus-within:ring-2 focus-within:ring-ring focus-within:ring-offset-2">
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

      <div className="flex flex-wrap items-center gap-3">
        <label className="text-xs text-muted-foreground" htmlFor="import-total">
          持仓总金额
        </label>
        <Input
          id="import-total"
          aria-label="持仓总金额"
          className="w-40"
          inputMode="decimal"
          placeholder="选填，用于核对"
          value={totalText}
          onChange={(event) => setTotalText(event.target.value)}
        />
        {totals.items !== undefined && (
          <span className="text-xs text-muted-foreground">
            识别合计 {totals.items.toFixed(2)}
            {totals.declared ? ` · 你填写 ${totals.declared.toFixed(2)}` : ''}
            {totals.diff ? <span className="ml-1 font-medium text-destructive">相差 {totals.diff.toFixed(2)}</span> : ''}
          </span>
        )}
        {engine && (
          <span className="text-xs text-muted-foreground">
            识别方式：{engine === 'vision' ? '视觉模型' : engine === 'text' ? '手工粘贴' : '腾讯云 OCR'}
          </span>
        )}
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
        </div>
      )}

      {hasPreview && rows.length === 0 && (
        <p className="text-sm text-muted-foreground">没识别到持仓，可以直接在下面粘贴：一行一只，名称 金额</p>
      )}

      {/* Outside the preview: this is the way out when recognition returns
          nothing, so it must not be hidden by an empty preview. */}
      <div className="space-y-2 rounded-md border border-dashed border-border p-3">
        <label className="text-xs text-muted-foreground" htmlFor="import-paste">
          没识别出来的，一行一只贴在这里：名称 金额
        </label>
        <textarea
          id="import-paste"
          aria-label="粘贴补录"
          className="min-h-20 w-full rounded-md border border-input bg-transparent p-2 text-sm"
          value={pasteText}
          onChange={(event) => setPasteText(event.target.value)}
        />
        <Button type="button" variant="outline" size="sm" disabled={isPasting} onClick={() => void appendPasted()}>
          解析并追加
        </Button>
      </div>

      <div className="flex flex-wrap gap-2">
        {mode === 'edit' && (
          <Button type="button" variant="outline" disabled={rows.length === 0} onClick={() => apply('append')}>
            追加到当前持仓
          </Button>
        )}
        <Button type="button" disabled={rows.length === 0} onClick={() => apply('replace')}>
          {mode === 'edit' ? '覆盖当前持仓' : '应用到表单'}
        </Button>
      </div>
    </section>
  )
}
