import type { SavedViewFiltersV1 } from "@/api/types"
import { movieCodeSeries } from "@/lib/movie-search"
import type { Movie } from "@/domain/movie/types"
import type { PlaybackProgressEntry } from "@/lib/playback-progress-storage"
import { normalizeLibraryResolutionFilter, parseLibraryTagFilterText } from "@/lib/library-query"

export interface SavedViewFilterRuntime {
  now?: Date
  hasPlayedMovie(movieId: string): boolean
  getProgress(movieId: string): PlaybackProgressEntry | undefined
}

function matchesPlayState(
  movie: Movie,
  playState: SavedViewFiltersV1["playState"],
  runtime: SavedViewFilterRuntime,
): boolean {
  if (!playState || playState === "all") {
    return true
  }
  const progress = runtime.getProgress(movie.id)
  const hasMeaningfulProgress = Boolean(progress && progress.positionSec >= 5)
  if (playState === "unwatched") {
    return !runtime.hasPlayedMovie(movie.id) && !hasMeaningfulProgress
  }
  if (playState === "in-progress") {
    return Boolean(
      progress &&
        progress.positionSec >= 5 &&
        (progress.durationSec <= 0 || progress.positionSec < progress.durationSec * 0.95),
    )
  }
  return Boolean(
    progress &&
      progress.durationSec > 0 &&
      progress.positionSec >= progress.durationSec * 0.95,
  )
}

function matchesResolution(movie: Movie, resolution: string | undefined): boolean {
  const wanted = normalizeLibraryResolutionFilter(resolution ?? "")
  if (!wanted) {
    return true
  }
  return normalizeLibraryResolutionFilter(movie.resolution) === wanted
}

function hasLocalUserRating(movie: Movie): boolean {
  return typeof movie.userRating === "number"
}

function matchesUserRating(
  movie: Movie,
  filters: Pick<SavedViewFiltersV1, "unrated" | "userRating">,
): boolean {
  if (filters.unrated) {
    return !hasLocalUserRating(movie)
  }
  if (filters.userRating === undefined) {
    return true
  }
  return hasLocalUserRating(movie) && movie.userRating! >= filters.userRating
}

function matchesYear(movie: Movie, year: string | undefined): boolean {
  const wanted = year?.trim().toLowerCase() ?? ""
  if (!wanted) {
    return true
  }
  if (wanted === "unknown") {
    return !Number.isInteger(movie.year) || movie.year < 1800 || movie.year > 3000
  }
  return movie.year === Number(wanted)
}

function matchesRuntime(movie: Movie, runtime: SavedViewFiltersV1["runtime"]): boolean {
  if (!runtime) {
    return true
  }
  const minutes = movie.runtimeMinutes
  if (!Number.isFinite(minutes) || minutes <= 0) {
    return false
  }
  if (runtime === "short") {
    return minutes < 90
  }
  if (runtime === "standard") {
    return minutes >= 90 && minutes <= 150
  }
  return minutes > 150
}

function matchesCatalog(movie: Movie, catalog: SavedViewFiltersV1["catalog"]): boolean {
  if (!catalog) {
    return true
  }
  if (catalog === "unscraped") {
    return movie.actors.length === 0 && movie.tags.length === 0
  }
  return !movie.coverUrl?.trim() && !movie.thumbUrl?.trim()
}

function movieHasLibraryTag(movie: Movie, tag: string): boolean {
  const key = tag.trim().toLocaleLowerCase()
  if (!key) {
    return false
  }
  return [...movie.tags, ...movie.userTags].some((value) => value.trim().toLocaleLowerCase() === key)
}

export function movieMatchesLibraryTags(movie: Movie, tags: readonly string[]): boolean {
  if (tags.length === 0) {
    return true
  }
  return tags.every((tag) => movieHasLibraryTag(movie, tag))
}

function movieHasLibraryActor(movie: Movie, actor: string): boolean {
  const key = actor.trim().toLocaleLowerCase()
  if (!key) {
    return false
  }
  return movie.actors.some((value) => value.trim().toLocaleLowerCase() === key)
}

/** Exact actor filters use AND: the movie must include every selected actor. */
export function movieMatchesLibraryActors(movie: Movie, actors: readonly string[]): boolean {
  if (actors.length === 0) {
    return true
  }
  return actors.every((actor) => movieHasLibraryActor(movie, actor))
}

function movieHasLibraryStudio(movie: Movie, studio: string): boolean {
  const key = studio.trim().toLocaleLowerCase()
  if (!key) {
    return false
  }
  return movie.studio.trim().toLocaleLowerCase() === key
}

/** Exact studio filters use OR: the effective studio may match any selected name. */
export function movieMatchesLibraryStudios(movie: Movie, studios: readonly string[]): boolean {
  if (studios.length === 0) {
    return true
  }
  return studios.some((studio) => movieHasLibraryStudio(movie, studio))
}

