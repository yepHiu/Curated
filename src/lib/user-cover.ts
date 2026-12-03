import { resolveApiBaseUrl } from "@/api/http-client"

/** 自由排版画布的逻辑像素。初始摆放只用它，用户随后可以自由移动。 */
export const USER_COVER_CANVAS_WIDTH = 1200
export const USER_COVER_CANVAS_HEIGHT = 900
export const USER_COVER_MAX_FRAMES = 8
const WALL_ASPECT = 2 / 3
const MIN_CROP_WIDTH = 32
const MIN_CROP_HEIGHT = 48

export interface NormCrop {
  x: number
  y: number
  width: number
  height: number
}

export interface UserCoverArrangementItem {
  frameId: string
  x: number
  y: number
  width: number
  height: number
  z: number
}

/** 计算图片内最大且居中的 2:3 取景，坐标相对整张图。 */
export function largestTwoByThreeCrop(imageWidth: number, imageHeight: number): NormCrop {
  const width = Math.max(1, imageWidth)
  const height = Math.max(1, imageHeight)
  const imageAspect = width / height
  const cropWidth = imageAspect > WALL_ASPECT ? height * WALL_ASPECT : width
  const cropHeight = imageAspect > WALL_ASPECT ? height : width / WALL_ASPECT
  return {
    x: (width - cropWidth) / 2 / width,
    y: (height - cropHeight) / 2 / height,
    width: cropWidth / width,
    height: cropHeight / height,
  }
}

/** 平移 2:3 取景框，并保持它留在图片内。 */
export function moveNormCrop(crop: NormCrop, dx: number, dy: number): NormCrop {
  return {
    ...crop,
    x: clamp(crop.x + dx, 0, 1 - crop.width),
    y: clamp(crop.y + dy, 0, 1 - crop.height),
  }
}

/** 从左上角固定，按像素 2:3 调整取景宽度。 */
export function resizeNormCrop(imageWidth: number, imageHeight: number, crop: NormCrop, nextWidth: number): NormCrop {
  const width = Math.max(1, imageWidth)
  const height = Math.max(1, imageHeight)
  const minNormWidth = Math.min(crop.width, MIN_CROP_WIDTH / width)
  let normWidth = clamp(nextWidth, minNormWidth, 1 - crop.x)
  let pixelWidth = normWidth * width
  let pixelHeight = pixelWidth / WALL_ASPECT
  let normHeight = pixelHeight / height
  const maxNormHeight = 1 - crop.y
  if (normHeight > maxNormHeight) {
    normHeight = maxNormHeight
    pixelHeight = normHeight * height
    pixelWidth = pixelHeight * WALL_ASPECT
    normWidth = pixelWidth / width
  }
  if (pixelWidth < MIN_CROP_WIDTH || pixelHeight < MIN_CROP_HEIGHT) {
    return crop
  }
  return { x: crop.x, y: crop.y, width: normWidth, height: normHeight }
}

/** 把选中的帧先铺开，避免全部叠在原点；这不是固定版式。 */
export function initialFrameArrangement(frames: readonly { id: string; aspect: number }[]): UserCoverArrangementItem[] {
  const count = frames.length
  if (count === 0) return []
  const columns = Math.ceil(Math.sqrt(count))
  const rows = Math.ceil(count / columns)
  const cellWidth = USER_COVER_CANVAS_WIDTH / columns
  const cellHeight = USER_COVER_CANVAS_HEIGHT / rows
  return frames.map((frame, index) => {
    const column = index % columns
    const row = Math.floor(index / columns)
    const aspect = frame.aspect > 0 ? frame.aspect : 16 / 9
    let itemWidth = Math.max(32, cellWidth - 32)
    let itemHeight = itemWidth / aspect
    if (itemHeight > cellHeight - 32) {
      itemHeight = Math.max(32, cellHeight - 32)
      itemWidth = itemHeight * aspect
    }
    return {
      frameId: frame.id,
      x: Math.round(column * cellWidth + (cellWidth - itemWidth) / 2),
      y: Math.round(row * cellHeight + (cellHeight - itemHeight) / 2),
      width: Math.round(itemWidth),
      height: Math.round(itemHeight),
      z: index + 1,
    }
  })
}

/** 把拖动增量限制在画布内，并保持帧的宽高比。 */
export function moveArrangementItem(item: UserCoverArrangementItem, dx: number, dy: number): UserCoverArrangementItem {
  return {
    ...item,
    x: clamp(Math.round(item.x + dx), 0, USER_COVER_CANVAS_WIDTH - item.width),
    y: clamp(Math.round(item.y + dy), 0, USER_COVER_CANVAS_HEIGHT - item.height),
  }
}

/** 缩放排版中的一帧，宽高比不变，且不超出画布。 */
export function resizeArrangementItem(item: UserCoverArrangementItem, nextWidth: number): UserCoverArrangementItem {
  const aspect = item.width / Math.max(1, item.height)
  let width = clamp(nextWidth, 32, USER_COVER_CANVAS_WIDTH - item.x)
  let height = width / aspect
  if (item.y + height > USER_COVER_CANVAS_HEIGHT) {
    height = USER_COVER_CANVAS_HEIGHT - item.y
    width = height * aspect
  }
  if (width < 32 || height < 32) return item
  return { ...item, width: Math.round(width), height: Math.round(height) }
}

/** 把服务端返回的封面预览路径解析成当前 API 源上的地址。 */
export function resolveUserCoverPreviewUrl(imagePath: string): string {
  if (/^(data:|blob:|https?:)/.test(imagePath)) return imagePath
  const base = new URL(resolveApiBaseUrl(import.meta.env), window.location.origin)
  const relative = imagePath.replace(/^\/api\/?/, "")
  const prefix = base.href.endsWith("/") ? base.href : `${base.href}/`
  return new URL(relative, prefix).href
}

/** 把数值收进闭区间。 */
function clamp(value: number, min: number, max: number): number {
  if (max < min) return min
  return Math.min(max, Math.max(min, value))
}
