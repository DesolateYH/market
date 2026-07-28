import { describe, expect, it, afterEach } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { NotFoundPage } from './NotFoundPage'

describe('NotFoundPage', () => {
  afterEach(cleanup)

  it('says which path is missing and offers a way back', () => {
    render(
      <MemoryRouter initialEntries={['/portfolioss']}>
        <NotFoundPage />
      </MemoryRouter>,
    )
    expect(screen.getByText('页面不存在')).toBeInTheDocument()
    expect(screen.getByText(/\/portfolioss/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '返回仪表盘' })).toHaveAttribute('href', '/')
  })
})
