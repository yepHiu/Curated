import type { LibraryMode } from "@/domain/library/types"
import type { LocationQuery, RouteLocationNormalizedLoaded, RouteLocationRaw } from "vue-router"
import {
  buildMovieRouteQuery,
  getBrowseSourceMode,
  getDetailBrowseTargetMode,
  mergeLibraryQuery,
  type DetailBrowseTargetKind,
} from "@/lib/library-query"
import { getProgress, getResumeSecondsForOpenPlayer } from "@/lib/playback-progress-storage"

const navigationBackTargets = ["home", "browse", "detail", "actor", "history", "curated-frames"] as const
const detailBackTargets = ["home", "browse", "actor"] as const

export type NavigationBackTarget = (typeof navigationBackTargets)[number]
type DetailBackTarget = (typeof detailBackTargets)[number]

type RouteLike = Pick<RouteLocationNormalizedLoaded, "name" | "query">

function isNavigationBackTarget(value: unknown): value is NavigationBackTarget {
  return typeof value === "string" && navigationBackTargets.includes(value as NavigationBackTarget)
}

function isDetailBackTarget(value: unknown): value is DetailBackTarget {
  return typeof value === "string" && detailBackTargets.includes(value as DetailBackTarget)
}

function getDetailBackTarget(query: LocationQuery): DetailBackTarget | undefined {
  return isDetailBackTarget(query.detailBack) ? query.detailBack : undefined
}

function getFirstQueryString(value: LocationQuery[string]): string | undefined {
  if (typeof value === "string") {
    return value
  }
  if (Array.isArray(value)) {
    return value.find((item): item is string => typeof item === "string")
  }
  return undefined
}

function normalizeInternalReturnPath(value: unknown): string | undefined {
  if (typeof value !== "string") {
    return undefined
  }
  const trimmed = value.trim()
  if (!trimmed.startsWith("/") || trimmed.startsWith("//")) {
    return undefined
  }
  return trimmed
}

function getComicReaderReturnTo(query: LocationQuery): string | undefined {
  return normalizeInternalReturnPath(getFirstQueryString(query.returnTo))
}

