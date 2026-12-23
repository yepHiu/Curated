import type {
  CreateMovieClipBody,
  NativePlaybackLaunchDTO,
  PlaybackDescriptorDTO,
  PlaybackSessionStatusDTO,
  PostCuratedFramesExportBody,
  TaskDTO,
} from "@/api/types"

export interface LibraryPlaybackContract {
  supportsSourceFrame: boolean
  cancelMovieClip(taskId: string): Promise<void>
  extractMovieFrame(movieId: string, positionSec: number, fileId?: string): Promise<Blob>
  createMovieClip(movieId: string, body: Omit<CreateMovieClipBody, "format"> & { format?: "gif" | "mp4" | "webm" }): Promise<TaskDTO>
  /**
   * Web：返回后端给出的播放描述（当前为 direct-play，后续可扩展 remux / transcode）。
   * Mock：返回 null。
   */
  getMoviePlayback(movieId: string, options?: { fileId?: string; startPositionSec?: number; signal?: AbortSignal }): Promise<PlaybackDescriptorDTO | null>
  /**
   * 尽力预取播放描述符（点击进入播放器时提前发起）。Web：短 TTL 一次性缓存，
   * 下一次 `getMoviePlayback` 直接消费；Mock：无操作。
   */
  prefetchMoviePlayback(movieId: string, startPositionSec?: number): (() => void) | void
  createPlaybackSession(
    movieId: string,
    mode: PlaybackDescriptorDTO["mode"],
    startPositionSec?: number,
    signal?: AbortSignal,
    fileId?: string,
  ): Promise<PlaybackDescriptorDTO | null>
  getPlaybackSession(sessionId: string): Promise<PlaybackSessionStatusDTO | null>
  launchNativePlayback(movieId: string, startPositionSec?: number, fileId?: string): Promise<NativePlaybackLaunchDTO | null>
  deletePlaybackSession(sessionId: string): Promise<void>
  /** Web：POST /curated-frames/export；Mock：不支持后端打包导出 */
  exportCuratedFrames(body: PostCuratedFramesExportBody): Promise<{ blob: Blob; filename: string }>
}
