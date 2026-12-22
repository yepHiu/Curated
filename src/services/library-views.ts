import type { DirectoryMediaType } from "@/lib/media-directories"
import { computed, shallowRef } from "vue"
import { httpClient } from "@/api/http-client"

export interface ViewSource {
  key: string
  title: string
  path: string
  owner?: string
  mediaType?: DirectoryMediaType
}
export interface LibraryView {
  id: string
  name: string
  sources: string[]
}
export interface LibraryViewCatalog {
  items: LibraryView[]
  paths: ViewSource[]
}

const base = "/library-views"
export const libraryViews = {
  list: () => httpClient.get<LibraryViewCatalog>(base),
  save: (id: string, body: Omit<LibraryView, "id">) => id
    ? httpClient.put<{ id: string }>(base + "/" + encodeURIComponent(id), body)
    : httpClient.post<{ id: string }>(base, body),
  remove: (id: string) => httpClient.delete(base + "/" + encodeURIComponent(id)),
}

// Per renderer. Filtering never changes the underlying caches, worker inputs or media IDs.
export const activeLibraryView = shallowRef<LibraryView | null>(null)
const selected = computed(() => activeLibraryView.value ? new Set(activeLibraryView.value.sources) : null)
export function includesSource(kind: "movie" | "comic" | "photo" | "local") {
  return !activeLibraryView.value || activeLibraryView.value.sources.some(key => key.startsWith(kind + ":"))
}
export function visibleMovies<T extends { sourcePathIds?: string[] }>(rows: T[]) {
  const keys = selected.value
  return keys ? rows.filter(row => row.sourcePathIds?.some(id => keys.has("movie:" + id))) : rows
}
export function visibleBooks<T extends { sourcePathId?: string }>(kind: "comic" | "photo", rows: T[]) {
  const keys = selected.value
  return keys ? rows.filter(row => row.sourcePathId && keys.has(kind + ":" + row.sourcePathId)) : rows
}
