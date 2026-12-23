import type {
  NativePlaybackLaunchDTO,
  PlaybackDescriptorDTO,
  PlaybackSessionStatusDTO,
} from "@/api/types"
import { api } from "@/api/endpoints"
import { moviePlaybackAbsoluteUrl } from "@/api/playback-url"
import { clientVideoCodecsQueryParam, resolvePlaybackCapabilities } from "@/lib/playback-capabilities"
import type { LibraryPlaybackContract } from "@/services/contracts/library/playback-contract"

type MoviePlaybackPrefetch = {
  promise: Promise<PlaybackDescriptorDTO>
  createdAt: number
  controller: AbortController
  timer?: ReturnType<typeof setTimeout>
}

const MOVIE_PLAYBACK_PREFETCH_TTL_MS = 10_000

/**
 * Browser-reported decodable mp4-family codecs for the descriptor request, so
 * the backend can route HEVC/AV1 sources this browser cannot decode to HLS
 * instead of failing with a decode error. Null omits the parameter entirely.
 */
function clientVideoCodecsParam(): string | null {
  return clientVideoCodecsQueryParam(resolvePlaybackCapabilities())
}

function playbackPrefetchKey(movieId: string, startPositionSec?: number): string {
  return JSON.stringify([movieId, startPositionSec ?? null, clientVideoCodecsParam()])
}

