/** Sample both edges at the same display height, retaining the adjacent columns for contrast. */
const HEIGHT = 420
const BAND = 12
const STRIDE = BAND * 2 * 4
const SEGMENTS = 12
const ROWS = HEIGHT / SEGMENTS
export type PhotoEdges = Uint8ClampedArray

export function readPhotoEdges(image: HTMLImageElement): PhotoEdges | undefined {
  const { naturalWidth: width, naturalHeight: height } = image
  if (width < 32 || height < 100) return
  const sourceWidth = Math.min(width / 2, Math.max(2, Math.round(BAND * height / HEIGHT)))
  const canvas = document.createElement('canvas')
  canvas.width = 2 * BAND
  canvas.height = HEIGHT
  try {
    const ctx = canvas.getContext('2d', { willReadFrequently: true })
    if (!ctx) return
    ctx.drawImage(image, 0, 0, sourceWidth, height, 0, 0, BAND, HEIGHT)
    ctx.drawImage(image, width - sourceWidth, 0, sourceWidth, height, BAND, 0, BAND, HEIGHT)
    return ctx.getImageData(0, 0, canvas.width, HEIGHT).data
  } catch {
    // Cross-origin images and unavailable canvas buffers still support manual stitching.
    return
  }
}

/** Compare the seam against each page's own contrast. Flat borders supply no evidence. */
function measure(left: PhotoEdges, right: PhotoEdges, step: number, offset = 0) {
  let error = 0, active = 0, matches = 0, textured = 0
  let totalXX = 0, totalYY = 0, totalXY = 0
  let first = -1, span = 0
  for (let start = 0; start < HEIGHT; start += ROWS) {
    let cross = 0, inside = 0, variation = 0, samples = 0
    let xx = 0, yy = 0, xy = 0
    for (let row = start + step; row < start + ROWS; row++) {
      if (row + offset < step || row + offset >= HEIGHT) continue
      const a = (row + 1) * STRIDE - 4
      const b = (row + offset) * STRIDE
      let x = 0, y = 0
      for (let c = 0; c < 3; c++) {
        const dx = left[a + c]! - left[a + c - step * STRIDE]!
        const dy = right[b + c]! - right[b + c - step * STRIDE]!
        cross += Math.abs(left[a + c]! - right[b + c]!)
        inside += Math.abs(left[a + c]! - left[a + c - 4]!) + Math.abs(right[b + c]! - right[b + c + 4]!)
        variation += Math.abs(dx) + Math.abs(dy)
        x += dx
        y += dy
      }
      xx += x * x
      yy += y * y
      xy += x * y
      samples++
    }
    const delta = (cross - inside / 2) / (samples * 3)
    error += delta
    totalXX += xx
    totalYY += yy
    totalXY += xy
    if (variation > 600 && delta < 6) textured++
    // A segment must have RMS brightness change > 2 on both sides (RGB sum > 6).
    if (Math.min(xx, yy) <= samples * 36) continue
    active++
    if (xy > 0.6 * Math.sqrt(xx * yy) && delta < 8) {
      matches++
      if (first < 0) first = start
      span = start - first
    }
  }
  return { error: error / SEGMENTS, active, matches, span, textured,
    correlation: totalXY / Math.sqrt(totalXX * totalYY + 1) }
}

type Evidence = ReturnType<typeof measure>
function continuous(a: Evidence, reverse: Evidence) {
  return a.error < 6 && reverse.error - a.error > 5 && a.correlation > 0.55 &&
    a.matches >= 2 && a.span >= 2 * ROWS && a.matches >= 0.4 * a.active
}

function aligned(left: PhotoEdges, right: PhotoEdges) {
  let best = measure(left, right, 1)
  for (let dy = -3; dy <= 3; dy++) {
    if (!dy) continue
    const candidate = measure(left, right, 1, dy)
    if (candidate.error < best.error) best = candidate
  }
  return best
}

/** Positive means first page on the left, negative means second on the left. Zero abstains. */
export function photoStitchOrder(a: PhotoEdges, b: PhotoEdges): -1 | 0 | 1 {
  for (const step of [3, 10]) {
    const forward = measure(a, b, step)
    const reverse = measure(b, a, step)
    if (continuous(forward, reverse)) return 1
    if (continuous(reverse, forward)) return -1
    if (Math.min(forward.error, reverse.error) >= 7) break
  }
  const forward = aligned(a, b)
  const reverse = aligned(b, a)
  if (forward.textured >= 5 && forward.error < 5 && reverse.error - forward.error > 6) return 1
  if (reverse.textured >= 5 && reverse.error < 5 && forward.error - reverse.error > 6) return -1
  return 0
}
