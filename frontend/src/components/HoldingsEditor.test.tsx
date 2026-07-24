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
})
