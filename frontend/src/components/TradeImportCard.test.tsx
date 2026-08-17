import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

vi.mock('@/lib/trade-api', async () => {
  const actual = await vi.importActual<typeof import('@/lib/trade-api')>('@/lib/trade-api')
  return { ...actual, importTrades: vi.fn(), tradesExportUrl: (id: string) => `/api/portfolios/${id}/trades/export` }
})

import { TradeImportCard } from './TradeImportCard'
import { importTrades } from '@/lib/trade-api'

const mockedImport = vi.mocked(importTrades)

function csvFile(text = 'trade_date,side,code,amount\n2026-07-01,buy,005827,1000\n') {
  return new File([text], 'trades.csv', { type: 'text/csv' })
}

describe('TradeImportCard', () => {
  beforeEach(() => {
    mockedImport.mockReset()
  })
  afterEach(() => cleanup())

  // Picking a file must not write anything. The user has to see what the server
  // made of the file before a ledger they cannot undo gets rewritten.
  it('previews with a dry run and only writes after an explicit confirm', async () => {
    mockedImport.mockResolvedValueOnce({ parsed: 2, imported: 0, dry_run: true, error_count: 0 })
    const onImported = vi.fn()
    render(<TradeImportCard portfolioId="p1" onImported={onImported} />)

    await userEvent.upload(screen.getByLabelText('选择流水 CSV'), csvFile())

    await waitFor(() => expect(mockedImport).toHaveBeenCalledTimes(1))
    expect(mockedImport.mock.calls[0][2]).toBe(true)
    expect(await screen.findByText(/读到/)).toBeTruthy()
    expect(onImported).not.toHaveBeenCalled()

    mockedImport.mockResolvedValueOnce({ parsed: 2, imported: 2, dry_run: false, error_count: 0 })
    await userEvent.click(screen.getByRole('button', { name: '确认导入 2 条' }))

    await waitFor(() => expect(onImported).toHaveBeenCalled())
    expect(mockedImport.mock.calls[1][2]).toBe(false)
  })

  // The line numbers are the point of the 400 body. Showing only "导入失败" would
  // leave the user opening the file and guessing which row the server disliked.
  it('lists the offending line numbers and offers no import button', async () => {
    mockedImport.mockRejectedValueOnce({
      isAxiosError: true,
      response: {
        status: 400,
        data: {
          parsed: 3,
          imported: 0,
          dry_run: true,
          error_count: 2,
          errors: [
            { line: 4, reason: '金额必须大于 0（方向由交易类型决定）' },
            { line: 7, reason: '交易日期不能晚于今天（2026-08-07）' },
          ],
        },
      },
    })
    render(<TradeImportCard portfolioId="p1" onImported={vi.fn()} />)

    await userEvent.upload(screen.getByLabelText('选择流水 CSV'), csvFile())

    expect(await screen.findByText(/第 4 行/)).toBeTruthy()
    expect(screen.getByText(/第 7 行/)).toBeTruthy()
    expect(screen.queryByRole('button', { name: /确认导入/ })).toBeNull()
  })

  // Re-uploading the same file is the easy mistake, and a doubled ledger still
  // looks internally consistent — so the warning has to be on the confirm screen.
  it('warns about rows already in the ledger before confirming', async () => {
    mockedImport.mockResolvedValueOnce({
      parsed: 2,
      imported: 0,
      dry_run: true,
      error_count: 0,
      duplicate_lines: [2, 3],
    })
    render(<TradeImportCard portfolioId="p1" onImported={vi.fn()} />)

    await userEvent.upload(screen.getByLabelText('选择流水 CSV'), csvFile())

    expect(await screen.findByText(/2 条与已有流水完全相同/)).toBeTruthy()
    expect(screen.getByRole('button', { name: '确认导入 2 条' })).toBeTruthy()
  })

  // The server caps the request body at 2 MB and answers a bare 413, which reaches
  // the user as "请求失败" with no hint that the file is simply too big to send.
  it('refuses an oversized file before uploading it', async () => {
    render(<TradeImportCard portfolioId="p1" onImported={vi.fn()} />)
    const input = screen.getByLabelText('选择流水 CSV') as HTMLInputElement

    await userEvent.upload(input, csvFile('x'.repeat(2 * 1024 * 1024 + 1)))

    expect(await screen.findByText(/超过 2\.0 MB 上限/)).toBeTruthy()
    expect(mockedImport).not.toHaveBeenCalled()
    // Cleared so re-picking the same path after splitting the file still fires.
    expect(input.value).toBe('')
  })

  // JSON escaping only ever grows the body, so a file just under the cap can still
  // be over it once sent. Measuring the file alone would promise an import that 413s.
  it('measures the escaped request body, not just the file size', async () => {
    render(<TradeImportCard portfolioId="p1" onImported={vi.fn()} />)

    // Every newline costs two bytes once escaped: under the cap on disk, over it on the wire.
    await userEvent.upload(screen.getByLabelText('选择流水 CSV'), csvFile('\n'.repeat(2 * 1024 * 1024 - 100)))

    expect(await screen.findByText(/超过 2\.0 MB 上限/)).toBeTruthy()
    expect(mockedImport).not.toHaveBeenCalled()
  })

  // A file the parser cannot read at all comes back as a plain error, not a result
  // body; it still has to reach the user in Chinese rather than as a bare status.
  it('shows a file-level failure as the server worded it', async () => {
    mockedImport.mockRejectedValueOnce({
      isAxiosError: true,
      response: { status: 400, data: { code: 'VALIDATION_ERROR', message: '流水文件无法解析：文件是空的或不是 CSV' } },
    })
    render(<TradeImportCard portfolioId="p1" onImported={vi.fn()} />)

    await userEvent.upload(screen.getByLabelText('选择流水 CSV'), csvFile(''))

    expect(await screen.findByText(/文件是空的或不是 CSV/)).toBeTruthy()
  })
})
