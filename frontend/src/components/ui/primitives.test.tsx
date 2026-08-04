import { afterEach, describe, expect, it } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { Skeleton } from './skeleton'
import { Tabs, TabsList, TabsTrigger, TabsContent } from './tabs'
import { Select } from './select'
import { FilterChip, ToggleButton } from './toggle'
import { Input } from './input'

afterEach(() => cleanup())

describe('ui primitives', () => {
  it('Skeleton renders an element with the animate-pulse class', () => {
    render(<Skeleton data-testid="sk" className="h-4 w-10" />)
    expect(screen.getByTestId('sk').className).toContain('animate-pulse')
  })

  it('Tabs shows the active tab content', () => {
    render(
      <Tabs defaultValue="a">
        <TabsList>
          <TabsTrigger value="a">A</TabsTrigger>
          <TabsTrigger value="b">B</TabsTrigger>
        </TabsList>
        <TabsContent value="a">content-a</TabsContent>
        <TabsContent value="b">content-b</TabsContent>
      </Tabs>,
    )
    expect(screen.getByText('content-a')).toBeInTheDocument()
  })

  // The whole reason Select exists: 15 of the app's hand-styled selects had copied
  // Input's base classes and dropped the focus-visible ring, leaving keyboard users
  // with no visible focus. Comparing against Input pins that they stay in step.
  it('Select carries the same focus ring as Input', () => {
    render(
      <>
        <Select data-testid="sel"><option>a</option></Select>
        <Input data-testid="inp" />
      </>,
    )
    const ring = 'focus-visible:ring-2'
    expect(screen.getByTestId('inp').className).toContain(ring)
    expect(screen.getByTestId('sel').className).toContain(ring)
  })

  it('Select size="sm" matches the small button height', () => {
    render(<Select size="sm" data-testid="sel"><option>a</option></Select>)
    expect(screen.getByTestId('sel').className).toContain('h-9')
  })

  // A toggle whose state lives only in a className tells a screen reader nothing.
  it('ToggleButton announces its pressed state', () => {
    render(<>
      <ToggleButton pressed>on</ToggleButton>
      <ToggleButton pressed={false}>off</ToggleButton>
    </>)
    expect(screen.getByRole('button', { name: 'on' }).getAttribute('aria-pressed')).toBe('true')
    expect(screen.getByRole('button', { name: 'off' }).getAttribute('aria-pressed')).toBe('false')
  })

  it('FilterChip announces its active state', () => {
    render(<>
      <FilterChip active>全部</FilterChip>
      <FilterChip active={false}>白酒</FilterChip>
    </>)
    expect(screen.getByRole('button', { name: '全部' }).getAttribute('aria-pressed')).toBe('true')
    expect(screen.getByRole('button', { name: '白酒' }).getAttribute('aria-pressed')).toBe('false')
  })

  // Both toggles default to type="button". Inside a form, a bare <button> submits,
  // so a filter chip in a search form would reload the page instead of filtering.
  it('both toggles default to type=button', () => {
    render(<>
      <ToggleButton pressed={false}>t</ToggleButton>
      <FilterChip active={false}>c</FilterChip>
    </>)
    expect(screen.getByRole('button', { name: 't' }).getAttribute('type')).toBe('button')
    expect(screen.getByRole('button', { name: 'c' }).getAttribute('type')).toBe('button')
  })
})
