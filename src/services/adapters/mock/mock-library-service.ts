import { watch } from "vue"
import { curatedFramesRevision } from "@/lib/curated-frames/revision"
import type { LibraryService } from "@/services/contracts/library-service"
import { createMockTopicServices } from "./mock-topic-service"
import { mockWishlistService } from "./mock-wishlist-service"
import { createMockLibraryActors } from "./library/mock-library-actors"
import { createMockLibraryInsights } from "./library/mock-library-insights"
import { createMockLibraryMaintenance } from "./library/mock-library-maintenance"
import { createMockLibraryMovies } from "./library/mock-library-movies"
import { createMockLibraryPathsImport } from "./library/mock-library-paths-import"
import { createMockLibraryPlayback } from "./library/mock-library-playback"
import { createMockLibrarySettings } from "./library/mock-library-settings"
import { createMockLibraryState } from "./library/mock-library-state"

const state = createMockLibraryState()
const moviesDomain = createMockLibraryMovies(state)
const settingsDomain = createMockLibrarySettings()
const pathsImportDomain = createMockLibraryPathsImport(state)
const playbackDomain = createMockLibraryPlayback()
const actorsDomain = createMockLibraryActors(state)
const maintenanceDomain = createMockLibraryMaintenance()
const insightsDomain = createMockLibraryInsights(state)

watch(curatedFramesRevision, () => {
  void moviesDomain.refreshCuratedFramesCountMock()
})
void moviesDomain.refreshCuratedFramesCountMock()

/** 为写真详情匹配唯一的主名或合并别名，不根据局部字串选择演员。 */
export function matchMockPhotoActors(names: string[]): Record<string, string> {
  return actorsDomain.matchMockPhotoActors(names)
}

export const mockTopicServices = createMockTopicServices(
  () => { /* 延迟访问已初始化的 Mock 资料库。 */ return moviesDomain.contract.movies.value },
  (id, tags) => { /* 模拟整理仅走用户标签字段。 */ return moviesDomain.contract.patchMovie(id, { userTags: tags }) },
  (id, patch) => moviesDomain.contract.patchMovie(id, patch),
)

export const mockLibraryService: LibraryService = {
  ...mockTopicServices,
  wishlist: mockWishlistService,
  ...moviesDomain.contract,
  ...settingsDomain,
  ...pathsImportDomain,
  ...playbackDomain,
  ...actorsDomain.contract,
  ...maintenanceDomain,
  ...insightsDomain,
}
