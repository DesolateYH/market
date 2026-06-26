import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { ChangePassphraseDialog } from './ChangePassphraseDialog'
import * as authApi from '@/lib/auth-api'

vi.mock('@/lib/auth-api', () => ({ changePassphrase: vi.fn() }))

describe('ChangePassphraseDialog', () => {
  beforeEach(() => vi.clearAllMocks())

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
})
