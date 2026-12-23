import type { TopicLibraryService } from "./topic-service"
import type { WishlistServiceContract } from "./wishlist-service"
import type { LibraryActorsContract } from "./library/actors-contract"
import type { LibraryInsightsContract } from "./library/insights-contract"
import type { LibraryMaintenanceContract } from "./library/maintenance-contract"
import type { LibraryMoviesContract } from "./library/movies-contract"
import type { LibraryPathsImportContract } from "./library/paths-import-contract"
import type { LibraryPlaybackContract } from "./library/playback-contract"
import type { LibrarySettingsContract } from "./library/settings-contract"

export type {
  LibraryActorsContract,
  LibraryInsightsContract,
  LibraryMaintenanceContract,
  LibraryMoviesContract,
  LibraryPathsImportContract,
  LibraryPlaybackContract,
  LibrarySettingsContract,
}
export type { ResumableMovieImportSession } from "./library/paths-import-contract"

export interface LibraryService
  extends TopicLibraryService,
    LibraryMoviesContract,
    LibrarySettingsContract,
    LibraryPathsImportContract,
    LibraryPlaybackContract,
    LibraryActorsContract,
    LibraryMaintenanceContract,
    LibraryInsightsContract {
  wishlist: WishlistServiceContract
}
