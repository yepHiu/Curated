import { ref } from "vue"
import { localLibraryService } from "./adapters/web/web-local-library-service"

export type { LocalLibrary, LocalLibraryInput, LocalSourceCategory, LocalMovie, LocalSeries, LocalView } from "./adapters/web/web-local-library-service"

// Notify mounted navigation without keeping private names or roots globally.
export const localLibraryRevision = ref(0)
export const useLocalLibraryService = () => localLibraryService
