/* eslint-disable react-refresh/only-export-components -- shadcn-style primitive re-export file */
import * as React from 'react'
import * as TabsPrimitive from '@radix-ui/react-tabs'
import { cn } from '@/lib/utils'

export const Tabs = TabsPrimitive.Root

export const TabsList = React.forwardRef<
  React.ComponentRef<typeof TabsPrimitive.List>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.List>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.List
    ref={ref}
    // Seven tabs do not fit across a phone. As an inline-flex they compressed
    // into each other instead of overflowing, so the labels went unreadable and
    // the last ones were unreachable either way. Scrolling the strip sideways
    // keeps every tab at its own width; `shrink-0` on the triggers is what stops
    // flex from squeezing them back down, and overscroll-contain keeps the swipe
    // from handing itself to the page once the strip hits its end.
    className={cn(
      'flex max-w-full items-center gap-1 overflow-x-auto overscroll-x-contain border-b border-border [&>*]:shrink-0',
      className,
    )}
    {...props}
  />
))
TabsList.displayName = 'TabsList'

export const TabsTrigger = React.forwardRef<
  React.ComponentRef<typeof TabsPrimitive.Trigger>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.Trigger>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.Trigger
    ref={ref}
    className={cn(
      'inline-flex items-center whitespace-nowrap rounded-t-md px-3 py-2 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground',
      // 36px is a mouse-sized target in a strip where the neighbouring tab is
      // 4px away; the finger version is 44, like every other control here.
      'max-md:min-h-11',
      'border-b-2 border-transparent -mb-px data-[state=active]:border-primary data-[state=active]:text-foreground',
      'focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring',
      className,
    )}
    {...props}
  />
))
TabsTrigger.displayName = 'TabsTrigger'

export const TabsContent = React.forwardRef<
  React.ComponentRef<typeof TabsPrimitive.Content>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.Content>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.Content ref={ref} className={cn('mt-4 focus-visible:outline-hidden', className)} {...props} />
))
TabsContent.displayName = 'TabsContent'