export function createWebLibraryPlayback(): LibraryPlaybackContract {
  const moviePlaybackPrefetches = new Map<string, MoviePlaybackPrefetch>()

  function disposePlaybackPrefetch(key: string, entry: MoviePlaybackPrefetch): void {
    if (moviePlaybackPrefetches.get(key) !== entry) return
    moviePlaybackPrefetches.delete(key)
    clearTimeout(entry.timer)
    entry.controller.abort()
    void entry.promise.then((dto) => {
      if (dto.sessionId) return api.deletePlaybackSession(dto.sessionId)
    }).catch(() => {})
  }

  /**
   * Start a playback descriptor request ahead of the player page mounting. For
   * HLS-eligible movies the GET also boots the server-side session, so the route
   * transition overlaps ffmpeg startup instead of serializing behind it. Entries
   * are consume-once and short-lived; failed requests are dropped immediately.
   * 预热默认文件描述，回退 URL 保留服务端实际文件。
   */
  function prefetchMoviePlaybackRequest(movieId: string, startPositionSec?: number): () => void {
    const key = playbackPrefetchKey(movieId, startPositionSec)
    const existing = moviePlaybackPrefetches.get(key)
    if (existing) return () => disposePlaybackPrefetch(key, existing)
    const controller = new AbortController()
    let promise: Promise<PlaybackDescriptorDTO>
    try {
      promise = api
        .getMoviePlayback(movieId, { clientVideoCodecs: clientVideoCodecsParam(), startPositionSec, signal: controller.signal })
        .then(/* 适配文件身份及当前浏览类别的共享资料。 */ (dto) => {
          if (!dto.url) {
            dto.url = moviePlaybackAbsoluteUrl(movieId, dto.fileId)
          }
          return dto
        })
    } catch {
      return () => {}
    }
    const entry: MoviePlaybackPrefetch = { promise, createdAt: Number.POSITIVE_INFINITY, controller }
    moviePlaybackPrefetches.set(key, entry)
    void promise.then(() => {
      if (moviePlaybackPrefetches.get(key) !== entry) return
      entry.createdAt = Date.now()
      entry.timer = setTimeout(() => disposePlaybackPrefetch(key, entry), MOVIE_PLAYBACK_PREFETCH_TTL_MS)
    }).catch(() => {})
    void promise.catch(() => {
      if (moviePlaybackPrefetches.get(key) === entry) {
        moviePlaybackPrefetches.delete(key)
      }
    })
    return () => disposePlaybackPrefetch(key, entry)
  }

  function takeFreshMoviePlaybackPrefetch(
    movieId: string,
    startPositionSec?: number,
    signal?: AbortSignal,
  ): Promise<PlaybackDescriptorDTO> | null {
    const key = playbackPrefetchKey(movieId, startPositionSec)
    const entry = moviePlaybackPrefetches.get(key)
    if (!entry) return null
    if (Date.now() - entry.createdAt >= MOVIE_PLAYBACK_PREFETCH_TTL_MS) {
      disposePlaybackPrefetch(key, entry)
      return null
    }
    moviePlaybackPrefetches.delete(key)
    clearTimeout(entry.timer)
    const abort = () => entry.controller.abort()
    if (signal?.aborted) abort()
    signal?.addEventListener("abort", abort, { once: true })
    return entry.promise.then((dto) => {
      if (entry.controller.signal.aborted) {
        if (dto.sessionId) void api.deletePlaybackSession(dto.sessionId).catch(() => {})
        throw new DOMException("Playback cancelled", "AbortError")
      }
      return dto
    }).finally(() => signal?.removeEventListener("abort", abort))
  }

  return {
    supportsSourceFrame: true,

    async createMovieClip(movieId, body) {
      return await api.createMovieClip(movieId, { ...body, format: body.format ?? "gif" })
    },

    async cancelMovieClip(taskId) {
      await api.cancelMovieClip(taskId)
    },

    /** 从所选文件的片内时间提取源帧。 */
    async extractMovieFrame(movieId, positionSec, fileId) {
      return api.extractMovieFrame(movieId, positionSec, fileId)
    },

    /** 请求所选文件的播放描述，允许带续播目标和取消信号。 */
    async getMoviePlayback(
      movieId: string,
      options?: { fileId?: string; startPositionSec?: number; signal?: AbortSignal },
    ): Promise<PlaybackDescriptorDTO | null> {
      const id = movieId.trim()
      if (!id) {
        return null
      }
      const prefetched = options?.fileId
        ? undefined
        : takeFreshMoviePlaybackPrefetch(id, options?.startPositionSec, options?.signal)
      if (prefetched) {
        return await prefetched
      }
      const dto = await api.getMoviePlayback(id, { clientVideoCodecs: clientVideoCodecsParam(), ...options })
      if (options?.signal?.aborted) {
        if (dto.sessionId) void api.deletePlaybackSession(dto.sessionId).catch(() => {})
        throw new DOMException("Playback cancelled", "AbortError")
      }
      if (!dto.url) {
        dto.url = moviePlaybackAbsoluteUrl(id, dto.fileId ?? options?.fileId)
      }
      return dto
    },

    prefetchMoviePlayback(movieId: string, startPositionSec?: number) {
      const id = movieId.trim()
      if (!id) return
      return prefetchMoviePlaybackRequest(id, startPositionSec)
    },

    /** 为所选文件创建独立播放会话，保留请求取消语义。 */
    async createPlaybackSession(
      movieId: string,
      mode: PlaybackDescriptorDTO["mode"],
      startPositionSec?: number,
      signal?: AbortSignal,
      fileId?: string,
    ): Promise<PlaybackDescriptorDTO | null> {
      const id = movieId.trim()
      if (!id) {
        return null
      }
      const dto = await api.createPlaybackSession(id, {
        mode,
        fileId,
        startPositionSec,
      }, signal)
      if (signal?.aborted) {
        if (dto.sessionId) void api.deletePlaybackSession(dto.sessionId).catch(() => {})
        throw new DOMException("Playback cancelled", "AbortError")
      }
      if (!dto.url) {
        dto.url = moviePlaybackAbsoluteUrl(id, dto.fileId ?? fileId)
      }
      return dto
    },

    async getPlaybackSession(sessionId: string): Promise<PlaybackSessionStatusDTO | null> {
      const id = sessionId.trim()
      if (!id) {
        return null
      }
      try {
        return await api.getPlaybackSession(id)
      } catch {
        return null
      }
    },

    /** 将当前文件和时间交给服务端原生播放器。 */
    async launchNativePlayback(
      movieId: string,
      startPositionSec?: number,
      fileId?: string,
    ): Promise<NativePlaybackLaunchDTO | null> {
      const id = movieId.trim()
      if (!id) {
        return null
      }
      return await api.launchNativePlayback(id, startPositionSec, fileId)
    },

    async deletePlaybackSession(sessionId: string) {
      const id = sessionId.trim()
      if (!id) {
        return
      }
      await api.deletePlaybackSession(id)
    },

    async exportCuratedFrames(body) {
      return await api.postCuratedFramesExport(body)
    },
  }
}
