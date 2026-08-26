import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { CHUNK_HEIGHT_RATIO, CHUNK_OVERLAP_RATIO, MAX_CHUNKS, sliceScreenshot } from './slice-screenshot'

/*
jsdom has no canvas and no createImageBitmap, so both are stubbed. That is not a
weakness of these tests: what can regress here is the decision-making — how many
chunks, whether they overlap, and what happens when one of them fails to encode —
and none of that is about pixels. The one thing a stub cannot check is that a
real WebView survives the memory, which is what the ≤3MB passthrough and the
fallback exist for.
*/

type BitmapStub = { width: number; height: number; close: () => void }

let drawnRects: Array<{ sy: number; sh: number }> = []
let closed = 0
let toBlobFails: number | null = null

function stubImageBitmap(width: number, height: number) {
  vi.stubGlobal('createImageBitmap', vi.fn(async (): Promise<BitmapStub> => ({
    width,
    height,
    close: () => { closed += 1 },
  })))
}

function stubCanvas() {
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation((() => ({
    fillStyle: '',
    fillRect: () => {},
    drawImage: (_img: unknown, _sx: number, sy: number, _sw: number, sh: number) => {
      drawnRects.push({ sy, sh })
    },
  })) as unknown as HTMLCanvasElement['getContext'])

  vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation(function (
    this: HTMLCanvasElement,
    callback: BlobCallback,
  ) {
    const index = drawnRects.length - 1
    if (toBlobFails !== null && index === toBlobFails) {
      callback(null)
      return
    }
    callback(new Blob([new Uint8Array(64)], { type: 'image/jpeg' }))
  } as unknown as HTMLCanvasElement['toBlob'])
}

function bigFile(bytes: number): File {
  return new File([new Uint8Array(bytes)], 'holdings.png', { type: 'image/png' })
}

beforeEach(() => {
  drawnRects = []
  closed = 0
  toBlobFails = null
  stubCanvas()
})

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('sliceScreenshot', () => {
  /**
   * A small screenshot is handed back untouched, and never decoded.
   *
   * Decoding costs the memory this whole function exists to avoid, and a capture
   * that already fits has nothing to gain from being re-encoded. The identity
   * check matters: the caller uploads whatever comes back.
   */
  it('passes a small screenshot straight through without decoding it', async () => {
    const decode = vi.fn()
    vi.stubGlobal('createImageBitmap', decode)
    const file = bigFile(1024)

    const chunks = await sliceScreenshot(file)

    expect(chunks).toEqual([file])
    expect(decode).not.toHaveBeenCalled()
  })

  /**
   * A tall capture is cut into chunks that overlap.
   *
   * The overlap is the same mechanism the server's slicer uses and exists for the
   * same reason: a fund row landing on a cut has to survive whole in one of the
   * two neighbours, because the model is told to skip anything it cannot see in
   * full. The dedupe on the server drops the rows that get read twice.
   */
  it('cuts a tall capture into overlapping chunks', async () => {
    const width = 1080
    const height = 24000
    stubImageBitmap(width, height)

    const chunks = await sliceScreenshot(bigFile(40 << 20))

    expect(chunks.length).toBeGreaterThan(1)
    expect(chunks).toHaveLength(drawnRects.length)
    for (let i = 1; i < drawnRects.length; i += 1) {
      const previousBottom = drawnRects[i - 1].sy + drawnRects[i - 1].sh
      expect(drawnRects[i].sy).toBeLessThan(previousBottom)
    }
    // Every row of the source has to appear in some chunk.
    expect(drawnRects[0].sy).toBe(0)
    const last = drawnRects[drawnRects.length - 1]
    expect(last.sy + last.sh).toBe(height)
  })

  it('names the chunks in reading order, since that is what the server relies on', async () => {
    stubImageBitmap(1080, 24000)
    const chunks = await sliceScreenshot(bigFile(40 << 20))
    expect(chunks.map((c) => c.name)).toEqual(
      chunks.map((_, i) => `holdings-${i + 1}.jpg`),
    )
    for (const chunk of chunks) expect(chunk.type).toBe('image/jpeg')
  })

  /**
   * One failed chunk fails the whole thing.
   *
   * Uploading three of eight chunks would import three eighths of a holdings
   * list and call it a success — rows, names, plausible totals, and no way to
   * tell. Every other guard in this import path exists to stop exactly that.
   */
  it('throws rather than returning a partial set when a chunk will not encode', async () => {
    stubImageBitmap(1080, 24000)
    toBlobFails = 1

    await expect(sliceScreenshot(bigFile(40 << 20))).rejects.toThrow()
  })

  // The bitmap is the large allocation; leaking it defeats the point.
  it('releases the decoded bitmap, including when a chunk fails', async () => {
    stubImageBitmap(1080, 24000)
    await sliceScreenshot(bigFile(40 << 20))
    expect(closed).toBe(1)

    closed = 0
    drawnRects = []
    toBlobFails = 0
    await expect(sliceScreenshot(bigFile(40 << 20))).rejects.toThrow()
    expect(closed).toBe(1)
  })

  /**
   * A capture too tall for the chunk cap is still cut, just coarsely.
   *
   * The server's own budget decides what gets read; the client's job is to keep
   * every upload inside the limits, not to second-guess how much will fit.
   */
  it('never emits more chunks than the server will accept', async () => {
    stubImageBitmap(1080, 400000)
    const chunks = await sliceScreenshot(bigFile(60 << 20))
    expect(chunks.length).toBeLessThanOrEqual(MAX_CHUNKS)
    const last = drawnRects[drawnRects.length - 1]
    expect(last.sy + last.sh).toBe(400000)
  })

  // A capture that is tall but not scrolling-tall is one screen; cutting it
  // would hand the model half a row for no reason.
  it('leaves a normal-shaped image in one piece', async () => {
    stubImageBitmap(1080, 1500)
    const chunks = await sliceScreenshot(bigFile(4 << 20))
    expect(chunks).toHaveLength(1)
  })

  it('exposes the geometry it shares with the server slicer', () => {
    // Same overlap ratio as the Go slicer's sliceOverlapRatio, for the same
    // reason. Drifting apart would not break a test on either side.
    expect(CHUNK_OVERLAP_RATIO).toBeCloseTo(0.15)
    expect(CHUNK_HEIGHT_RATIO).toBeGreaterThan(2)
  })
})
