/**
 * Shrinks a screenshot before upload, the way every mainstream app does.
 *
 * The server refuses images over 8MB, and a modern phone's PNG screenshot can
 * blow straight past that — the user can neither shrink their screen nor pick a
 * smaller format. Re-encoding as JPEG keeps every pixel (text must stay legible
 * for OCR) and typically lands under a megabyte.
 *
 * Anything that goes wrong — a format createImageBitmap refuses, a canvas the
 * WebView caps, a re-encode that comes out bigger — falls back to the original
 * file: this is an optimisation, never a gate.
 */

/** Above this, re-encode; below it, the upload is already comfortably small. */
const REENCODE_THRESHOLD_BYTES = 3 * 1024 * 1024

const JPEG_QUALITY = 0.85

export async function compressScreenshot(file: File): Promise<File> {
  if (file.size <= REENCODE_THRESHOLD_BYTES) return file
  try {
    const bitmap = await createImageBitmap(file)
    try {
      const canvas = document.createElement('canvas')
      canvas.width = bitmap.width
      canvas.height = bitmap.height
      const ctx = canvas.getContext('2d')
      if (!ctx) return file
      // JPEG has no alpha; without the fill, transparency turns black.
      ctx.fillStyle = '#fff'
      ctx.fillRect(0, 0, canvas.width, canvas.height)
      ctx.drawImage(bitmap, 0, 0)
      const blob = await new Promise<Blob | null>((resolve) =>
        canvas.toBlob(resolve, 'image/jpeg', JPEG_QUALITY),
      )
      if (!blob || blob.size >= file.size) return file
      return new File([blob], file.name.replace(/\.[^.]*$/, '') + '.jpg', { type: 'image/jpeg' })
    } finally {
      bitmap.close()
    }
  } catch {
    return file
  }
}
