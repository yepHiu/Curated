import { describe, expect, it } from "vitest"
import type { Movie } from "@/domain/movie/types"
import { createLibraryFilterResult, filterMoviesBySavedView } from "@/lib/library-saved-view-filter"

function movie(id: string, overrides: Partial<Movie> = {}): Movie {
  return {
    id,
    title: id,
    code: id,
    studio: "Studio",
    actors: [],
    tags: [],
    userTags: [],
    runtimeMinutes: 100,
    rating: 4,
    summary: "",
    isFavorite: false,
    addedAt: "2026-07-01T00:00:00Z",
    location: `D:/${id}.mp4`,
    resolution: "1080p",
    year: 2026,
    tone: "",
    coverClass: "",
    ...overrides,
  }
}

describe("filterMoviesBySavedView", () => {
  const movies = [
    movie("unwatched-4k", {
      userRating: 5,
      rating: 5,
      resolution: "2160p",
      addedAt: "2026-07-19T00:00:00Z",
    }),
    movie("in-progress", { userRating: 4 }),
    movie("completed", { userRating: 3, addedAt: "2025-01-01T00:00:00Z" }),
    movie("metadata-five", { userRating: undefined, rating: 5 }),
  ]
  const progress = new Map([
    ["in-progress", { movieId: "in-progress", positionSec: 100, durationSec: 1000, updatedAt: "2026-07-20T00:00:00Z" }],
    ["completed", { movieId: "completed", positionSec: 960, durationSec: 1000, updatedAt: "2026-07-20T00:00:00Z" }],
  ])
  const runtime = {
    now: new Date("2026-07-20T00:00:00Z"),
    hasPlayedMovie: (id: string) => id === "in-progress" || id === "completed",
    getProgress: (id: string) => progress.get(id),
  }

  it("combines exact series with OR, respecting the other filters in the series picker", () => {
    const result = createLibraryFilterResult([
      movie("SONE-001"), movie("sone002"), movie("START-123"), movie("SONEX-001", { title: "SONE" }),
      movie("SONE-003", { studio: "Other" }),
    ], { schemaVersion: 1, studio: "Studio", series: "sone,START" }, runtime)
    expect(result.movies.map(item => item.id)).toEqual(["SONE-001", "sone002", "START-123"])
    expect(result.seriesMovies().map(item => item.id)).toEqual(["SONE-001", "sone002", "START-123", "SONEX-001"])
    expect(result.studioMovies()).toHaveLength(4)
  })

  it("offers only single-select values that match the remaining conditions", () => {
    const result = createLibraryFilterResult(movies, {
      schemaVersion: 1, playState: "in-progress", resolution: "1080p",
    }, runtime)
    expect(result.movies.map(item => item.id)).toEqual(["in-progress"])
    expect(result.selectOptions()).toEqual({
      playStates: ["unwatched", "in-progress", "completed"],
      unrated: false,
      ratings: [4, 3, 2, 1],
      resolutions: ["1080p"],
      addedWindows: [30, 90, 365],
      years: [2026],
      unknownYear: false,
      runtimes: ["standard"],
      catalogs: ["unscraped", "no-cover"],
    })
  })

  it("treats minimum rating and unrated as one choice and allows replacing the year", () => {
    const scope = [...movies, movie("older", { year: 2010 }), movie("unknown", { year: 0 })]
    const result = createLibraryFilterResult(scope, {
      schemaVersion: 1, unrated: true, year: "2026",
    }, runtime)
    expect(result.movies.map(item => item.id)).toEqual(["metadata-five"])
    expect(result.selectOptions()).toMatchObject({
      ratings: [5, 4, 3, 2, 1], unrated: true, years: [2026, 2010], unknownYear: true,
    })
  })

  it("keeps AND co-stars and tags while allowing additional OR studios", () => {
    const scope = [
      movie("a", { actors: ["A", "B"], tags: ["Drama"], studio: "One" }),
      movie("b", { actors: ["A", "C"], userTags: ["Drama"], studio: "Two" }),
      movie("c", { actors: ["A"], tags: ["Comedy"], studio: "Three" }),
      movie("d", { actors: ["B"], tags: ["Drama"], studio: "Four" }),
    ]
    const result = createLibraryFilterResult(scope, {
      schemaVersion: 1, actor: "A", tag: "drama", studio: "One",
    }, runtime)
    expect(result.movies.flatMap(item => item.actors)).toEqual(["A", "B"])
    expect(result.studioMovies().map(item => item.studio)).toEqual(["One", "Two"])
  })

  it("keeps a saved selection visible alongside valid replacements after a search changes", () => {
    const result = createLibraryFilterResult(movies, { schemaVersion: 1, year: "1990" }, runtime)
    expect(result.movies).toEqual([])
    expect(result.selectOptions()).toMatchObject({ years: [2026, 1990], ratings: [], resolutions: [] })
  })

  it("distinguishes unwatched in-progress and completed", () => {
    expect(filterMoviesBySavedView(movies, { schemaVersion: 1, playState: "unwatched" }, runtime).map((item) => item.id)).toEqual([
      "unwatched-4k",
      "metadata-five",
    ])
    expect(filterMoviesBySavedView(movies, { schemaVersion: 1, playState: "in-progress" }, runtime).map((item) => item.id)).toEqual(["in-progress"])
    expect(filterMoviesBySavedView(movies, { schemaVersion: 1, playState: "completed" }, runtime).map((item) => item.id)).toEqual(["completed"])
  })

  it("uses explicit user rating and canonical 4K resolution", () => {
    expect(
      filterMoviesBySavedView(
        movies,
        { schemaVersion: 1, userRating: 5, resolution: "4k" },
        runtime,
      ).map((item) => item.id),
    ).toEqual(["unwatched-4k"])
  })

  it("treats userRating as a minimum and can isolate unrated movies", () => {
    expect(
      filterMoviesBySavedView(movies, { schemaVersion: 1, userRating: 4 }, runtime).map((item) => item.id),
    ).toEqual(["unwatched-4k", "in-progress"])
    expect(
      filterMoviesBySavedView(movies, { schemaVersion: 1, unrated: true, userRating: 5 }, runtime).map(
        (item) => item.id,
      ),
    ).toEqual(["metadata-five"])
  })

  it("filters by year runtime and catalog gaps", () => {
    const extra = [
      movie("old-short", {
        year: 2018,
        runtimeMinutes: 60,
        actors: ["A"],
        tags: ["Featured"],
        coverUrl: "https://example/cover.jpg",
        thumbUrl: "https://example/thumb.jpg",
      }),
      movie("unknown-year", {
        year: 0,
        runtimeMinutes: 200,
        actors: [],
        tags: [],
      }),
    ]
    expect(
      filterMoviesBySavedView([...movies, ...extra], { schemaVersion: 1, year: "2018" }, runtime).map(
        (item) => item.id,
      ),
    ).toEqual(["old-short"])
    expect(
      filterMoviesBySavedView([...movies, ...extra], { schemaVersion: 1, year: "unknown" }, runtime).map(
        (item) => item.id,
      ),
    ).toEqual(["unknown-year"])
    expect(
      filterMoviesBySavedView([...movies, ...extra], { schemaVersion: 1, runtime: "short" }, runtime).map(
        (item) => item.id,
      ),
    ).toEqual(["old-short"])
    expect(
      filterMoviesBySavedView([...movies, ...extra], { schemaVersion: 1, catalog: "unscraped" }, runtime).map(
        (item) => item.id,
      ),
    ).toEqual(["unwatched-4k", "in-progress", "completed", "metadata-five", "unknown-year"])
  })

  it("requires every selected tag across user tags and metadata tags", () => {
    const tagged = [
      movie("both", { tags: ["Featured"], userTags: ["mine"] }),
      movie("meta-only", { tags: ["Featured"], userTags: [] }),
      movie("user-only", { tags: ["Drama"], userTags: ["mine"] }),
    ]
    expect(
      filterMoviesBySavedView(tagged, { schemaVersion: 1, tag: "Featured,mine" }, runtime).map((item) => item.id),
    ).toEqual(["both"])
    expect(
      filterMoviesBySavedView(tagged, { schemaVersion: 1, tag: "mine" }, runtime).map((item) => item.id),
    ).toEqual(["both", "user-only"])
  })

  it("requires every selected actor and any selected studio", () => {
    const cast = [
      movie("both", { actors: ["Actor A", "Actor B"], studio: "Studio A" }),
      movie("one-actor", { actors: ["Actor A"], studio: "Studio B" }),
      movie("other-studio", { actors: ["Actor B"], studio: "Studio C" }),
    ]
    expect(
      filterMoviesBySavedView(cast, { schemaVersion: 1, actor: "Actor A,Actor B" }, runtime).map(
        (item) => item.id,
      ),
    ).toEqual(["both"])
    expect(
      filterMoviesBySavedView(cast, { schemaVersion: 1, studio: "Studio A,Studio C" }, runtime).map(
        (item) => item.id,
      ),
    ).toEqual(["both", "other-studio"])
  })
})

// LTX 与其他筛选取交集，已标记作品只出现一次。
it("combines LTX membership with favorite scope", () => {
  const rows = [movie("ordinary", { isFavorite: true }), movie("both", { hasLtx: true, isFavorite: true, fileCount: 2 }), movie("ltx", { hasLtx: true })]
  expect(filterMoviesBySavedView(rows, { schemaVersion: 1, favoriteOnly: true, ltxOnly: true }, {
    // 用空历史验证本次筛选只依赖作品的收藏和标记。
    hasPlayedMovie: () => false,
    // 无历史进度。
    getProgress: () => undefined,
  })).toEqual([rows[1]])
})
