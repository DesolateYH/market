import { afterEach, describe, expect, it, vi } from 'vitest'
import { copyText } from './copy-text'

/**
 * The Android shell points the WebView at http://example.com (see
 * mobile/capacitor.config.json), and plain http is not a secure context, so
 * `navigator.clipboard` is not defined there at all. A copy path that knows only
 * about the async clipboard reports failure on every press inside the shell
 * while working fine in the browser — hence the execCommand fallback.
 */

const setClipboard = (value: unknown) =>
  Object.defineProperty(navigator, 'clipboard', { value, configurable: true })

/**
 * Records the DOM as the copy command saw it. The real command copies whatever
 * is selected at that moment, so a staging field that is already gone, empty or
 * unselectable by then would copy nothing at all — those are the interesting
 * failures, and they are invisible if the assertion runs after the call.
 */
function stubExecCommand({ result = true, clobberSelection = false } = {}) {
  const staged: { text: string; readOnly: boolean; display: string; position: string }[] = []
  const execCommand = vi.fn((command: string) => {
    const field = document.querySelector('textarea')
    if (field) {
      staged.push({
        text: field.value,
        readOnly: field.readOnly,
        display: field.style.display,
        position: field.style.position,
      })
    }
    // A browser moves the selection onto the field it copies from; simulate that
    // so the caller's restore path has something to put back.
    if (clobberSelection) document.getSelection()?.removeAllRanges()
    return command === 'copy' ? result : false
  })
  Object.defineProperty(document, 'execCommand', { value: execCommand, configurable: true })
  return { execCommand, staged }
}

afterEach(() => {
  Reflect.deleteProperty(document, 'execCommand')
  Reflect.deleteProperty(navigator, 'clipboard')
  document.body.innerHTML = ''
})

describe('copyText', () => {
  it('uses the async clipboard where it exists, without touching the DOM', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    setClipboard({ writeText })
    const { execCommand } = stubExecCommand()

    await expect(copyText('清单')).resolves.toBe(true)

    expect(writeText).toHaveBeenCalledWith('清单')
    expect(execCommand).not.toHaveBeenCalled()
    expect(document.querySelectorAll('textarea')).toHaveLength(0)
  })

  it('falls back to the copy command when there is no clipboard at all', async () => {
    setClipboard(undefined)
    const { execCommand, staged } = stubExecCommand()

    await expect(copyText('清单')).resolves.toBe(true)

    expect(execCommand).toHaveBeenCalledWith('copy')
    expect(staged).toHaveLength(1)
    expect(staged[0].text).toBe('清单')
  })

  // A clipboard object is not a permission: the shell can expose one and still
  // reject the write, and that reads to the user exactly like the missing one.
  it('falls back when the clipboard is there but rejects the write', async () => {
    setClipboard({ writeText: vi.fn().mockRejectedValue(new Error('denied')) })
    const { execCommand, staged } = stubExecCommand()

    await expect(copyText('清单')).resolves.toBe(true)

    expect(execCommand).toHaveBeenCalledWith('copy')
    expect(staged[0].text).toBe('清单')
  })

  it('stages the text somewhere it can still be selected, and leaves nothing behind', async () => {
    setClipboard(undefined)
    const { staged } = stubExecCommand()

    await copyText('清单')

    // display:none has no selectable text, so the copy would take nothing; the
    // field has to be on the page and merely out of sight.
    expect(staged[0].display).not.toBe('none')
    expect(staged[0].position).toBe('fixed')
    // readonly keeps the phone keyboard from opening over the field.
    expect(staged[0].readOnly).toBe(true)
    expect(document.querySelectorAll('textarea')).toHaveLength(0)
  })

  it('gives the user back whatever they had selected', async () => {
    document.body.innerHTML = '<p id="picked">选中的正文</p>'
    const range = document.createRange()
    range.selectNodeContents(document.getElementById('picked')!)
    const selection = document.getSelection()!
    selection.removeAllRanges()
    selection.addRange(range)

    setClipboard(undefined)
    stubExecCommand({ clobberSelection: true })

    await copyText('清单')

    expect(document.getSelection()?.toString()).toBe('选中的正文')
  })

  it('reports failure when the copy command refuses too', async () => {
    setClipboard(undefined)
    stubExecCommand({ result: false })

    await expect(copyText('清单')).resolves.toBe(false)
  })

  it('reports failure when there is no copy command either', async () => {
    setClipboard(undefined)
    // jsdom has no execCommand of its own, so this is the "nothing works" case.
    expect('execCommand' in document).toBe(false)

    await expect(copyText('清单')).resolves.toBe(false)
  })
})
