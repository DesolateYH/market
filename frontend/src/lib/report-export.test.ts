import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))
import { toast } from 'sonner'
import { copyReportMarkdown, downloadReportMarkdown, reportForExport } from './report-export'
import { AI_DISCLAIMER } from './ai-disclaimer'

// An exported report leaves the app, and the model is no longer asked to write
// the disclaimer itself, so the export has to carry it.
describe('reportForExport', () => {
  it('appends the disclaimer below the report', () => {
    const out = reportForExport('# 报告\n\n正文。')
    expect(out.startsWith('# 报告\n\n正文。')).toBe(true)
    expect(out).toContain(AI_DISCLAIMER)
  })

  // Reports generated before the prompts stopped asking still carry their own
  // wording. Two disclaimers in one file reads like a bug.
  it('leaves a report that already carries a disclaimer alone', () => {
    const old = '# 报告\n\n本报告由 AI 生成，仅供研究参考，不构成投资建议，市场数据可能延迟或不完整。'
    expect(reportForExport(old)).toBe(old)
  })

  it('returns an empty report untouched', () => {
    expect(reportForExport('')).toBe('')
  })
})

describe('copyReportMarkdown', () => {
  const setClipboard = (value: unknown) =>
    Object.defineProperty(navigator, 'clipboard', { value, configurable: true })

  // What the fallback actually handed to the copy command. The staging field
  // only exists for the length of that call, so it has to be read from inside.
  function stubExecCommand(result = true) {
    const staged: string[] = []
    Object.defineProperty(document, 'execCommand', {
      value: vi.fn(() => {
        staged.push(document.querySelector('textarea')?.value ?? '')
        return result
      }),
      configurable: true,
    })
    return staged
  }

  beforeEach(() => vi.clearAllMocks())
  afterEach(() => {
    Reflect.deleteProperty(document, 'execCommand')
    Reflect.deleteProperty(navigator, 'clipboard')
  })

  it('copies and confirms', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    setClipboard({ writeText })
    await copyReportMarkdown('# 报告')
    expect(writeText).toHaveBeenCalledWith(reportForExport('# 报告'))
    expect(vi.mocked(toast.success)).toHaveBeenCalled()
  })

  // The Android shell loads the app over plain http, which is not a secure
  // context, so in the shell there is no clipboard object to write to at all.
  it('still copies when the shell has no clipboard', async () => {
    setClipboard(undefined)
    const staged = stubExecCommand()
    await copyReportMarkdown('# 报告')
    expect(staged).toEqual([reportForExport('# 报告')])
    expect(vi.mocked(toast.success)).toHaveBeenCalled()
    expect(vi.mocked(toast.error)).not.toHaveBeenCalled()
  })

  it('still copies when the clipboard write is refused', async () => {
    setClipboard({ writeText: vi.fn().mockRejectedValue(new Error('denied')) })
    const staged = stubExecCommand()
    await copyReportMarkdown('# 报告')
    expect(staged).toEqual([reportForExport('# 报告')])
    expect(vi.mocked(toast.success)).toHaveBeenCalled()
    expect(vi.mocked(toast.error)).not.toHaveBeenCalled()
  })

  it('tells the user to copy by hand only once the fallback has failed too', async () => {
    setClipboard(undefined)
    stubExecCommand(false)
    await copyReportMarkdown('# 报告')
    expect(vi.mocked(toast.error)).toHaveBeenCalled()
  })
})

describe('downloadReportMarkdown', () => {
  const createObjectURL = vi.fn(() => 'blob:report')
  const revokeObjectURL = vi.fn()

  beforeEach(() => {
    vi.clearAllMocks()
    Object.defineProperty(URL, 'createObjectURL', { value: createObjectURL, configurable: true })
    Object.defineProperty(URL, 'revokeObjectURL', { value: revokeObjectURL, configurable: true })
  })
  afterEach(() => vi.restoreAllMocks())

  it('downloads a dated .md file and cleans up after itself', () => {
    const clicks: string[] = []
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      clicks.push(this.download)
    })

    downloadReportMarkdown('# 报告', '分析报告')

    expect(click).toHaveBeenCalledTimes(1)
    expect(clicks[0]).toMatch(/^分析报告-\d{4}-\d{2}-\d{2}\.md$/)
    // The anchor must not be left behind, and the blob URL must be released.
    expect(document.querySelectorAll('a[download]')).toHaveLength(0)
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:report')
  })
})
