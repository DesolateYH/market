import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { DataTable, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from './table'

afterEach(() => cleanup())

function sample(minWidth = 420) {
  return (
    <DataTable minWidth={minWidth}>
      <TableHeader>
        <TableRow><TableHead>代码</TableHead><TableHead>金额</TableHead></TableRow>
      </TableHeader>
      <TableBody>
        <TableRow><TableCell>110022</TableCell><TableCell>6000</TableCell></TableRow>
      </TableBody>
    </DataTable>
  )
}

describe('DataTable', () => {
  // Nine tables once shipped without a minimum width: on a phone a six-column
  // holdings table became six columns of two characters, which reads as corrupted
  // data rather than as something to swipe sideways.
  it('gives the table a minimum width so its columns cannot crush', () => {
    render(sample(720))
    const table = screen.getByRole('table')
    expect(table.style.minWidth).toBe('720px')
  })

  // The minimum is useless without something to scroll inside.
  it('puts the table in a horizontally scrollable box', () => {
    render(sample())
    const box = screen.getByRole('table').parentElement
    expect(box?.className).toContain('overflow-x-auto')
    // Otherwise the swipe that runs past the table's end scrolls the page instead.
    expect(box?.className).toContain('overscroll-x-contain')
  })

  it('still renders a real table for assistive tech', () => {
    render(sample())
    expect(screen.getByRole('table')).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: '代码' })).toBeInTheDocument()
    expect(screen.getByRole('cell', { name: '110022' })).toBeInTheDocument()
  })

  // The plain Table is what a caller reaches for when the table is narrow enough
  // not to need a minimum; it must not silently acquire one.
  it('leaves the bare Table without a minimum width', () => {
    render(<Table><TableBody><TableRow><TableCell>x</TableCell></TableRow></TableBody></Table>)
    expect(screen.getByRole('table').style.minWidth).toBe('')
  })
})
