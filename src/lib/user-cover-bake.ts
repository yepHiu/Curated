import type { NormCrop, UserCoverArrangementItem } from "@/lib/user-cover"

/** 在浏览器画布上把多张帧烘成一张 JPEG。没有画布时明确失败。 */
export async function bakeFrameBlobs(input: {
  canvasWidth: number
  canvasHeight: number
  centerCrop?: boolean
  items: readonly UserCoverArrangementItem[]
  blobFor: (frameId: string) => Promise<Blob | undefined>
}): Promise<string> {
  const canvas = createCanvas(input.canvasWidth, input.canvasHeight)
  const context = canvas.getContext("2d")
  if (!context) throw new Error("canvas unavailable")
  context.fillStyle = "#141826"
  context.fillRect(0, 0, input.canvasWidth, input.canvasHeight)
  const ordered = [...input.items].sort((left, right) => left.z - right.z)
  for (const item of ordered) {
    const blob = await input.blobFor(item.frameId)
    if (!blob) throw new Error("frame missing")
    const image = await loadBlobImage(blob)
    if (input.centerCrop) {
      const scale = Math.max(item.width / image.naturalWidth, item.height / image.naturalHeight)
      const w = item.width / scale
      const h = item.height / scale
      context.drawImage(image, (image.naturalWidth - w) / 2, (image.naturalHeight - h) / 2, w, h, item.x, item.y, item.width, item.height)
    } else {
      context.drawImage(image, item.x, item.y, item.width, item.height)
    }
  }
  return canvas.toDataURL("image/jpeg", 0.9)
}

/** 按归一化取景把原图裁成 JPEG，供 Mock 墙卡使用。 */
export async function cropBlobToDataUrl(blob: Blob, crop: NormCrop): Promise<string> {
  const image = await loadBlobImage(blob)
  const sourceX = Math.round(crop.x * image.naturalWidth)
  const sourceY = Math.round(crop.y * image.naturalHeight)
  const sourceWidth = Math.max(1, Math.round(crop.width * image.naturalWidth))
  const sourceHeight = Math.max(1, Math.round(crop.height * image.naturalHeight))
  const canvas = createCanvas(sourceWidth, sourceHeight)
  const context = canvas.getContext("2d")
  if (!context) throw new Error("canvas unavailable")
  context.drawImage(image, sourceX, sourceY, sourceWidth, sourceHeight, 0, 0, sourceWidth, sourceHeight)
  return canvas.toDataURL("image/jpeg", 0.9)
}

/** 创建指定像素的画布。 */
function createCanvas(width: number, height: number): HTMLCanvasElement {
  if (typeof document === "undefined") throw new Error("canvas unavailable")
  const canvas = document.createElement("canvas")
  canvas.width = width
  canvas.height = height
  return canvas
}

/** 把图片字节解码成可绘制的元素。 */
function loadBlobImage(blob: Blob): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(blob)
    const image = new Image()
    // 解码完成后交还给画布，并释放临时对象地址。
    image.onload = () => {
      URL.revokeObjectURL(url)
      resolve(image)
    }
    // 解码失败时同样释放地址，避免 Mock 封面流程泄漏。
    image.onerror = () => {
      URL.revokeObjectURL(url)
      reject(new Error("image decode failed"))
    }
    image.src = url
  })
}
