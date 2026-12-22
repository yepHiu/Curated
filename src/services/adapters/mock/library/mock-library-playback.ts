import type { LibraryPlaybackContract } from "@/services/contracts/library/playback-contract"
import { mockHttpError } from "./mock-library-seeds"

export function createMockLibraryPlayback(): LibraryPlaybackContract {
  return {
    supportsSourceFrame: false,

    async createMovieClip(): Promise<never> {
      throw new Error("GIF clip export requires Web API mode")
    },

    async cancelMovieClip(): Promise<void> {
      /* Mock does not generate clips. */
    },

    async extractMovieFrame(): Promise<Blob> {
      throw new Error("Source frame extraction requires Web API")
    },

    async getMoviePlayback() {
      return null
    },

    prefetchMoviePlayback() {
      // Mock: descriptors resolve locally; nothing to prefetch.
    },

    async createPlaybackSession() {
      return null
    },

    async getPlaybackSession() {
      return null
    },

    async launchNativePlayback() {
      return null
    },

    async deletePlaybackSession() {
      // Mock: no playback sessions to release.
    },

    async exportCuratedFrames(): Promise<{ blob: Blob; filename: string }> {
      throw mockHttpError(501, "MOCK_CURATED_EXPORT_NOT_SUPPORTED")
    },
  }
}
