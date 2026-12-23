import { api } from "@/api/endpoints"
import type { ImageCacheStatusDTO, PatchSettingsBody, SettingsDTO } from "@/api/types"
import type { ComicReaderSettings } from "@/domain/comic/types"
import { applyComicSettings } from "@/services/adapters/web/web-comic-library-service"
import { applyPhotoSettings } from "@/services/adapters/web/web-photo-library-service"
import { useComicLibraryService } from "@/services/comic-library-service"
import { usePhotoLibraryService } from "@/services/photo-library-service"

const useWeb = import.meta.env.VITE_USE_WEB_API === "true"

function applySettings(settings: SettingsDTO) {
  applyComicSettings(settings)
  applyPhotoSettings(settings)
}

/** One settings PATCH updates both server defaults, including types added later. */
export function useImageSettingsService() {
  const comics = useComicLibraryService()
  const photos = usePhotoLibraryService()

  async function save(body: PatchSettingsBody) {
    if (useWeb) {
      applySettings(await api.patchSettings(body))
      return
    }
    if (body.autoComicLibraryWatch !== undefined) await comics.setAutoComicLibraryWatch(body.autoComicLibraryWatch)
    if (body.autoPhotoLibraryWatch !== undefined) await photos.setAutoPhotoLibraryWatch(body.autoPhotoLibraryWatch)
    if (body.comicReader) await comics.patchComicReader(body.comicReader)
    if (body.photoViewer) await photos.patchPhotoViewer(body.photoViewer)
    if (body.comicCache) await comics.patchComicCache(body.comicCache)
  }

  return {
    async refresh() {
      if (useWeb) applySettings(await api.getSettings())
      else await Promise.all([comics.refreshSettings(), photos.refreshSettings()])
    },
    setAutoWatch(enabled: boolean) {
      return save({ autoComicLibraryWatch: enabled, autoPhotoLibraryWatch: enabled })
    },
    // The API replaces whole reader objects. Merge each one independently to keep unrelated overrides.
    setReader(patch: Partial<ComicReaderSettings>) {
      return save({
        comicReader: { ...comics.comicReader.value, ...patch },
        photoViewer: { ...photos.photoViewer.value, ...patch },
      })
    },
    setDiskLimit(maxBytes: number) {
      return save({ comicCache: { maxBytes } })
    },
    async cacheStatus(cleanup = false): Promise<ImageCacheStatusDTO> {
      if (useWeb) return cleanup ? api.cleanupImageCache() : api.getImageCacheStatus()
      const disk = await (cleanup ? comics.cleanupComicCache() : comics.getComicCacheStatus())
      return { disk, memory: { usedBytes: 0, entryCount: 0, maxBytes: 32 * 1024 * 1024 } }
    },
  }
}
