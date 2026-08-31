import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'

import { HoldingsEditor } from './HoldingsEditor'
import type { HoldingDraft } from '../types'

vi.mock('@/lib/security-name-api', () => ({
  resolveSecurityName: vi.fn(async (code: string) => (code === '600519' ? '贵州茅台' : '')),
}))

afterEach(cleanup)

function Wrapper() {
  const [holdings, setHoldings] = useState<HoldingDraft[]>([{ code: '', amount: '' }])
  return <HoldingsEditor holdings={holdings} error="" isAnalyzing={false} onChange={setHoldings} onAnalyze={() => {}} />
}

describe('HoldingsEditor name hint', () => {
  it('shows the resolved name after typing a code', async () => {
    const user = userEvent.setup()
    render(<Wrapper />)
    await user.type(screen.getByPlaceholderText('代码，如 005827 / AAPL'), '600519')
    // 防抖 500ms 后出现回显
    await waitFor(() => expect(screen.getByText('贵州茅台')).toBeTruthy(), { timeout: 3000 })
  })

  it('shows 未识别 when nothing matches', async () => {
    const user = userEvent.setup()
    render(<Wrapper />)
    await user.type(screen.getByPlaceholderText('代码，如 005827 / AAPL'), 'ZZZZ')
    await waitFor(() => expect(screen.getByText('未识别')).toBeTruthy(), { timeout: 3000 })
  })
})

describe('HoldingsEditor accessibility', () => {
  it('gives the code and amount inputs accessible labels', () => {
    render(<Wrapper />)
    expect(screen.getByLabelText('资产代码')).toBeTruthy()
    expect(screen.getByLabelText('持仓金额')).toBeTruthy()
  })

  // A bare <input> has no background of its own, so the UA "field" white shows
  // through in dark mode while the text inherits the near-white foreground.
  // Colors aren't computable in jsdom, so assert the design-system primitive
  // (which carries bg-background and a visible focus ring) is what renders.
  it('renders both fields with the design-system Input primitive', () => {
    render(<Wrapper />)
    for (const label of ['资产代码', '持仓金额']) {
      const input = screen.getByLabelText(label)
      expect(input.className).toContain('bg-background')
      expect(input.className).toContain('focus-visible:ring-2')
      expect(input.className).not.toContain('outline-hidden focus:border-ring')
    }
  })

  it('keeps the code field uppercased and the amount field numeric', () => {
    render(<Wrapper />)
    expect(screen.getByLabelText('资产代码').className).toContain('uppercase')
    const amount = screen.getByLabelText('持仓金额')
    expect(amount).toHaveAttribute('type', 'number')
    expect(amount).toHaveAttribute('min', '0')
    expect(amount).toHaveAttribute('step', '0.01')
  })
})

/**
 * Two fields side by side leave 131px each inside a card on a 390px screen, and
 * the code's placeholder — 「代码，如 005827 / AAPL」, the only help a first-time
 * user gets — was cut off after four characters.
 */
describe('HoldingsEditor 手机端', () => {
  it('代码独占一行，金额落到它下面，删除按钮竖跨两行', () => {
    render(<Wrapper />)
    const code = screen.getByLabelText('资产代码')
    const amount = screen.getByLabelText('持仓金额')
    const remove = screen.getByLabelText('删除持仓')
    // The code's row placement is on the wrapper it shares with the name hint.
    expect(code.parentElement!.className).toContain('max-md:row-start-1')
    expect(amount.className).toContain('max-md:row-start-2')
    expect(remove.className).toContain('max-md:row-span-2')
    expect(remove.className).toContain('max-md:size-11')
  })

  // A ticker is not prose: iOS autocapitalises, autocorrects and spell-checks a
  // text input by default, and 「005827」 typed beside a remembered word comes
  // back as something else.
  it('代码输入关掉自动更正与拼写检查', () => {
    render(<Wrapper />)
    const code = screen.getByLabelText('资产代码')
    expect(code).toHaveAttribute('autocorrect', 'off')
    expect(code).toHaveAttribute('spellcheck', 'false')
    expect(code).toHaveAttribute('autocapitalize', 'characters')
  })

  it('金额输入要的是带小数点的那块键盘', () => {
    render(<Wrapper />)
    expect(screen.getByLabelText('持仓金额')).toHaveAttribute('inputmode', 'decimal')
  })
})
