import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { PortfolioScreenshotImport } from './PortfolioScreenshotImport'
import { importPortfolioScreenshot, importPortfolioText } from '@/lib/portfolio-import-api'

vi.mock('@/lib/portfolio-import-api', () => ({
  importPortfolioScreenshot: vi.fn(),
  importPortfolioText: vi.fn(),
}))

const screenshotPreview = {
  id: 'preview-1',
  items: [
    {
      name: '鹏华新能源汽车主题混合C',
      amount: 1503.04,
      recommended_code: '016067',
      match_confidence: 0.93,
      candidates: [],
      warnings: [],
      yesterday_gain: -26.25,
      holding_gain: -169.32,
    },
    {
      name: '中欧医疗创新股票C',
      amount: 974.05,
      recommended_code: '',
      match_confidence: 0,
      candidates: [],
      warnings: ['未匹配到代码'],
    },
  ],
  warnings: [],
  engine: 'vision',
  ocr_provider: 'vision',
  items_total: 2477.09,
}

describe('PortfolioScreenshotImport', () => {
  afterEach(() => {
    cleanup()
  })

  it('uploads and applies valid rows', async () => {
    vi.mocked(importPortfolioScreenshot).mockResolvedValue(screenshotPreview)
    const user = userEvent.setup()
    const onApply = vi.fn()
    render(<PortfolioScreenshotImport mode="create" onApply={onApply} />)

    const file = new File(['png'], 'holdings.png', { type: 'image/png' })
    await user.upload(screen.getByLabelText('上传截图'), file)
    expect(await screen.findByText('鹏华新能源汽车主题混合C')).toBeInTheDocument()
    await user.type(screen.getByLabelText('中欧医疗创新股票C 代码'), '006229')
    await user.click(screen.getByRole('button', { name: '应用到表单' }))

    expect(onApply).toHaveBeenCalledWith(
      [
        { code: '016067', amount: 1503.04 },
        { code: '006229', amount: 974.05 },
      ],
      'replace',
    )
  })

  it('sends the declared total with the screenshot', async () => {
    vi.mocked(importPortfolioScreenshot).mockResolvedValue(screenshotPreview)
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    await user.type(screen.getByLabelText('持仓总金额'), '2477.09')
    const file = new File(['png'], 'holdings.png', { type: 'image/png' })
    await user.upload(screen.getByLabelText('上传截图'), file)

    expect(importPortfolioScreenshot).toHaveBeenCalledWith(file, 2477.09)
  })

  it('highlights a mismatch between the recognized total and the declared one', async () => {
    vi.mocked(importPortfolioScreenshot).mockResolvedValue({
      ...screenshotPreview,
      declared_total: 3000,
      items_total: 2477.09,
      total_diff: -522.91,
      warnings: ['识别出的合计 2477.09 与你填写的 3000.00 相差 -522.91，可能有漏读或读错，请逐行核对'],
    })
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    const file = new File(['png'], 'holdings.png', { type: 'image/png' })
    await user.upload(screen.getByLabelText('上传截图'), file)

    // The gap shows up twice on purpose: as a number on the totals row and as
    // a sentence in the warning explaining what to do about it.
    expect(await screen.findByText(/^相差 -522\.91$/)).toBeInTheDocument()
    expect(screen.getByText(/识别出的合计 2477\.09 与你填写的 3000\.00 相差/)).toBeInTheDocument()
  })

  it('appends pasted rows to the existing preview instead of replacing them', async () => {
    vi.mocked(importPortfolioScreenshot).mockResolvedValue(screenshotPreview)
    vi.mocked(importPortfolioText).mockResolvedValue({
      id: 'preview-text',
      items: [{
        name: '华夏成长混合',
        amount: 500,
        recommended_code: '000001',
        match_confidence: 1,
        candidates: [],
        warnings: [],
      }],
      warnings: [],
      engine: 'text',
      ocr_provider: 'text',
      items_total: 500,
    })
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    const file = new File(['png'], 'holdings.png', { type: 'image/png' })
    await user.upload(screen.getByLabelText('上传截图'), file)
    await screen.findByLabelText('鹏华新能源汽车主题混合C 代码')

    await user.type(screen.getByLabelText('粘贴补录'), '华夏成长混合 500')
    await user.click(screen.getByRole('button', { name: '解析并追加' }))

    expect(await screen.findByLabelText('华夏成长混合 代码')).toBeInTheDocument()
    expect(screen.getByLabelText('鹏华新能源汽车主题混合C 代码')).toBeInTheDocument()
  })

  it('keeps the paste box reachable before anything is uploaded', () => {
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    expect(screen.getByLabelText('粘贴补录')).toBeInTheDocument()
    expect(screen.queryByText(/没识别到持仓/)).toBeNull()
    expect(screen.getByRole('button', { name: '应用到表单' })).toBeDisabled()
  })

  it('explains an empty recognition and still offers the paste box', async () => {
    vi.mocked(importPortfolioScreenshot).mockResolvedValue({ ...screenshotPreview, items: [], items_total: 0 })
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="edit" onApply={vi.fn()} />)

    const file = new File(['png'], 'holdings.png', { type: 'image/png' })
    await user.upload(screen.getByLabelText('上传截图'), file)

    expect(await screen.findByText(/没识别到持仓/)).toBeInTheDocument()
    expect(screen.getByLabelText('粘贴补录')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '追加到当前持仓' })).toBeDisabled()
    expect(screen.getByRole('button', { name: '覆盖当前持仓' })).toBeDisabled()
  })
})
