/**
 * copyText puts `text` on the clipboard, and reports whether that worked.
 *
 * The async clipboard alone is not enough here. The Android shell points the
 * WebView at `http://example.com` (mobile/capacitor.config.json), and plain
 * http is not a secure context, so inside the shell `navigator.clipboard` is
 * undefined: every copy button in the app answered "复制失败，请手动选择内容复制"
 * on every press there while working in the browser, where the app is served
 * over localhost or https. A clipboard that exists is not a permission either —
 * the write can still be rejected, and the user cannot tell that apart from the
 * missing one — so a rejection falls through to the same fallback rather than
 * being reported as a failure.
 *
 * `document.execCommand` is deprecated, and it is also the only copy path a
 * non-secure WebView has.
 */
export async function copyText(text: string): Promise<boolean> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // Fall through: the command below may still be allowed.
    }
  }
  return copyViaSelection(text)
}

function copyViaSelection(text: string): boolean {
  const selection = document.getSelection()
  // Copying moves the selection onto the staging field, which would silently
  // drop whatever the user had highlighted on the page.
  const previous = selection && selection.rangeCount > 0 ? selection.getRangeAt(0) : null

  const field = document.createElement('textarea')
  field.value = text
  // readonly keeps the phone keyboard from opening over the page for a field
  // the user never asked for. `display: none` or `hidden` would be simpler but
  // has no selectable text, so the copy would take nothing — the field has to
  // be laid out, just off-screen. `fixed` keeps it from extending the document
  // and moving the scroll position on the way past.
  field.readOnly = true
  field.style.position = 'fixed'
  field.style.top = '-9999px'
  field.style.left = '-9999px'
  document.body.appendChild(field)

  try {
    field.select()
    // iOS Safari ignores select() on a readonly field; the explicit range is
    // what it does honour.
    field.setSelectionRange(0, text.length)
    return document.execCommand('copy')
  } catch {
    return false
  } finally {
    field.remove()
    if (previous && selection) {
      selection.removeAllRanges()
      selection.addRange(previous)
    }
  }
}
