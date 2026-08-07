import { fireEvent, screen, within } from '@testing-library/react'

/**
 * Helpers for the in-app confirmation dialog (see components/ui/dialog).
 *
 * Before it existed these assertions were `vi.spyOn(window, 'confirm')`, which
 * checked that a string was passed to the browser — not that the user could read
 * it, not that cancelling worked, and not that the wording ever reached the DOM.
 * Driving the real dialog tests the thing the user actually sees.
 */
function dialog(): HTMLElement {
  return screen.getByRole('dialog')
}

/** The full text of the open dialog, for asserting on its wording. */
export function confirmText(): string {
  return dialog().textContent ?? ''
}

/** Presses the dialog's affirmative button, whatever it is labelled. */
export function acceptConfirm(): void {
  // The close X is last in the DOM (so initial focus lands on 取消, the safe
  // answer), which is why it is filtered out rather than indexed around.
  const buttons = within(dialog())
    .getAllByRole('button')
    .filter((b) => b.getAttribute('aria-label') !== '关闭')
  fireEvent.click(buttons[buttons.length - 1])
}

/** Presses 取消, which must leave the action undone. */
export function rejectConfirm(): void {
  fireEvent.click(within(dialog()).getByRole('button', { name: '取消' }))
}
