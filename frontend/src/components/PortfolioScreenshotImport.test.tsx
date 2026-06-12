import { describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { PortfolioScreenshotImport } from './PortfolioScreenshotImport'

vi.mock('@/lib/portfolio-import-api', () => ({
  importPortfolioScreenshot: vi.fn().mockResolvedValue({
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
    ocr_provider: 'tencent_cloud',
  }),
}))

describe('PortfolioScreenshotImport', () => {
  it('uploads and applies valid rows', async () => {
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
})
