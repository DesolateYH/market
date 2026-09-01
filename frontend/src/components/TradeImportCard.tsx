import { useRef, useState } from 'react'
import { toast } from 'sonner'
import { Download, Loader2, Upload } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { getApiErrorMessage } from '@/lib/api'
import { openDownload } from '@/lib/auth-token'
import { FormError } from '@/components/ui/form-error'
import {
  TRADE_IMPORT_MAX_BYTES,
  importTrades,
  tradeImportBodyBytes,
  tradesExportUrl,
  type TradeImportResult,
} from '@/lib/trade-api'

const asMB = (bytes: number) => `${(bytes / 1024 / 1024).toFixed(1)} MB`

const oversizeMessage = (bytes: number) =>
  `这份文件要传 ${asMB(bytes)}，超过 ${asMB(TRADE_IMPORT_MAX_BYTES)} 上限，服务器会直接拒收。请按年份或标的拆成几份分批导入。`

/**
 * The 400 body of a failed import is the same shape as a successful one, because
 * the line numbers are the useful part. Anything else — an unreadable file, a
 * network failure — has only a message.
 */
function resultFromError(error: unknown): TradeImportResult | null {
  const data = (error as { response?: { data?: unknown } })?.response?.data
  if (data && typeof data === 'object' && 'error_count' in data) {
    return data as TradeImportResult
  }
  return null
}

/**
 * Uploading a ledger CSV, in two steps on purpose.
 *
 * Picking the file only ever previews: the server parses and checks it and writes
 * nothing. Import happens on a second, explicit click. The ledger drives the cost
 * basis and the realized P&L of every holding, and there is no undo — so the one
 * thing this must not do is write a file the user has not seen the shape of.
 */
export function TradeImportCard({ portfolioId, onImported }: { portfolioId: string; onImported: () => void }) {
  const inputRef = useRef<HTMLInputElement>(null)
  const [csv, setCsv] = useState('')
  const [fileName, setFileName] = useState('')
  const [preview, setPreview] = useState<TradeImportResult | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const reset = () => {
    setCsv('')
    setFileName('')
    setPreview(null)
    setError('')
    // Clearing the input's value is what lets the same file be picked again after
    // a fix; without it the change event never fires a second time.
    if (inputRef.current) inputRef.current.value = ''
  }

  /**
   * Rejecting here rather than letting the server 413: the cap is on the request
   * body, so an over-large file comes back as a bare "请求失败（413）" that reads like
   * a broken server instead of a file to split up.
   */
  const refuse = (bytes: number) => {
    setError(oversizeMessage(bytes))
    setBusy(false)
    // Same reason as reset(): without this, re-picking the same path after
    // splitting the file never fires a change event.
    if (inputRef.current) inputRef.current.value = ''
  }

  const pick = async (file?: File) => {
    if (!file) return
    setBusy(true)
    setError('')
    setPreview(null)
    setFileName(file.name)
    // The file on disk is a lower bound on the body, so this bails out before
    // reading a huge file into memory just to measure it.
    if (file.size > TRADE_IMPORT_MAX_BYTES) return refuse(file.size)
    try {
      const text = await file.text()
      const bytes = tradeImportBodyBytes(text)
      if (bytes > TRADE_IMPORT_MAX_BYTES) return refuse(bytes)
      setCsv(text)
      setPreview(await importTrades(portfolioId, text, true))
    } catch (err) {
      const asResult = resultFromError(err)
      if (asResult) setPreview(asResult)
      else setError(getApiErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  const commit = async () => {
    setBusy(true)
    try {
      const result = await importTrades(portfolioId, csv, false)
      toast.success(`已导入 ${result.imported} 条流水`)
      reset()
      onImported()
    } catch (err) {
      const asResult = resultFromError(err)
      if (asResult) setPreview(asResult)
      else setError(getApiErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  const rowErrors = preview?.errors ?? []
  const duplicates = preview?.duplicate_lines ?? []
  const importable = preview != null && preview.error_count === 0 && preview.parsed > 0

  return (
    <Card>
      <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
        <CardTitle className="text-base">批量导入 / 导出</CardTitle>
        <div className="flex flex-wrap items-center gap-2">
          <Button asChild variant="outline" size="sm">
            <button type="button" onClick={() => void openDownload(tradesExportUrl(portfolioId))}>
              <Download className="mr-1 h-4 w-4" />
              导出 CSV
            </button>
          </Button>
          <label className="inline-flex cursor-pointer items-center gap-2 rounded-md border border-input px-3 py-1.5 text-sm font-medium hover:bg-accent focus-within:ring-2 focus-within:ring-ring focus-within:ring-offset-2">
            {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : <Upload className="h-4 w-4" />}
            选择 CSV
            <input
              ref={inputRef}
              aria-label="选择流水 CSV"
              type="file"
              accept=".csv,text/csv"
              className="sr-only"
              disabled={busy}
              onChange={(event) => void pick(event.target.files?.[0])}
            />
          </label>
        </div>
      </CardHeader>
      <CardContent className="space-y-3">
        <p className="text-xs text-muted-foreground">
          表头支持「交易日期,类型,代码,名称,金额,份额,手续费,备注」或导出文件里的英文列名，买入/卖出/分红也可以写成 buy/sell/dividend。
          份额留空表示没记录，不会当成 0。选好文件会先试算一遍，确认后才写入。
        </p>

        <FormError error={error} />

        {preview && (
          <div className="space-y-2 rounded-md border border-border p-3">
            <p className="text-sm">
              <span className="text-muted-foreground">{fileName}：</span>
              读到 {preview.parsed} 条
              {preview.error_count > 0 && <span className="text-destructive">，其中 {preview.error_count} 条有问题</span>}
            </p>
            {preview.error_count > 0 && (
              <>
                <ul className="space-y-1 text-xs text-destructive">
                  {rowErrors.map((row) => (
                    <li key={row.line}>第 {row.line} 行：{row.reason}</li>
                  ))}
                </ul>
                {preview.error_count > rowErrors.length && (
                  <p className="text-xs text-muted-foreground">还有 {preview.error_count - rowErrors.length} 条未列出，修好这些再试。</p>
                )}
                {/* All-or-nothing on purpose: a half-imported ledger makes every
                    derived number wrong with nothing on screen to suggest it. */}
                <p className="text-xs text-muted-foreground">有问题的行会让整份文件都不导入，请改好后重新选择。</p>
              </>
            )}
            {duplicates.length > 0 && (
              <p className="text-xs text-muted-foreground">
                有 {duplicates.length} 条与已有流水完全相同（第 {duplicates.join('、')} 行）。同一天同金额买两笔是正常的，但如果是重复上传，导入后会翻倍。
              </p>
            )}
            {importable && (
              <div className="flex flex-wrap gap-2">
                <Button size="sm" disabled={busy} onClick={() => void commit()}>
                  {busy ? '导入中…' : `确认导入 ${preview.parsed} 条`}
                </Button>
                <Button size="sm" variant="ghost" disabled={busy} onClick={reset}>取消</Button>
              </div>
            )}
          </div>
        )}
      </CardContent>
    </Card>
  )
}
