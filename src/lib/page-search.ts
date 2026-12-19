import type { LocationQueryRaw, RouteLocationNormalizedLoaded } from "vue-router"
import { getActorsSearchQuery, mergeActorsQuery } from "@/lib/actors-route-query"
import { patchBookLibraryQuery } from "@/lib/book-library-query"
import { getCuratedFrameSearchQuery, getLibrarySearchQuery, mergeCuratedFramesQuery } from "@/lib/library-query"

export interface PageSearch {
  scope: "actors" | "comics" | "photos" | "curated-frames" | "wishlist"
  heading: string
  placeholder: string
  keyword: string
  patch: (q: string) => LocationQueryRaw
}

/** Keep each list's URL and filters intact when applying or clearing a search. */
export function getPageSearch({ name, query }: Pick<RouteLocationNormalizedLoaded, "name" | "query">): PageSearch | undefined {
  switch (name) {
    case "actors":
      return {
        scope: name, heading: "nav.actors", placeholder: "actors.searchPlaceholder",
        keyword: getActorsSearchQuery(query).trim(), patch: q => mergeActorsQuery(query, { actorsQ: q }),
      }
    case "curated-frames":
      return {
        scope: name, heading: "nav.curatedFrames", placeholder: "shell.searchCuratedPlaceholder",
        keyword: getCuratedFrameSearchQuery(query).trim(), patch: q => mergeCuratedFramesQuery(query, { cfq: q }),
      }
    case "comics":
    case "photos":
      return {
        scope: name, heading: `nav.${name}`, placeholder: `${name}.searchPlaceholder`,
        keyword: getLibrarySearchQuery(query).trim(), patch: q => patchBookLibraryQuery(query, { q }),
      }
    case "wishlist":
      return {
        scope: name, heading: "wishlist.title", placeholder: "wishlist.search",
        keyword: getLibrarySearchQuery(query).trim(), patch: q => ({ ...query, q: q || undefined, cursor: undefined }),
      }
  }
}
