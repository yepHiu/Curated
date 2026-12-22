import { httpClient } from "@/api/http-client"
import { resolveMediaUrl } from "@/api/media-url"
import type { TaskDTO } from "@/api/types"

export type LocalSourceCategory = "video" | "anime" | "series"
export interface LocalLibraryInput {
  category: LocalSourceCategory
  rootCategories?: Record<string, LocalSourceCategory>
  name: string
  roots: string[]
  profile: "filename" | "title-year"
  autoScan: boolean
  readNfo: boolean
  readSidecars: boolean
  allowWikidata: boolean
}
export interface LocalLibrary extends LocalLibraryInput {
  id: string
  total: number
  revision: number
}
export interface LocalMovie {
  id: string
  libraryId: string
  title: string
  year?: number
  externalId?: string
  hasNfo?: boolean
  allowWikidata?: boolean
  wikidataId?: string
  wikidataTitle?: string
  wikidataDescription?: string
  hasPoster?: boolean
  hasSubtitle?: boolean
  positionSec: number
  durationSec: number
  isFavorite: boolean
  userRating: number
}
export interface LocalSeries {
  id: string
  libraryId: string
  title: string
  total: number
  seasons: number
  completed: number
  resumeId?: string
}
interface LocalSequenceItem {
  title: string
  positionSec: number
  durationSec: number
  id: string
  fileName: string
  partIndex?: number
  season?: number
  episode?: number
}
export type LocalView = "all" | "favorites" | "continue"
const base = "/local-libraries"
const library = (id: string) => `${base}/${encodeURIComponent(id)}`
const item = (movie: Pick<LocalMovie, "id" | "libraryId">) => `${library(movie.libraryId)}/movies/${encodeURIComponent(movie.id)}`

// Only the Server host can configure and read these indexes. Mock and remote
// renderers do not mount the management UI or substitute a shared catalog.
export const localLibraryService = {
  list: () => httpClient.get<{ items: LocalLibrary[] }>(base),
  save: (id: string, data: LocalLibraryInput) => id
    ? httpClient.put<{ id: string }>(library(id), data)
    : httpClient.post<{ id: string }>(base, data),
  remove: (id: string) => httpClient.delete(library(id)),
  scan: (id: string) => httpClient.post<TaskDTO>(`${library(id)}/scan`),
  task: (id: string, task: string) => httpClient.get<TaskDTO>(`${library(id)}/tasks/${encodeURIComponent(task)}`),
  series: (id: string | null, q: string, offset: number, viewId?: string) => httpClient.get<{ items: LocalSeries[], total: number }>(
    `${id === null ? base : library(id)}/movies`, { q, offset, limit: 20, viewId, view: "series" },
  ),
  movies: (id: string | null, q: string, offset: number, view: LocalView, viewId?: string) => httpClient.get<{ items: LocalMovie[], total: number }>(
    `${id === null ? base : library(id)}/movies`, { q, offset, limit: 20, viewId, view },
  ),
  edit: (movie: LocalMovie, changes: Partial<Pick<LocalMovie, "title" | "isFavorite" | "userRating" | "positionSec" | "durationSec">>) =>
    httpClient.patch<LocalMovie>(item(movie), changes),
  relocate: (id: string, roots: Record<string, string>, confirmation?: string) =>
    httpClient.post<{ total: number, confirmation: string }>(`${library(id)}/relocate`, { roots, confirmation }),
  relink: (movie: LocalMovie, path: string, confirmation?: string) =>
    httpClient.post<{ from: string, to: string, confirmation: string }>(`${item(movie)}/relink`, { path, confirmation }),
  movie: (libraryId: string, id: string) => httpClient.get<LocalMovie>(`${library(libraryId)}/movies/${encodeURIComponent(id)}`),
  sequence: (movie: LocalMovie | LocalSeries, signal: AbortSignal) => httpClient.get<{ items: LocalSequenceItem[] }>(`${item(movie)}/sequence`, undefined, signal),
  wikidata: (movie: LocalMovie, entityId: string, language: string, signal: AbortSignal) =>
    httpClient.post<LocalMovie>(`${item(movie)}/wikidata`, { entityId, language }, signal),
  clearWikidata: (movie: LocalMovie) => httpClient.delete<LocalMovie>(`${item(movie)}/wikidata`),
  poster: (movie: LocalMovie) => resolveMediaUrl(`/api${item(movie)}/poster`),
  subtitles: (movie: LocalMovie, signal: AbortSignal) => httpClient.get<{
    items: { format: "srt" | "vtt", text: string, language: string }[]
  }>(`${item(movie)}/subtitles`, undefined, signal),
  nativePlay: (movie: LocalMovie) => httpClient.post<void>(`${item(movie)}/native-play`, { confirm: true }),
  stream: (movie: LocalMovie) => resolveMediaUrl(`/api${item(movie)}/stream?play=${Date.now()}`),
}
