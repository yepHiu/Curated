import type { LocalLibraryInput } from "@/services/local-library-service"

export const mediaTypeLabels = {
  video: "settings.navLibrary",
  anime: "settings.navAnime",
  series: "settings.navSeries",
  comic: "settings.navComics",
  photo: "settings.navPhotos",
} as const
export type DirectoryMediaType = keyof typeof mediaTypeLabels
export type ScanPolicy = Pick<LocalLibraryInput, "profile" | "autoScan" | "readNfo" | "readSidecars" | "allowWikidata">
export type DirectoryOptions = { mediaType: DirectoryMediaType, policy?: ScanPolicy }

export function defaultScanPolicy(): ScanPolicy {
  return { profile: "filename", autoScan: false, readNfo: false, readSidecars: false, allowWikidata: false }
}
