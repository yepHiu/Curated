/** 同一番号下独立寻址的文件，按数字分片顺序返回。 */
export interface MovieFile {
  ltxAuto?: boolean
  ltxManual?: boolean
  id: string
  partIndex: number
  fileName: string
  location: string
  status?: "present" | "vanished"
  vanishedAt?: string
  vanishedReason?: string
  fileSize?: number
  durationSec?: number
  resolution?: string
}

export interface Movie {
 /** 列表含文件数；详情含完整文件列表。 */
 hasLtx?: boolean
 fileCount?: number
 files?: MovieFile[]
 /** 截图任务的不可变来源快照，不持久化为作品字段。 */
 playbackFileId?: string
  id: string
  title: string
  code: string
  studio: string
  actors: string[]
  /** 元数据/刮削标签 */
  tags: string[]
  /** 用户本地标签 */
  userTags: string[]
  runtimeMinutes: number
  /** 列表/展示用有效评分（用户分优先，否则站点评分） */
  rating: number
  /** 详情来自 API；列表项可能未带 */
  metadataRating?: number
  /** 用户评分；undefined 表示未加载或未设置，null 表示已清除覆盖 */
  userRating?: number | null
  summary: string
  isFavorite: boolean
  addedAt: string
  location: string
  resolution: string
  year: number
  /** 发行日 YYYY-MM-DD（来自元数据 / API） */
  releaseDate?: string
  tone: string
  coverClass: string
  /** 远程海报 URL（刮削元数据） */
  coverUrl?: string
  /** 远程缩略图 URL，列表卡片优先展示 */
  thumbUrl?: string
  /** 详情页样本图 / 预览图 */
  previewImages?: string[]
  previewVideoUrl?: string
  /** 演员名 -> 头像 URL（Web API 详情；刮削演员资料后才有） */
  actorAvatarUrls?: Record<string, string>
  /** 当前元数据来自哪个刮削源；未刮削时省略 */
  metadataProvider?: string
  /** 导演 */
  director?: string
  /** 每个刮削字段的来源、保护、清空状态与修订号（REQ-0071） */
  fieldProvenance?: import("@/api/types").MovieFieldProvenanceDTO[]
  /** 用户设置的封面；详情图和墙卡都改走这张图 */
  userCover?: {
    sourceKind: "single_frame" | "composition"
    updatedAt: string
  }
  /** 在回收站时为 RFC3339；正常库中省略 */
  trashedAt?: string
  /**
   * Mock：首次用户编辑展示字段前快照，用于 PATCH 清除覆盖时恢复底稿（Web API 由 SQLite 底列承担）。
   */
  displayScrapeFallback?: {
    title: string
    studio: string
    summary: string
    releaseDate?: string
    runtimeMinutes: number
    year: number
  }
}

/** 回收站操作使用回收时间校验批次，避免误处理已恢复再回收的文件。 */
export interface TrashedMovieFile extends MovieFile {
  movieId: string
  code: string
  trashedAt: string
  movieTrashed: boolean
  purgePending: boolean
}

export type MovieFileChange =
  | { action: "trash"; movieId: string; fileId: string }
  | { action: "restore" | "purge"; movieId: string; fileId: string; trashedAt: string }
