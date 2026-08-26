/**
 * Cuts a screenshot into upload-sized chunks before it leaves the phone.
 *
 * This replaces re-encoding the whole capture in one piece, which could not work
 * on the device it was written for. A 12-screen holdings screenshot is about
 * 1080x28000; re-encoding it needs a full-size ImageBitmap (~124MB) and a
 * full-size canvas (~124MB) alive at the same moment, and a WebView will not
 * allocate 250MB. `toBlob` then answered null, the old code fell back to the
 * original PNG *silently*, and the upload died at the server's size ceiling with
 * a message about compressing a file the user had no way to compress.
 *
 * Cutting first means the canvas is one chunk tall, so the peak is the bitmap
 * plus a few tens of megabytes rather than a second copy of everything.
 *
 * The server takes the chunks as repeated `image` parts and slices each one
 * further with its own gap-aware slicer, so nothing here needs to know where a
 * row ends — only that a row landing on a cut survives whole somewhere, which is
 * what the overlap is for.
 */

/** Above this, cut; below it, the upload is already comfortably small. */
const CHUNK_THRESHOLD_BYTES = 3 * 1024 * 1024

/**
 * A chunk is this many times the width tall — about six of the server's own
 * slices (it cuts at 1.2x width). Bigger means fewer, cheaper chunks; smaller
 * means a smaller canvas. Six keeps the canvas around 1080x7800 (~34MB) while
 * a 12-screen capture still fits in four or five parts.
 */
export const CHUNK_HEIGHT_RATIO = 7.2

/**
 * How much of the previous chunk each one repeats. Same value as the Go slicer's
 * `sliceOverlapRatio` and for the same reason: a fund row cut in half is skipped
 * by the model on both sides, so it has to appear whole in one of the two
 * neighbours. The server dedupes the rows that get read twice.
 */
export const CHUNK_OVERLAP_RATIO = 0.15

/** Matches `maxImportImages` on the server. */
export const MAX_CHUNKS = 12

/** Below this aspect ratio a capture is one screen, not a scrolling one. */
const LONG_IMAGE_ASPECT_RATIO = 2.0

const JPEG_QUALITY = 0.85

function encode(canvas: HTMLCanvasElement): Promise<Blob | null> {
  return new Promise((resolve) => canvas.toBlob(resolve, 'image/jpeg', JPEG_QUALITY))
}

/**
 * Returns the chunks to upload, in top-to-bottom order.
 *
 * Throws rather than returning what it managed to encode. A partial set uploads
 * three eighths of a holdings list and calls it a success — rows, names,
 * plausible totals, and nothing to say the rest is missing. The caller catches
 * this and falls back to the whole file, which is a worse upload but an honest
 * one.
 */
export async function sliceScreenshot(file: File): Promise<File[]> {
  if (file.size <= CHUNK_THRESHOLD_BYTES) return [file]

  const bitmap = await createImageBitmap(file)
  try {
    const { width, height } = bitmap
    if (width <= 0 || height <= 0) return [file]
    // One screen, however big the file is: cutting it would hand the model half
    // a row for no reason at all.
    if (height <= LONG_IMAGE_ASPECT_RATIO * width) {
      return [await encodeChunk(bitmap, canvasFor(width, height), 0, height, file, 1)]
    }

    let chunkHeight = Math.ceil(width * CHUNK_HEIGHT_RATIO)
    const overlapOf = (h: number) => Math.floor(h * CHUNK_OVERLAP_RATIO)
    // A capture taller than MAX_CHUNKS chunks gets coarser ones rather than a
    // truncated upload: how much of it is worth reading is the server's budget
    // to spend, not this function's to pre-empt.
    const stepFor = (h: number) => h - overlapOf(h)
    while (Math.ceil((height - chunkHeight) / stepFor(chunkHeight)) + 1 > MAX_CHUNKS) {
      chunkHeight = Math.ceil(chunkHeight * 1.5)
      if (chunkHeight >= height) {
        chunkHeight = height
        break
      }
    }

    const canvas = canvasFor(width, chunkHeight)
    const chunks: File[] = []
    for (let top = 0; top < height; ) {
      let bottom = top + chunkHeight
      if (bottom >= height) {
        // Anchor the last chunk to the bottom so it keeps a full height rather
        // than ending as a sliver the model reads two rows out of.
        bottom = height
        top = Math.max(0, height - chunkHeight)
      }
      chunks.push(await encodeChunk(bitmap, canvas, top, bottom - top, file, chunks.length + 1))
      if (bottom >= height) break
      top = bottom - overlapOf(chunkHeight)
    }
    return chunks.map((chunk, i) => renameChunk(chunk, file, i + 1))
  } finally {
    bitmap.close()
  }
}

function canvasFor(width: number, height: number): HTMLCanvasElement {
  const canvas = document.createElement('canvas')
  canvas.width = width
  canvas.height = height
  return canvas
}

async function encodeChunk(
  bitmap: ImageBitmap,
  canvas: HTMLCanvasElement,
  top: number,
  height: number,
  source: File,
  index: number,
): Promise<File> {
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('截图切分失败：无法创建画布')
  canvas.height = height
  // JPEG has no alpha; without the fill, transparency turns black.
  ctx.fillStyle = '#fff'
  ctx.fillRect(0, 0, canvas.width, height)
  ctx.drawImage(bitmap, 0, top, canvas.width, height, 0, 0, canvas.width, height)
  const blob = await encode(canvas)
  if (!blob) throw new Error('截图切分失败：这一段无法编码')
  return renameChunk(new File([blob], 'chunk.jpg', { type: 'image/jpeg' }), source, index)
}

function renameChunk(chunk: File, source: File, index: number): File {
  const stem = source.name.replace(/\.[^.]*$/, '') || 'screenshot'
  const name = `${stem}-${index}.jpg`
  if (chunk.name === name) return chunk
  return new File([chunk], name, { type: chunk.type })
}
