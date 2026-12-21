import type { BookMetadata } from "@/api/types"

export type PhotoViewerMode = "page" | "scroll"
export type PhotoFitMode = "contain" | "width"
export type PhotoViewingDirection = "ltr" | "rtl"

export interface PhotoPage {
  photoId: string
  index: number
  entryPath: string
  fileName: string
  imageExt?: string
  width?: number
  height?: number
  imageUrl?: string
  thumbUrl?: string
}

export interface PhotoBook {
  /** 已确认的模特原名到唯一演员主名的只读匹配，仅详情返回。 */
  modelActorMatches?: Record<string, string>
  originalTitle?: string
  metadata?: BookMetadata
  id: string
  title: string
  tags: string[]
  rating: number | null
  isFavorite: boolean
  pageCount: number
  currentPageIndex: number
  coverUrl?: string
  sourceFileName: string
  location: string
  addedAt: string
  updatedAt: string
  lastViewedAt?: string
  completedAt?: string
  pages?: PhotoPage[]
}

export interface PhotoListParams {
  q?: string
  limit?: number
  offset?: number
}

export interface PhotoLibrarySetting {
  id: string
  path: string
  title: string
  firstLibraryScanPending?: boolean
}

export interface PhotoViewerSettings {
  mode: PhotoViewerMode
  fit: PhotoFitMode
  direction: PhotoViewingDirection
}

export interface PhotoCacheSettings {
  maxBytes: number
}

/** 写真本地评分与展示标题补丁；`rating: null` 表示清除为未评。 */
export interface PhotoPatch {
  title?: string
  favorite?: boolean
  rating?: number | null
}
