import type { PhotoBook } from "@/domain/photo/types"
import { clampComicPageIndex } from "./comic-reader-controls"

// 写真接口只读进度。仅在本次应用会话内覆盖显示位置，避免污染服务缓存或跨设备写回。
const positions = new Map<string, number>()

function positionKey(photo: PhotoBook) {
  return JSON.stringify([photo.id, photo.addedAt, photo.sourceFileName])
}

export function rememberPhotoPosition(photo: PhotoBook, index: number) {
  if (photo.pageCount) positions.set(positionKey(photo), clampComicPageIndex(index, photo.pageCount))
}

export function withPhotoPosition(photo: PhotoBook): PhotoBook {
  const index = positions.get(positionKey(photo)) ?? photo.currentPageIndex
  const currentPageIndex = clampComicPageIndex(index, photo.pageCount)
  return currentPageIndex === photo.currentPageIndex ? photo : { ...photo, currentPageIndex }
}
