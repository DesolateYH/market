import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Dialog, DialogContent, DialogTitle, useConfirm, usePrompt } from './dialog'

afterEach(() => cleanup())

function Harness({ onAnswer, destructive = false }: { onAnswer: (v: boolean) => void; destructive?: boolean }) {
  const { confirm, confirmDialog } = useConfirm()
  return (
    <>
      <button
        type="button"
        onClick={() => void confirm({
          title: '删除这条流水？',
          description: '成本和已实现盈亏会随之重算。',
          confirmLabel: '删除',
          destructive,
        }).then(onAnswer)}
      >
        触发
      </button>
      {confirmDialog}
    </>
  )
}

describe('useConfirm', () => {
  it('resolves true only when the confirm button is pressed', async () => {
    const onAnswer = vi.fn()
    render(<Harness onAnswer={onAnswer} />)

    await userEvent.click(screen.getByRole('button', { name: '触发' }))
    expect(await screen.findByText('删除这条流水？')).toBeTruthy()
    expect(screen.getByText('成本和已实现盈亏会随之重算。')).toBeTruthy()

    await userEvent.click(screen.getByRole('button', { name: '删除' }))
    expect(onAnswer).toHaveBeenCalledWith(true)
    expect(screen.queryByText('删除这条流水？')).toBeNull()
  })

  it('resolves false when cancelled', async () => {
    const onAnswer = vi.fn()
    render(<Harness onAnswer={onAnswer} />)
    await userEvent.click(screen.getByRole('button', { name: '触发' }))
    await userEvent.click(await screen.findByRole('button', { name: '取消' }))
    expect(onAnswer).toHaveBeenCalledWith(false)
  })

  // Every dismissal path has to answer. A caller that awaits the promise would
  // otherwise hang forever on Escape, leaving its button spinner stuck.
  it('resolves false when dismissed with Escape', async () => {
    const onAnswer = vi.fn()
    render(<Harness onAnswer={onAnswer} />)
    await userEvent.click(screen.getByRole('button', { name: '触发' }))
    await screen.findByRole('dialog')
    await userEvent.keyboard('{Escape}')
    expect(onAnswer).toHaveBeenCalledWith(false)
  })

  it('marks an irreversible action with the destructive button style', async () => {
    render(<Harness onAnswer={vi.fn()} destructive />)
    await userEvent.click(screen.getByRole('button', { name: '触发' }))
    const confirmButton = await screen.findByRole('button', { name: '删除' })
    expect(confirmButton.className).toContain('bg-destructive')
  })
})

function PromptHarness({ onAnswer }: { onAnswer: (v: string | null) => void }) {
  const { prompt, promptDialog } = usePrompt()
  return (
    <>
      <button
        type="button"
        onClick={() => void prompt({
          title: '重置该账号的口令',
          label: '新口令',
          type: 'password',
          validate: (value) => (value.length < 6 ? '口令至少 6 位' : ''),
        }).then(onAnswer)}
      >
        触发
      </button>
      {promptDialog}
    </>
  )
}

describe('usePrompt', () => {
  // The native prompt could only reject after it had closed and thrown away what
  // was typed, so the account page's "口令至少 6 位" arrived with an empty box.
  it('validates in place, keeping what was typed', async () => {
    const onAnswer = vi.fn()
    render(<PromptHarness onAnswer={onAnswer} />)
    await userEvent.click(screen.getByRole('button', { name: '触发' }))

    const input = await screen.findByLabelText('新口令')
    await userEvent.type(input, 'abc')
    await userEvent.click(screen.getByRole('button', { name: '确定' }))
    expect(await screen.findByText('口令至少 6 位')).toBeTruthy()
    expect(onAnswer).not.toHaveBeenCalled()
    expect((input as HTMLInputElement).value).toBe('abc')

    await userEvent.type(input, 'def')
    await userEvent.click(screen.getByRole('button', { name: '确定' }))
    expect(onAnswer).toHaveBeenCalledWith('abcdef')
  })

  // An admin resets a passphrase with the account holder next to them more often
  // than not; the native prompt shows it in clear text.
  it('masks a passphrase while it is typed', async () => {
    render(<PromptHarness onAnswer={vi.fn()} />)
    await userEvent.click(screen.getByRole('button', { name: '触发' }))
    expect((await screen.findByLabelText('新口令')).getAttribute('type')).toBe('password')
  })

  it('resolves null when cancelled', async () => {
    const onAnswer = vi.fn()
    render(<PromptHarness onAnswer={onAnswer} />)
    await userEvent.click(screen.getByRole('button', { name: '触发' }))
    await userEvent.click(await screen.findByRole('button', { name: '取消' }))
    expect(onAnswer).toHaveBeenCalledWith(null)
  })
})

describe('DialogContent on a phone', () => {
  function open() {
    render(
      <Dialog open onOpenChange={vi.fn()}>
        <DialogContent title="对话框">
          <DialogTitle>标题</DialogTitle>
        </DialogContent>
      </Dialog>,
    )
    return screen.getByRole('dialog')
  }

  /**
   * A centred dialog is a desktop shape.
   *
   * On a 6.7" phone held in one hand the middle of the screen is where the
   * buttons are and the bottom third is where the thumb is, so every answer to
   * every confirmation is a two-handed reach — including the destructive ones,
   * which is exactly where a stretch turns into a mis-tap. Anchored to the
   * bottom edge, the buttons land under the thumb and the sheet reads as
   * something that came up from the edge rather than something that appeared
   * over the page.
   */
  it('anchors to the bottom edge, where the thumb is', () => {
    const panel = open()
    expect(panel.className).toContain('max-md:bottom-0')
    expect(panel.className).toContain('max-md:inset-x-0')
    // And stays centred above `md`, where a bottom sheet would be a 1400px-wide
    // strip along the foot of a monitor.
    expect(panel.className).toContain('md:top-1/2')
  })

  // Pinned to the physical bottom of an edge-to-edge WebView, so the last row of
  // buttons sits under the gesture bar unless the panel pads itself away from it.
  it('keeps its buttons clear of the gesture area', () => {
    // The padding specifically, not just any mention of the inset: the max-height
    // already subtracts it, and a panel that is short enough not to hit the cap
    // gets nothing out of that.
    expect(open().className).toContain('max-md:pb-[calc(1.25rem+var(--sa-bottom))]')
  })

  /**
   * The prompt's field had been hand-rolled from a copy of Input's classes, which
   * is how it missed the phone sizing Input has: 14px text (which makes iOS zoom
   * the page on focus) and a 40px target. It is the same input — and this is the
   * one place in the app where what gets typed is a new passphrase.
   */
  it('uses the shared Input for the prompt field, phone sizing and all', async () => {
    function PromptHarness() {
      const { prompt, promptDialog } = usePrompt()
      return (
        <>
          <button type="button" onClick={() => void prompt({ title: '改口令', label: '新口令' })}>触发</button>
          {promptDialog}
        </>
      )
    }
    render(<PromptHarness />)
    await userEvent.click(screen.getByRole('button', { name: '触发' }))
    const field = screen.getByLabelText('新口令')
    expect(field.className).toContain('max-md:text-base')
    expect(field.className).toContain('max-md:h-11')
  })
})
