import { useEffect, useRef, useState } from 'react'
import { Ban, Loader2, RotateCcw, Trash2, Upload } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  enqueuePortfolioScreenshotImport,
  getPortfolioImportPreview,
  importPortfolioText,
  type ImportedHoldingPreview,
  type PortfolioImportPreview,
} from '@/lib/portfolio-import-api'
import type { HoldingInput } from '@/lib/portfolio-api'
import { getApiErrorMessage } from '@/lib/api'
import { compressScreenshot } from '@/lib/compress-screenshot'
import { sliceScreenshot } from '@/lib/slice-screenshot'
import { useTaskCenter } from './task-center-context'
import { FormError } from '@/components/ui/form-error'

type DraftRow = ImportedHoldingPreview & { code: string; amountText: string }
type ApplyMode = 'append' | 'replace'

type Props = {
  mode: 'create' | 'edit'
  /** Scopes the remembered import, so two forms do not adopt each other's. */
  portfolioId?: string
  /**
   * An import id handed over by a link (the assistant's card). Adopted once: this
   * form did not start that recognition, but the result is the same result.
   */
  adoptImportId?: string
  onApply: (holdings: HoldingInput[], mode: ApplyMode) => void
}

/** The import this form is following: a task to watch, a preview to collect. */
type FollowedImport = { taskId: string; importId: string }

// Recognition lives on the server, so surviving a reload only takes remembering
// which import this form started. sessionStorage rather than localStorage: this
// is "the import running in this tab", not something to resurrect in a new one.
const storageKey = (mode: string, portfolioId?: string) => `portfolio-import:${mode}:${portfolioId ?? 'new'}`

function readFollowed(key: string): FollowedImport | null {
  try {
    const raw = sessionStorage.getItem(key)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<FollowedImport>
    // An import adopted from a link has no task to watch — the recognition had
    // already finished when the link was offered.
    if (!parsed?.importId) return null
    return { taskId: parsed.taskId ?? '', importId: parsed.importId }
  } catch {
    return null
  }
}

function httpStatus(err: unknown): number | undefined {
  return (err as { response?: { status?: number } } | undefined)?.response?.status
}

/**
 * Turns the picked file into what gets uploaded, degrading loudly.
 *
 * Cutting is the path that works on a phone: re-encoding a 12-screen capture in
 * one piece needs a full-size bitmap and a full-size canvas at once, which a
 * WebView will not allocate — and the old code answered that by falling back to
 * the original PNG in silence, so the upload died at the size ceiling telling the
 * user to compress a file they could not compress.
 *
 * Each step down is narrower than the last and each one is reported, because a
 * silent degradation here is indistinguishable from the bug it replaced.
 */
async function prepareUpload(file: File): Promise<File[]> {
  try {
    return await sliceScreenshot(file)
  } catch (sliceErr) {
    console.warn('截图切分失败，回退到整图压缩', sliceErr)
  }
  try {
    return [await compressScreenshot(file)]
  } catch (compressErr) {
    console.warn('整图压缩失败，按原样上传', compressErr)
  }
  return [file]
}

