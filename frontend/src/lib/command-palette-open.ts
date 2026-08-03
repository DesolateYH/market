/**
 * How the layout's search controls reach the command palette.
 *
 * A window event rather than a prop or a context: the palette is mounted once
 * at the root of AppLayout, while the triggers live in a sibling subtree, and
 * the keyboard shortcut it already listens for is a window listener anyway.
 * Its own file so CommandPalette.tsx keeps exporting only a component.
 */
export const OPEN_COMMAND_PALETTE = 'open-command-palette'

export function openCommandPalette(): void {
  window.dispatchEvent(new Event(OPEN_COMMAND_PALETTE))
}
