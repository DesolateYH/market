/* eslint-disable react-refresh/only-export-components -- shadcn-style primitive re-export file */
import * as React from 'react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { X } from 'lucide-react'
import { cn } from '@/lib/utils'

export const Sheet = DialogPrimitive.Root
export const SheetTrigger = DialogPrimitive.Trigger
export const SheetClose = DialogPrimitive.Close
export const SheetTitle = DialogPrimitive.Title
export const SheetDescription = DialogPrimitive.Description

/** Groups a Title/Description pair. Usually `className="sr-only"`. */
export function SheetHeader({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return <div className={cn('flex flex-col gap-1.5', className)} {...props} />
}

export const SheetContent = React.forwardRef<
  React.ComponentRef<typeof DialogPrimitive.Content>,
  React.ComponentPropsWithoutRef<typeof DialogPrimitive.Content> & {
    title?: string
    /** Which edge the panel is pinned to. A right-hand nav rail is a real layout. */
    side?: 'left' | 'right'
  }
  // title='' is the opt-out, same convention as Skeleton's decorative `label=''`:
  // a caller that renders its own SheetTitle must be able to stop this one, or
  // Radix emits two elements carrying the one id it points aria-labelledby at.
>(({ className, children, title = '菜单', side = 'left', ...props }, ref) => (
  <DialogPrimitive.Portal>
    <DialogPrimitive.Overlay className="fixed inset-0 z-40 bg-black/40 data-[state=open]:animate-in data-[state=open]:fade-in" />
    <DialogPrimitive.Content
      ref={ref}
      // inset-y-0 pins the panel to the viewport height, so anything taller
      // than the screen was simply cut off with no way to reach it — an admin's
      // 12-item nav does not fit an iPhone SE, and nothing fits in landscape.
      //
      // The vertical padding adds the safe-area insets to that 1rem. inset-y-0
      // reaches the physical top and bottom of an edge-to-edge Android WebView,
      // which put the assistant's title under the status bar and its send button
      // under the gesture bar. The insets are 0 in a browser, so the padding
      // stays 1rem there.
      className={cn(
        'fixed inset-y-0 z-50 w-64 overflow-y-auto overscroll-contain border-border bg-background px-4 shadow-lg focus:outline-hidden',
        'pt-[calc(1rem+env(safe-area-inset-top))] pb-[calc(1rem+env(safe-area-inset-bottom))]',
        side === 'right' ? 'right-0 border-l' : 'left-0 border-r',
        className,
      )}
      {...props}
    >
      {title === '' ? null : <DialogPrimitive.Title className="sr-only">{title}</DialogPrimitive.Title>}
      {/* Absolute positioning measures from the border edge, not the padding
          box, so top-3 alone would land the close button inside the status bar
          strip the panel now pads away from. */}
      <DialogPrimitive.Close className="absolute right-3 top-[calc(0.75rem+env(safe-area-inset-top))] inline-flex h-8 w-8 items-center justify-center rounded-md text-muted-foreground hover:bg-accent" aria-label="关闭">
        <X className="h-4 w-4" />
      </DialogPrimitive.Close>
      {children}
    </DialogPrimitive.Content>
  </DialogPrimitive.Portal>
))
SheetContent.displayName = 'SheetContent'
