/**
 * How the header button reaches the drawer.
 *
 * A window event rather than a prop or a context, for the same reason the command
 * palette uses one: the drawer is mounted once at the root of AppLayout while the
 * trigger lives in a sibling subtree. Its own file so AssistantDrawer.tsx keeps
 * exporting only a component.
 */
export const OPEN_ASSISTANT = 'open-assistant'

export function openAssistant(): void {
  window.dispatchEvent(new Event(OPEN_ASSISTANT))
}