export function PortfolioScreenshotImport({ mode, portfolioId, adoptImportId, onApply }: Props) {
  const { getTask, cancel, retry } = useTaskCenter()
  const key = storageKey(mode, portfolioId)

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
  const [followed, setFollowed] = useState<FollowedImport | null>(() => readFollowed(key))

  const task = getTask(followed?.taskId)
  const isRecognizing = task?.status === 'queued' || task?.status === 'running'

  const remember = (next: FollowedImport) => {
    setFollowed(next)
    try {
      sessionStorage.setItem(key, JSON.stringify(next))
    } catch {
      // A blocked sessionStorage costs the reload, not the import.
    }
  }
  const forget = () => {
    setFollowed(null)
    try {
      sessionStorage.removeItem(key)
    } catch {
      // ignore
    }
  }

  // Adopted once, tracked by id: re-adopting would restore the recognised rows over
  // a form the user has since edited.
  const adoptedRef = useRef<string>('')
  useEffect(() => {
    if (!adoptImportId || adoptedRef.current === adoptImportId) return
    adoptedRef.current = adoptImportId
    // No task id: the recognition is already done by the time a link is offered, and
    // the collect effect below asks for the preview whenever there is no task to
    // wait on.
    remember({ taskId: '', importId: adoptImportId })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [adoptImportId])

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

  // Collected once per import, and never re-applied: a refetch would throw away
  // the codes typed into the rows since.
  const collectedRef = useRef<Set<string>>(new Set())
  const fetchingRef = useRef<string | null>(null)

  useEffect(() => {
    const importId = followed?.importId
    if (!importId || collectedRef.current.has(importId)) return
    // A task that is queued, running, failed or canceled has no preview to
    // collect. No task at all means the page has just come back and the task
    // list has not arrived yet — worth asking, because the recognition may well
    // have finished while the page was gone.
    if (task && task.status !== 'succeeded') return
    if (fetchingRef.current === importId) return

    fetchingRef.current = importId
    let alive = true
    getPortfolioImportPreview(importId)
      .then((preview) => {
        if (!alive) return
        collectedRef.current.add(importId)
        applyPreview(preview, 'replace')
      })
      .catch((err: unknown) => {
        if (!alive) return
        // 409 is "still recognizing": the task stream will say when it is done.
        if (httpStatus(err) === 404) {
          forget()
          setError('这次识别的结果已经过期，请重新上传截图')
        }
      })
      .finally(() => {
        if (fetchingRef.current === importId) fetchingRef.current = null
      })
    return () => {
      alive = false
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [followed?.importId, task?.status])

  const upload = async (file: File | undefined) => {
    if (!file) return
    setError('')
    setIsUploading(true)
    try {
      const declared = Number(totalText)
      const queued = await enqueuePortfolioScreenshotImport(
        await prepareUpload(file),
        totalText.trim() !== '' && Number.isFinite(declared) ? declared : undefined,
      )
      // The previous preview is superseded, and its rows would otherwise sit
      // there looking like the result of the upload that just started.
      setRows([])
      setWarnings([])
      setTotals({})
      setEngine('')
      setHasPreview(false)
      remember({ taskId: queued.task_id, importId: queued.import_id })
    } catch (err) {
      setError(getApiErrorMessage(err))
    } finally {
      setIsUploading(false)
    }
  }

  const cancelRecognition = async () => {
    if (!task) return
    try {
      await cancel(task.id)
    } catch (err) {
      setError(getApiErrorMessage(err))
    }
  }

  // The screenshot is still on the server, so a retry re-reads it rather than
  // asking for the file again. The preview lands under the same import id.
  const retryRecognition = async () => {
    if (!task || !followed) return
    setError('')
    try {
      const newTaskID = await retry(task.id)
      remember({ taskId: newTaskID, importId: followed.importId })
    } catch (err) {
      setError(getApiErrorMessage(err))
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
    // The rows are in the form now. Keeping the import remembered would restore
    // it over the form's own contents on the next reload.
    forget()
  }

  const recognizingLabel = task?.stage_message
    || (task?.total ? `正在识别 ${task.current ?? 0}/${task.total}` : '正在识别截图…')

  return (
    <section className="space-y-3 rounded-lg border border-border p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h3 className="text-sm font-semibold text-foreground">截图导入</h3>
          <p className="text-xs text-muted-foreground">收益数据仅用于核对，不会保存到组合。识别在后台进行，刷新页面不会中断。</p>
        </div>
        <label className="inline-flex cursor-pointer items-center gap-2 rounded-md border border-input px-3 py-2 text-sm font-medium hover:bg-accent focus-within:ring-2 focus-within:ring-ring focus-within:ring-offset-2">
          {isUploading || isRecognizing ? <Loader2 className="h-4 w-4 animate-spin" /> : <Upload className="h-4 w-4" />}
          上传截图
          <input
            aria-label="上传截图"
            type="file"
            accept="image/png,image/jpeg"
            className="sr-only"
            disabled={isUploading || isRecognizing}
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

      {/* Minutes of vision calls with nothing on screen is how this looked like a
          hang. The stage message carries "3/11 段" from the worker itself. */}
      {isRecognizing && (
        <div role="status" className="flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
          <span className="inline-flex items-center gap-2">
            <Loader2 className="h-3 w-3 animate-spin" />
            {recognizingLabel}
          </span>
          <Button type="button" variant="ghost" size="sm" onClick={() => void cancelRecognition()}>
            <Ban className="h-3 w-3" /> 取消识别
          </Button>
        </div>
      )}

      {task?.status === 'failed' && (
        <div role="status" className="space-y-2 rounded-md border border-destructive/30 bg-destructive/5 p-3">
          <p className="text-sm text-destructive">识别失败：{task.error || '未记录原因'}</p>
          <Button type="button" variant="outline" size="sm" onClick={() => void retryRecognition()}>
            <RotateCcw className="h-3 w-3" /> 重试识别
          </Button>
        </div>
      )}

      {task?.status === 'canceled' && <p className="text-xs text-muted-foreground">识别已取消，可以重新上传截图。</p>}

      {warnings.map((warning) => <p key={warning} className="text-xs text-amber-600 dark:text-amber-400">{warning}</p>)}
      <FormError error={error} />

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
              {row.warnings?.map((warning) => <p key={warning} className="text-xs text-amber-600 dark:text-amber-400 md:col-span-5">{warning}</p>)}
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
          className="min-h-20 w-full rounded-md border border-input bg-transparent p-2 text-sm max-md:text-base"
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
