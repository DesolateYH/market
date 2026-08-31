import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { AccountList } from './AdminLists'

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

type AccountListProps = Parameters<typeof AccountList>[0]

function renderList(overrides: Partial<AccountListProps> = {}) {
  const props: AccountListProps = {
    accounts: [{ id: 'a1', name: '小李', role: 'user' }],
    onConfigure: vi.fn(),
    onResetPassphrase: vi.fn(),
    onDelete: vi.fn(),
    ...overrides,
  }
  render(<MemoryRouter><AccountList {...props} /></MemoryRouter>)
  return props
}

describe('AccountList', () => {
  it('每行只有名字、角色和一个操作入口', () => {
    renderList()
    expect(screen.getByText('小李')).toBeInTheDocument()
    expect(screen.getByText('普通用户')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '小李 的操作' })).toBeInTheDocument()
    // The three labels together are wider than a 390px screen; none of them may
    // sit in the row itself.
    expect(screen.queryByRole('button', { name: 'AI 与数据源配置' })).toBeNull()
    expect(screen.queryByRole('button', { name: '重置口令' })).toBeNull()
  })

  it('菜单里三件事都能做，删除那条写明删的是账号', async () => {
    const user = userEvent.setup()
    const props = renderList()
    // Radix opens on pointerdown, which fireEvent.click does not produce.
    await user.click(screen.getByRole('button', { name: '小李 的操作' }))

    expect(await screen.findByRole('menuitem', { name: /AI 与数据源配置/ })).toBeInTheDocument()
    expect(screen.getByRole('menuitem', { name: /重置口令/ })).toBeInTheDocument()
    // 删除 alone, in a row of three buttons, could have meant any of them.
    expect(screen.getByRole('menuitem', { name: /删除账号/ })).toBeInTheDocument()

    await user.click(screen.getByRole('menuitem', { name: /删除账号/ }))
    expect(props.onDelete).toHaveBeenCalledWith('a1')
  })

  it('管理员这一行如实标出角色', () => {
    renderList({ accounts: [{ id: 'a0', name: '老板', role: 'admin' }] })
    expect(screen.getByText('管理员')).toBeInTheDocument()
  })
})
