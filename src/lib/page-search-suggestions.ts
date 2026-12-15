import type { LocationQuery, RouteLocationRaw } from "vue-router"
import type { PageSearch } from "@/lib/page-search"
import { parseComicLibraryBrowse, parsePhotoLibraryBrowse } from "@/lib/book-library-query"
import { filterComics } from "@/lib/comic-search"
import { sortComics } from "@/lib/comic-sort"
import { filterPhotos } from "@/lib/photo-search"
import { sortPhotos } from "@/lib/photo-sort"
import { listCuratedFramesPage } from "@/lib/curated-frames/db"
import { getCuratedFrameTagFilters } from "@/lib/library-query"
import { useComicLibraryService } from "@/services/comic-library-service"
import { usePhotoLibraryService } from "@/services/photo-library-service"
import { useLibraryService } from "@/services/library-service"

export type PageMatch = {
  kind: PageSearch["scope"]
  label: string
  title?: string
  count?: number
} & ({ to: RouteLocationRaw } | { filter: string })

const limit = 6

/** Preview the same data and constraints as the current list, starting at its first page. */
export async function searchPage(kind: PageSearch["scope"], q: string, query: LocationQuery, fullPath: string): Promise<PageMatch[]> {
  switch (kind) {
    case "actors": {
      const { actors } = await useLibraryService().listActors({ q, sort: "movieCount", limit, offset: 0 })
      return actors.map(({ name, movieCount }) => ({
        kind, label: name, count: movieCount, to: { name: "actor-detail", params: { actorName: name } },
      }))
    }
    case "comics": {
      const library = useComicLibraryService()
      await library.ensureComicsLoaded()
      const filters = parseComicLibraryBrowse(query)
      return sortComics(filterComics(library.comics.value, { ...filters, q }), filters.sort).slice(0, limit)
        .map(({ title, id }) => ({ kind, label: title, to: { name: "comic-detail", params: { id } } }))
    }
    case "photos": {
      const library = usePhotoLibraryService()
      await library.ensurePhotosLoaded()
      const filters = parsePhotoLibraryBrowse(query)
      return sortPhotos(filterPhotos(library.photos.value, { ...filters, q }), filters.sort).slice(0, limit)
        .map(({ title, id }) => ({ kind, label: title, to: { name: "photo-detail", params: { id } } }))
    }
    case "wishlist": {
      const { items } = await useLibraryService().wishlist.list({ q, status: String(query.status ?? "pending"), limit })
      return items.map(({ id, code, metadata }) => ({
        kind, label: code, title: metadata.title, to: { name: "wishlist-detail", params: { id }, query: { back: fullPath } },
      }))
    }
    case "curated-frames": {
      const { items } = await listCuratedFramesPage({ q, tags: getCuratedFrameTagFilters(query), limit })
      // Frames have no detail route. Group captures by the movie they came from.
      const movies = new Map<string, PageMatch>()
      for (const { code, title } of items) {
        const filter = code || title
        if (filter) movies.set(filter, { kind, label: code, title, filter })
      }
      return [...movies.values()]
    }
  }
}
