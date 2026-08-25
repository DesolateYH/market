import { describe, expect, it, vi, afterEach } from 'vitest'
import { compressScreenshot } from './compress-screenshot'

/**
 * jsdom has neither createImageBitmap nor canvas.toBlob, so the pipeline is
 * stubbed. What is under test is the decision logic: when to re-encode, what to
 * keep, and that failure means the original file — never a broken upload.
 */

function bigPng(bytes: number): File {
  return new File([new Uint8Array(bytes)], '截图.png', { type: 'image/png' })
}

function stubPipeline(encoded: Blob | null) {
  vi.stubGlobal(
    'createImageBitmap',
    vi.fn().mockResolvedValue({ width: 4, height: 4, close: vi.fn() }),
  )
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({
    fillRect: vi.fn(),
    drawImage: vi.fn(),
  } as unknown as CanvasRenderingContext2D)
  vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation((cb) => cb(encoded))
}

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('compressScreenshot', () => {
  it('leaves a small file untouched', async () => {
    const file = bigPng(100 * 1024)
    expect(await compressScreenshot(file)).toBe(file)
  })

  it('re-encodes a big screenshot as jpeg', async () => {
    stubPipeline(new Blob([new Uint8Array(50 * 1024)], { type: 'image/jpeg' }))
    const out = await compressScreenshot(bigPng(9 * 1024 * 1024))
    expect(out.type).toBe('image/jpeg')
    expect(out.name).toBe('截图.jpg')
    expect(out.size).toBe(50 * 1024)
  })

  it('keeps the original when the re-encode comes out bigger', async () => {
    stubPipeline(new Blob([new Uint8Array(10 * 1024 * 1024)], { type: 'image/jpeg' }))
    const file = bigPng(4 * 1024 * 1024)
    expect(await compressScreenshot(file)).toBe(file)
  })

  it('keeps the original when the pipeline breaks', async () => {
    vi.stubGlobal('createImageBitmap', vi.fn().mockRejectedValue(new Error('unsupported')))
    const file = bigPng(9 * 1024 * 1024)
    expect(await compressScreenshot(file)).toBe(file)
  })
})
