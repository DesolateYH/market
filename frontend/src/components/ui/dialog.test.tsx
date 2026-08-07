import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useConfirm } from './dialog'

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
