import { afterEach, describe, expect, it } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { Skeleton } from './skeleton'
import { Tabs, TabsList, TabsTrigger, TabsContent } from './tabs'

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
})