function matchesAddedWindow(movie: Movie, days: number | undefined, now: Date): boolean {
  if (days === undefined) {
    return true
  }
  const addedAt = Date.parse(movie.addedAt)
  if (!Number.isFinite(addedAt)) {
    return false
  }
  return addedAt >= now.getTime() - days * 24 * 60 * 60 * 1000
}

/**
 * Applies the Saved Views-only filters after the existing mode/q/entity filters.
 * `userRating` is a minimum local score and never falls back to scraper/site rating.
 */
export function filterMoviesBySavedView(
  movies: readonly Movie[],
  filters: SavedViewFiltersV1,
  runtime: SavedViewFilterRuntime,
): Movie[] {
  const now = runtime.now ?? new Date()
  const tags = parseLibraryTagFilterText(filters.tag)
  const actors = parseLibraryTagFilterText(filters.actor)
  const studios = parseLibraryTagFilterText(filters.studio)
  const series = new Set(parseLibraryTagFilterText(filters.series?.toUpperCase()))
  return movies.filter((movie) => {
    if (series.size && !series.has(movieCodeSeries(movie.code))) return false
    if (filters.ltxOnly && !movie.hasLtx) return false
    if (filters.favoriteOnly && !movie.isFavorite) return false
    if (!matchesPlayState(movie, filters.playState, runtime)) {
      return false
    }
    if (!matchesUserRating(movie, filters)) {
      return false
    }
    if (!movieMatchesLibraryTags(movie, tags)) {
      return false
    }
    if (!movieMatchesLibraryActors(movie, actors)) {
      return false
    }
    if (!movieMatchesLibraryStudios(movie, studios)) {
      return false
    }
    return (
      matchesResolution(movie, filters.resolution) &&
      matchesAddedWindow(movie, filters.addedWithinDays, now) &&
      matchesYear(movie, filters.year) &&
      matchesRuntime(movie, filters.runtime) &&
      matchesCatalog(movie, filters.catalog)
    )
  })
}

/** The grid and the open pickers share the same browse scope and playback snapshot. */
export function createLibraryFilterResult(
  scope: readonly Movie[],
  filters: SavedViewFiltersV1,
  runtime: SavedViewFilterRuntime,
) {
  const now = runtime.now ?? new Date()
  const snapshot = { ...runtime, now }
  const movies = filterMoviesBySavedView(scope, filters, snapshot)

  // Actors and tags are additive AND filters, so their choices come directly from movies.
  // Changing a single-select or adding an OR studio or series must still allow other matching values.
  function candidates(
    key: "studio" | "series" | "playState" | "userRating" | "resolution" | "addedWithinDays" | "year" | "runtime" | "catalog",
  ) {
    if (key === "userRating" && filters.unrated) {
      return filterMoviesBySavedView(scope, { ...filters, unrated: false, userRating: undefined }, snapshot)
    }
    if (filters[key] === undefined || (key === "playState" && filters.playState === "all")) return movies
    return filterMoviesBySavedView(scope, { ...filters, [key]: undefined }, snapshot)
  }

  // Called only while the filter menu is rendered. Keep a stale selection removable
  // when a saved view or a new search has no results.
  function selectOptions() {
    const play = candidates("playState")
    const rated = candidates("userRating")
    const resolutions = candidates("resolution")
    const added = candidates("addedWithinDays")
    const lengths = candidates("runtime")
    const catalog = candidates("catalog")
    const years = new Set<number>()
    let unknownYear = filters.year === "unknown"
    for (const movie of candidates("year")) {
      if (matchesYear(movie, "unknown")) unknownYear = true
      else years.add(movie.year)
    }
    if (filters.year && filters.year !== "unknown") years.add(Number(filters.year))
    return {
      playStates: (["unwatched", "in-progress", "completed"] as const).filter(
        value => value === filters.playState || play.some(movie => matchesPlayState(movie, value, snapshot)),
      ),
      unrated: filters.unrated || rated.some(movie => !hasLocalUserRating(movie)),
      ratings: [5, 4, 3, 2, 1].filter(
        userRating => userRating === filters.userRating || rated.some(movie => matchesUserRating(movie, { userRating })),
      ),
      resolutions: ["4k", "1080p", "720p", "480p"].filter(
        value => value === filters.resolution || resolutions.some(movie => matchesResolution(movie, value)),
      ),
      addedWindows: [7, 30, 90, 365].filter(
        days => days === filters.addedWithinDays || added.some(movie => matchesAddedWindow(movie, days, now)),
      ),
      years: [...years].sort((a, b) => b - a),
      unknownYear,
      runtimes: (["short", "standard", "long"] as const).filter(
        value => value === filters.runtime || lengths.some(movie => matchesRuntime(movie, value)),
      ),
      catalogs: (["unscraped", "no-cover"] as const).filter(
        value => value === filters.catalog || catalog.some(movie => matchesCatalog(movie, value)),
      ),
    }
  }

  return {
    movies,
    studioMovies: () => candidates("studio"),
    seriesMovies: () => candidates("series"),
    selectOptions,
  }
}

export type LibraryFilterResult = ReturnType<typeof createLibraryFilterResult>
