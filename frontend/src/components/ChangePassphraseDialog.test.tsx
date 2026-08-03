import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, fireEvent, waitFor, cleanup } from '@testing-library/react'
import { ChangePassphraseDialog } from './ChangePassphraseDialog'
import * as authApi from '@/lib/auth-api'

vi.mock('@/lib/auth-api', () => ({ changePassphrase: vi.fn() }))

describe('ChangePassphraseDialog', () => {
  beforeEach(() => vi.clearAllMocks())
  afterEach(() => cleanup())

  it('submits old and new passphrase', async () => {
    vi.mocked(authApi.changePassphrase).mockResolvedValueOnce()
    const onOpenChange = vi.fn()
    render(<ChangePassphraseDialog open onOpenChange={onOpenChange} />)

    fireEvent.change(screen.getByLabelText('当前口令'), { target: { value: 'admin12345' } })
    fireEvent.change(screen.getByLabelText('新口令'), { target: { value: 'brand-new' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))

    await waitFor(() =>
      expect(authApi.changePassphrase).toHaveBeenCalledWith('admin12345', 'brand-new'),
    )
  })

  it('clears stale success state when reopened', async () => {
    vi.mocked(authApi.changePassphrase).mockResolvedValueOnce()
    const { rerender } = render(<ChangePassphraseDialog open onOpenChange={vi.fn()} />)
    fireEvent.change(screen.getByLabelText('当前口令'), { target: { value: 'admin12345' } })
    fireEvent.change(screen.getByLabelText('新口令'), { target: { value: 'brand-new' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(screen.getByText('口令已更新')).toBeInTheDocument())

    // The dialog stays mounted (only `open` toggles); reopening must not show
    // the previous success message.
    rerender(<ChangePassphraseDialog open={false} onOpenChange={vi.fn()} />)
    rerender(<ChangePassphraseDialog open onOpenChange={vi.fn()} />)
    await waitFor(() => expect(screen.queryByText('口令已更新')).not.toBeInTheDocument())
  })
})

describe('ChangePassphraseDialog feedback', () => {
  beforeEach(() => vi.clearAllMocks())
  afterEach(() => cleanup())

  it('announces a failure', async () => {
    vi.mocked(authApi.changePassphrase).mockRejectedValueOnce(new Error('当前口令不正确'))
    render(<ChangePassphraseDialog open onOpenChange={vi.fn()} />)
    fireEvent.change(screen.getByLabelText('当前口令'), { target: { value: 'wrong' } })
    fireEvent.change(screen.getByLabelText('新口令'), { target: { value: 'brand-new' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('当前口令不正确')
  })

  it('announces success', async () => {
    vi.mocked(authApi.changePassphrase).mockResolvedValueOnce()
    render(<ChangePassphraseDialog open onOpenChange={vi.fn()} />)
    fireEvent.change(screen.getByLabelText('当前口令'), { target: { value: 'admin12345' } })
    fireEvent.change(screen.getByLabelText('新口令'), { target: { value: 'brand-new' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByRole('status')).toHaveTextContent('口令已更新')
  })
})
