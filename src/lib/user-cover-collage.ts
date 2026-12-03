import type { UserCoverArrangementItem } from './user-cover'

export interface CollageFrame {
  id: string
  aspect: number
}

export interface CollageLayout {
  canvasWidth: number
  canvasHeight: number
  items: UserCoverArrangementItem[]
}

const GUTTER = 6

// A set bit starts a new band. With at most eight frames, all 128 partitions fit locally.
function partitionFrames(frames: CollageFrame[], breaks: number): CollageFrame[][] {
  const bands: CollageFrame[][] = [[]]
  for (const [index, frame] of frames.entries()) {
    if (index > 0 && (breaks & (1 << (index - 1))) !== 0) bands.push([])
    bands[bands.length - 1].push(frame)
  }
  return bands
}

// In each band, wider photos get more width. Scale band heights together to fill the canvas.
// For columns, run the same calculation on the transposed canvas and transpose the result.
function fitBands(bands: CollageFrame[][], width: number, height: number, vertical: boolean) {
  const across = vertical ? height : width
  const down = vertical ? width : height
  const aspectAcross = (frame: CollageFrame) => Math.max(0.25, Math.min(4, vertical ? 1 / frame.aspect : frame.aspect))
  const bandHeights = bands.map(band => {
    const usableWidth = across - GUTTER * (band.length - 1)
    return usableWidth / band.reduce((sum, frame) => sum + aspectAcross(frame), 0)
  })
  const scale = (down - GUTTER * (bands.length - 1)) / bandHeights.reduce((a, b) => a + b, 0)
  const items: UserCoverArrangementItem[] = []
  let top = 0
  for (const [row, band] of bands.entries()) {
    const bottom = top + bandHeights[row] * scale
    let left = 0
    for (const frame of band) {
      const right = left + bandHeights[row] * aspectAcross(frame)
      const x = Math.round(vertical ? top : left)
      const y = Math.round(vertical ? left : top)
      items.push({
        frameId: frame.id, x, y,
        width: Math.round(vertical ? bottom : right) - x,
        height: Math.round(vertical ? right : bottom) - y,
        z: items.length + 1,
      })
      left = right + GUTTER
    }
    top = bottom + GUTTER
  }
  return items
}

export function recommendCollages(frames: CollageFrame[], width: number, height: number): CollageLayout[] {
  if (frames.length < 2 || frames.length > 8) return []
  const candidates = new Map<string, { layout: CollageLayout; cost: number }>()
  const aspects = new Map(frames.map(frame => [frame.id, frame.aspect]))
  for (const vertical of [false, true]) {
    const ordered = [...frames].sort((a, b) => vertical ? b.aspect - a.aspect : a.aspect - b.aspect)
    for (const order of [frames, ordered]) {
      for (let breaks = 0; breaks < 2 ** (frames.length - 1); breaks++) {
        const items = fitBands(partitionFrames(order, breaks), width, height, vertical)
        if (items.some(item => Math.min(item.width, item.height) < 16)) continue
        let cost = 0
        for (const tile of items) {
          const ratio = (tile.width / tile.height) / aspects.get(tile.frameId)!
          const visible = Math.min(ratio, 1 / ratio)
          const areaShare = tile.width * tile.height / (width * height)
          // Favor visible source area, with a smaller penalty for tiny tiles.
          cost += (1 - visible) ** 2 + 0.18 * Math.abs(Math.log(areaShare * frames.length))
        }
        const signature = items.map(tile => `${tile.x},${tile.y},${tile.width},${tile.height}`).join('|')
        const previous = candidates.get(signature)
        if (!previous || cost < previous.cost) {
          candidates.set(signature, { layout: { canvasWidth: width, canvasHeight: height, items }, cost })
        }
      }
    }
  }
  return [...candidates.values()].sort((a, b) => a.cost - b.cost).slice(0, 3).map(candidate => candidate.layout)
}
