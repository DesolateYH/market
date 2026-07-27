import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }))
import { toast } from 'sonner'
import { copyReportMarkdown, downloadReportMarkdown } from './report-export'

describe('copyReportMarkdown', () => {
  beforeEach(() => vi.clearAllMocks())

  it('copies and confirms', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    await copyReportMarkdown('# 报告')
    expect(writeText).toHaveBeenCalledWith('# 报告')
    expect(vi.mocked(toast.success)).toHaveBeenCalled()
  })

  it('tells the user to copy by hand when the clipboard is blocked', async () => {
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn().mockRejectedValue(new Error('denied')) },
      configurable: true,
    })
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
