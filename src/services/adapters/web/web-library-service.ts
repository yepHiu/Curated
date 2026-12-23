import { watch } from "vue"
import type { Movie } from "@/domain/movie/types"
import { curatedFramesRevision } from "@/lib/curated-frames/revision"
import type { LibraryService } from "@/services/contracts/library-service"
import { webTopicLibrary } from "./web-topic-service"
import { webWishlistService } from "./web-wishlist-service"
import { createWebLibraryActors } from "./library/web-library-actors"
import { createWebLibraryInsights } from "./library/web-library-insights"
import { createWebLibraryMaintenance } from "./library/web-library-maintenance"
import { createWebLibraryMovies } from "./library/web-library-movies"
import { createWebLibraryPathsImport } from "./library/web-library-paths-import"
import { createWebLibraryPlayback } from "./library/web-library-playback"
import { createWebLibrarySettings } from "./library/web-library-settings"
import { createWebLibraryState, isTrashHashRoute } from "./library/web-library-state"

const state = createWebLibraryState()
const moviesDomain = createWebLibraryMovies(state)
let refreshLibraryPathsFromApi = async () => {}
const pathsImportDomain = createWebLibraryPathsImport(state, {
  refreshLibraryPathsFromApi: () => refreshLibraryPathsFromApi(),
  reloadMoviesFromApiImmediate: moviesDomain.reloadMoviesFromApiImmediate,
})
const settingsDomain = createWebLibrarySettings(state, {
  refreshLibraryPathStorageStatusesFromApi: pathsImportDomain.refreshLibraryPathStorageStatusesFromApi,
  refreshCuratedFramesCountFromApi: moviesDomain.refreshCuratedFramesCountFromApi,
})
refreshLibraryPathsFromApi = settingsDomain.refreshLibraryPathsFromApi
const playbackDomain = createWebLibraryPlayback()
const actorsDomain = createWebLibraryActors({
  reloadMoviesFromApiImmediate: moviesDomain.reloadMoviesFromApiImmediate,
})
const maintenanceDomain = createWebLibraryMaintenance()
const insightsDomain = createWebLibraryInsights()

watch(curatedFramesRevision, () => {
  void moviesDomain.refreshCuratedFramesCountFromApi()
})

export async function loadMovieDetail(movieId: string): Promise<Movie | undefined> {
  return moviesDomain.loadMovieDetail(movieId)
}

/**
 * Explicitly starts the selected Web adapter. Importing this module must stay
 * network-side-effect free so the Mock adapter can be bundled without probing
 * a backend that is not part of the active runtime.
 */
export function startWebLibraryService(): Promise<void> {
  return moviesDomain.ensureLoaded({ includeTrash: isTrashHashRoute() })
}

/** 适配共享资料库 API，统一缓存作品与文件详情。 */
export const webLibraryService: LibraryService = {
  ...webTopicLibrary,
  wishlist: webWishlistService,
  ...moviesDomain.contract,
  ...settingsDomain.contract,
  ...pathsImportDomain.contract,
  ...playbackDomain,
  ...actorsDomain,
  ...maintenanceDomain,
  ...insightsDomain,
}