function getComicReaderReturnLabelKey(returnTo: string): string {
  if (/^\/comics\/[^/?#]+(?:[?#]|$)/.test(returnTo) && !/\/read(?:\/|[?#]|$)/.test(returnTo)) {
    return "shell.backDetail"
  }
  if (/^\/comics(?:[/?#]|$)/.test(returnTo)) {
    return "shell.backComics"
  }
  return "shell.backPrevious"
}

function formatResumeSecondsForRoute(resumeSec: number): string {
  const normalized = Math.max(0, resumeSec)
  return String(Number(normalized.toFixed(3)))
}

/** 保留浏览来源并选择文件对应的续播时间。 */
function buildPlayerQuery(
  movieId: string,
  currentQuery: LocationQuery,
  sourceMode: LibraryMode,
  back: Extract<NavigationBackTarget, "browse" | "detail">,
  fileId?: string,
) {
  const query: LocationQuery = {
    ...buildMovieRouteQuery(currentQuery, sourceMode, movieId),
    autoplay: "1",
    back,
  }

  // `back` belongs to the player itself. Preserve the detail page's parent
  // separately so player -> detail -> parent keeps the full navigation chain.
  // Player-to-player hops already store that parent as `detailBack`.
  delete query.detailBack
  if (back === "detail") {
    if (isDetailBackTarget(currentQuery.back)) {
      query.detailBack = currentQuery.back
    } else if (isDetailBackTarget(currentQuery.detailBack)) {
      query.detailBack = currentQuery.detailBack
    }
  }

  const selectedFileId = fileId ?? getProgress(movieId)?.fileId
  if (selectedFileId) query.fileId = selectedFileId
  const resumeSec = getResumeSecondsForOpenPlayer(movieId, selectedFileId)
  if (resumeSec !== undefined) {
    query.t = String(resumeSec)
  }

  return query
}

function buildBrowseBackLink(query: LocationQuery, movieId: string): RouteLocationRaw {
  return {
    name: getBrowseSourceMode(query),
    query: mergeLibraryQuery(query, { selected: movieId }),
  }
}

function getActorNameQuery(query: LocationQuery): string {
  const raw = query.actor
  const value = Array.isArray(raw) ? raw[0] : raw
  return typeof value === "string" ? value.trim() : ""
}

/** 返回演员作品页时保留来源类别。 */
export function buildActorDetailRoute(
  actorName: string,
  selectedMovieId?: string,
  sourceMode: LibraryMode = "library",
): RouteLocationRaw {
  const selected = selectedMovieId?.trim()
  return {
    name: "actor-detail",
    params: { actorName },
    query: { ...(selected ? { selected } : {}), ...(sourceMode === "fc2" ? { browse: "fc2" } : {}) },
  }
}

/** 从详情进入演员列表，保留当前作品与浏览条件。 */
export function buildActorDetailRouteFromDetail(
  actorName: string,
  movieId: string,
  currentQuery: LocationQuery,
  sourceMode: LibraryMode,
): RouteLocationRaw {
  return {
    name: "actor-detail",
    params: { actorName },
    query: {
      ...buildMovieRouteQuery(currentQuery, sourceMode, movieId),
      back: "detail",
    },
  }
}

/** 演员返回目标沿用当前 FC2 或普通影片范围。 */
function buildActorBackLink(query: LocationQuery, movieId: string): RouteLocationRaw {
  const actorName = getActorNameQuery(query)
  if (!actorName) {
    return buildBrowseBackLink(query, movieId)
  }
  return buildActorDetailRoute(actorName, movieId, getBrowseSourceMode(query))
}

function hasExplicitBackTarget(query: LocationQuery, target: NavigationBackTarget): boolean {
  return query.back === target
}

export function getNavigationBackTarget(query: LocationQuery): NavigationBackTarget {
  if (isNavigationBackTarget(query.back)) {
    return query.back
  }
  if (query.from === "history" || query.from === "curated-frames") {
    return query.from
  }
  return "detail"
}

export function buildDetailRouteFromBrowse(
  movieId: string,
  currentQuery: LocationQuery,
  sourceMode: LibraryMode,
): RouteLocationRaw {
  return {
    name: "detail",
    params: { id: movieId },
    query: buildMovieRouteQuery(currentQuery, sourceMode, movieId),
  }
}

function buildDetailRouteFromPlayer(
  movieId: string,
  currentQuery: LocationQuery,
  sourceMode: LibraryMode,
): RouteLocationRaw {
  const query: LocationQuery = buildMovieRouteQuery(currentQuery, sourceMode, movieId)
  const detailBack = getDetailBackTarget(currentQuery)

  delete query.detailBack
  if (detailBack) {
    query.back = detailBack
  }

  return {
    name: "detail",
    params: { id: movieId },
    query,
  }
}

export interface FilteredBrowseRouteFromDetailInput {
  movieId: string
  currentQuery: LocationQuery
  sourceMode: LibraryMode
  kind: DetailBrowseTargetKind
  value: string
}

export function buildFilteredBrowseRouteFromDetail({
  movieId,
  currentQuery,
  sourceMode,
  kind,
  value,
}: FilteredBrowseRouteFromDetailInput): RouteLocationRaw {
  const trimmed = value.trim()
  const filterPatch: Partial<
    Record<"q" | "tab" | "selected" | "from" | DetailBrowseTargetKind, string | undefined>
  > = {
    q: undefined,
    tag: undefined,
    ltxOnly: undefined,
    actor: undefined,
    studio: undefined,
    series: undefined,
    tab: "all",
    selected: movieId,
  }

  filterPatch[kind] = kind === "ltxOnly" ? "1" : trimmed || undefined

  return {
    name: getDetailBrowseTargetMode(sourceMode, kind),
    query: {
      ...mergeLibraryQuery(currentQuery, filterPatch),
      back: "detail",
      browse: sourceMode,
      selected: movieId,
    },
  }
}

/** 构造保留浏览类别及可选文件的播放目标。 */
export function buildPlayerRouteFromBrowseIntent(
  movieId: string,
  currentQuery: LocationQuery,
  sourceMode: LibraryMode,
  back: Extract<NavigationBackTarget, "browse" | "detail">,
  fileId?: string,
): RouteLocationRaw {
  return {
    name: "player",
    params: { id: movieId },
    query: buildPlayerQuery(movieId, currentQuery, sourceMode, back, fileId),
  }
}

/** 保留演员来源和 FC2 类别的详情目标。 */
export function buildDetailRouteFromActor(movieId: string, actorName: string, sourceMode: LibraryMode = "library"): RouteLocationRaw {
  return {
    name: "detail",
    params: { id: movieId },
    query: {
      actor: actorName,
      ...(sourceMode === "fc2" ? { browse: "fc2" } : {}),
      back: "actor",
      selected: movieId,
    },
  }
}

/** 从演员作品范围选择最后播放文件及其续播时间。 */
export function buildPlayerRouteFromActorIntent(
  movieId: string,
  actorName: string,
  sourceMode: LibraryMode = "library",
): RouteLocationRaw {
  const query: LocationQuery = {
    actor: actorName,
    ...(sourceMode === "fc2" ? { browse: "fc2" } : {}),
    autoplay: "1",
    back: "actor",
    selected: movieId,
  }

  const selectedFileId = getProgress(movieId)?.fileId
  if (selectedFileId) query.fileId = selectedFileId
  const resumeSec = getResumeSecondsForOpenPlayer(movieId, selectedFileId)
  if (resumeSec !== undefined) {
    query.t = String(resumeSec)
  }

  return {
    name: "player",
    params: { id: movieId },
    query,
  }
}

/** 恢复历史中的实际文件与时间；来源类别仅用于播放器队列。 */
export function buildPlayerRouteFromHistoryIntent(
  movieId: string,
  resumeSec: number,
  fileId?: string,
  sourceMode: LibraryMode = "library",
): RouteLocationRaw {
  return {
    name: "player",
    params: { id: movieId },
    query: {
      autoplay: "1",
      back: "history",
      ...(sourceMode === "fc2" ? { browse: "fc2" } : {}),
      ...(fileId ? { fileId } : {}),
      t: String(Math.max(0, Math.floor(resumeSec))),
    },
  }
}

/** 从帧的实际文件与片内时间构造播放路由。 */
export function buildPlayerRouteFromCuratedFrameIntent(
  movieId: string,
  resumeSec: number,
  fileId?: string,
): RouteLocationRaw {
  return {
    name: "player",
    params: { id: movieId },
    query: {
      autoplay: "1",
      back: "curated-frames",
      ...(fileId ? { fileId } : {}),
      t: formatResumeSecondsForRoute(resumeSec),
    },
  }
}

export function buildComicReaderRouteFromSource(
  comicId: string,
  pageIndex: number,
  sourceFullPath: string,
): RouteLocationRaw {
  const returnTo = normalizeInternalReturnPath(sourceFullPath)
  return {
    name: "comic-reader",
    params: { id: comicId, pageIndex: String(Math.max(0, Math.floor(pageIndex))) },
    query: returnTo ? { returnTo } : undefined,
  }
}

/** 按导航来源恢复页面和类别，包括 FC2 历史。 */
export function resolveNavigationBackLink(
  route: RouteLike,
  currentMovieId?: string,
): { to: RouteLocationRaw; labelKey: string } {
  if (route.name === "wishlist-detail") {
    const back = getFirstQueryString(route.query.back) ?? ""
    return {
      to: /^\/wishlist(?:\?|$)/.test(back) ? back : { name: "wishlist" },
      labelKey: "wishlist.back",
    }
  }
  if (route.name === "actor-detail") {
    if (currentMovieId && hasExplicitBackTarget(route.query, "detail")) {
      return {
        to: buildDetailRouteFromBrowse(
          currentMovieId,
          route.query,
          getBrowseSourceMode(route.query),
        ),
        labelKey: "shell.backDetail",
      }
    }

    return {
      to: { name: "actors" },
      labelKey: "shell.backActors",
    }
  }

  // 写真浏览返回进入时的站内来源；直接打开则回到写真库。
  if (route.name === "photo-viewer") {
    const returnTo = normalizeInternalReturnPath(getFirstQueryString(route.query.returnTo))
    if (returnTo) {
      const isDetail = /^\/photos\/[^/?#]+(?:[?#]|$)/.test(returnTo) && !/\/view(?:\/|[?#]|$)/.test(returnTo)
      return {
        to: returnTo,
        labelKey: isDetail ? "shell.backDetail" : /^\/photos(?:[/?#]|$)/.test(returnTo) ? "shell.backPhotos" : "shell.backPrevious",
      }
    }
    return { to: { name: "photos" }, labelKey: "shell.backPhotos" }
  }
  if (route.name === "photo-detail") {
    const source = getFirstQueryString(route.query.returnTo)
    const to = source && /^\/photos(?:\?|$)/.test(source) ? source : { name: "photos" }
    return { to, labelKey: "shell.backPhotos" }
  }

  if (route.name === "comic-reader") {
    const returnTo = getComicReaderReturnTo(route.query)
    if (returnTo) {
      return {
        to: returnTo,
        labelKey: getComicReaderReturnLabelKey(returnTo),
      }
    }
    return {
      to: { name: "comics" },
      labelKey: "shell.backComics",
    }
  }

  if (route.name === "comic-detail") {
    const source = getFirstQueryString(route.query.returnTo)
    return {
      to: source && /^\/comics(?:\?|$)/.test(source) ? source : { name: "comics" },
      labelKey: "shell.backComics",
    }
  }

  if (route.name === "player" && currentMovieId) {
    const backTarget = getNavigationBackTarget(route.query)
    if (backTarget === "history") {
      return {
        to: { name: "history" },
        labelKey: "shell.backHistory",
      }
    }
    if (backTarget === "home") {
      return {
        to: { name: "home" },
        labelKey: "shell.backHome",
      }
    }
    if (backTarget === "curated-frames") {
      return {
        to: { name: "curated-frames" },
        labelKey: "shell.backCurated",
      }
    }
    if (backTarget === "actor") {
      return {
        to: buildActorBackLink(route.query, currentMovieId),
        labelKey: "shell.backActor",
      }
    }
    if (backTarget === "browse") {
      return {
        to: buildBrowseBackLink(route.query, currentMovieId),
        labelKey: "shell.backLibrary",
      }
    }
    return {
      to: buildDetailRouteFromPlayer(
        currentMovieId,
        route.query,
        getBrowseSourceMode(route.query),
      ),
      labelKey: "shell.backDetail",
    }
  }

  if (
    route.name !== "detail" &&
    currentMovieId &&
    hasExplicitBackTarget(route.query, "detail")
  ) {
    return {
      to: buildDetailRouteFromBrowse(
        currentMovieId,
        route.query,
        getBrowseSourceMode(route.query),
      ),
      labelKey: "shell.backDetail",
    }
  }

  if (route.name === "detail" && currentMovieId) {
    const backTarget = getNavigationBackTarget(route.query)
    if (backTarget === "home") {
      return {
        to: { name: "home" },
        labelKey: "shell.backHome",
      }
    }
    if (backTarget === "actor") {
      return {
        to: buildActorBackLink(route.query, currentMovieId),
        labelKey: "shell.backActor",
      }
    }
    return {
      to: buildBrowseBackLink(route.query, currentMovieId),
      labelKey: "shell.backLibrary",
    }
  }

  return {
    to: { name: "library" },
    labelKey: "shell.backLibrary",
  }
}
