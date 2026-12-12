import { describe, expect, it } from "vitest"
import type { Movie } from "@/domain/movie/types"
import type { PlaybackProgressEntry } from "@/lib/playback-progress-storage"
import { buildHomepagePortalModel } from "@/lib/homepage-portal"

function makeMovie(
  id: string,
  overrides: Partial<Movie> = {},
): Movie {
  return {
    id,
    title: `Movie ${id}`,
    code: `CODE-${id}`,
    studio: "Studio A",
    actors: ["Actor A"],
    tags: ["tag-a"],
    userTags: [],
    runtimeMinutes: 120,
    rating: 4.0,
    metadataRating: 4.0,
    userRating: undefined,
    summary: `Summary ${id}`,
    isFavorite: false,
    addedAt: "2026-04-01T00:00:00.000Z",
    location: `D:/Library/${id}.mp4`,
    resolution: "1080p",
    year: 2026,
    releaseDate: "2026-04-01",
    tone: "from-primary/35 via-primary/10 to-card",
    coverClass: "aspect-[4/5.6]",
    ...overrides,
  }
}

function makeProgress(
  movieId: string,
  overrides: Partial<PlaybackProgressEntry> = {},
): PlaybackProgressEntry {
  return {
    movieId,
    positionSec: 300,
    durationSec: 1200,
    updatedAt: "2026-04-12T08:00:00.000Z",
    ...overrides,
  }
}

describe("buildHomepagePortalModel", () => {
  it("keeps FC2 out of recent, recommendations and continue watching as well as hero", () => {
    // 同一共享缓存中的 FC2 不得进入任何普通影片首页栏目。
    const model = buildHomepagePortalModel({
      movies: [makeMovie("regular"), makeMovie("fc2", { code: "FC2-PPV-1234567" })],
      playbackEntries: [{ movieId: "fc2", positionSec: 60, durationSec: 600, updatedAt: "2026-10-04" }],
    })
    expect(model.heroMovies.map((movie) => movie.id)).not.toContain("fc2")
    expect(model.recentMovies.map((movie) => movie.id)).toEqual(["regular"])
    expect(model.recommendations.map((entry) => entry.movie.id)).not.toContain("fc2")
    expect(model.continueWatching).toEqual([])
  })
  it("builds a deterministic 8-movie hero from the same day seed", () => {
    const movies = Array.from({ length: 12 }, (_, index) =>
      makeMovie(`m${index + 1}`, {
        addedAt: `2026-04-${String(index + 1).padStart(2, "0")}T00:00:00.000Z`,
      }),
    )

    const first = buildHomepagePortalModel({ movies, daySeed: "2026-04-12" })
    const second = buildHomepagePortalModel({ movies, daySeed: "2026-04-12" })

    expect(first.heroMovies).toHaveLength(8)
    expect(second.heroMovies).toHaveLength(8)
    expect(first.heroMovies.map((movie) => movie.id)).toEqual(
      second.heroMovies.map((movie) => movie.id),
    )
  })

  it("never shows FC2 titles in hero and repeats non-FC2 titles to fill 8 slots", () => {
    const movies = [
      makeMovie("a", { code: "ABC-001", rating: 4.9 }),
      makeMovie("b", { code: "MIDE-002", rating: 4.7 }),
      makeMovie("c", { code: "IPX-003", rating: 4.5 }),
      makeMovie("d", { code: "SSIS-004", rating: 4.3 }),
      makeMovie("e", { code: "FC2-123456", rating: 5 }),
      makeMovie("f", { code: "fc2-234567", rating: 5 }),
      makeMovie("g", { code: "FC2PPV-345678", rating: 5 }),
      makeMovie("h", { code: "FC2 PPV 456789", rating: 5 }),
    ]

    const model = buildHomepagePortalModel({
      movies,
      daySeed: "2026-04-13",
      heroLimit: 8,
    })

    expect(model.heroMovies).toHaveLength(8)
    expect(model.heroMovies.every((movie) => !movie.code.toUpperCase().includes("FC2"))).toBe(
      true,
    )
    expect(new Set(model.heroMovies.map((movie) => movie.id))).toEqual(new Set(["a", "b", "c", "d"]))
  })

  it("sorts recent imports by addedAt descending", () => {
    const movies = [
      makeMovie("old", { addedAt: "2026-04-01T00:00:00.000Z" }),
      makeMovie("newer", { addedAt: "2026-04-10T00:00:00.000Z" }),
      makeMovie("newest", { addedAt: "2026-04-12T00:00:00.000Z" }),
    ]

    const model = buildHomepagePortalModel({
      movies,
      daySeed: "2026-04-12",
      recentLimit: 3,
      heroLimit: 2,
    })

    expect(model.recentMovies.map((movie) => movie.id)).toEqual(["newest", "newer", "old"])
  })

  it("only includes unfinished progress rows in continue watching", () => {
    const movies = [
      makeMovie("continue-a"),
      makeMovie("continue-b"),
      makeMovie("finished"),
    ]

    const playbackEntries = [
      makeProgress("continue-a", { positionSec: 600, durationSec: 1200 }),
      makeProgress("continue-b", { positionSec: 60, durationSec: 1200 }),
      makeProgress("finished", { positionSec: 1190, durationSec: 1200 }),
    ]

    const model = buildHomepagePortalModel({
      movies,
      playbackEntries,
      daySeed: "2026-04-12",
      continueLimit: 4,
      heroLimit: 2,
    })

    expect(model.continueWatching.map((entry) => entry.movie.id)).toEqual([
      "continue-a",
      "continue-b",
    ])
    expect(model.continueWatching.every((entry) => entry.progressPercent < 95)).toBe(true)
  })

  it("favors taste-matched movies in recommendations over unrelated titles", () => {
    const seedMovie = makeMovie("seed", {
      isFavorite: true,
      userRating: 5,
      rating: 5,
      actors: ["Actor Shared"],
      studio: "Studio Shared",
      tags: ["tag-shared"],
      userTags: ["night"],
    })
    const matchedMovie = makeMovie("matched", {
      actors: ["Actor Shared"],
      studio: "Studio Shared",
      tags: ["tag-shared"],
      rating: 4.1,
      isFavorite: false,
    })
    const unrelatedMovie = makeMovie("unrelated", {
      actors: ["Actor Other"],
      studio: "Studio Other",
      tags: ["tag-other"],
      rating: 4.5,
      isFavorite: false,
    })

    const model = buildHomepagePortalModel({
      movies: [seedMovie, matchedMovie, unrelatedMovie],
      playbackEntries: [makeProgress("seed", { positionSec: 420, durationSec: 1200 })],
      daySeed: "2026-04-12",
      heroLimit: 1,
      recommendationLimit: 2,
    })

    expect(model.recommendations[0]?.movie.id).toBe("matched")
    expect(model.recommendations[0]?.reasons.some((reason) => reason.code === "shared_actor")).toBe(true)
  })

  it("prefers backend daily snapshot ids for hero and recommendation order", () => {
    const movies = Array.from({ length: 10 }, (_, index) =>
      makeMovie(`m${index + 1}`, {
        rating: 5 - index * 0.1,
      }),
    )

    const model = buildHomepagePortalModel({
      movies,
      daySeed: "2026-04-15",
      heroLimit: 4,
      recommendationLimit: 3,
      dailyRecommendations: {
        heroMovieIds: ["m4", "m2", "m8", "m1"],
        recommendationMovieIds: ["m9", "m6", "m5"],
      },
    })

    expect(model.heroMovies.map((movie) => movie.id)).toEqual(["m4", "m2", "m8", "m1"])
    expect(model.recommendations.map((entry) => entry.movie.id)).toEqual(["m9", "m6", "m5"])
  })

  it("treats malformed null daily recommendation ids as an empty selection", () => {
    const movies = Array.from({ length: 10 }, (_, index) =>
      makeMovie(`m${index + 1}`, {
        rating: 5 - index * 0.1,
      }),
    )

    const model = buildHomepagePortalModel({
      movies,
      daySeed: "2026-04-15",
      heroLimit: 4,
      recommendationLimit: 2,
      dailyRecommendations: {
        heroMovieIds: ["m4", "m2", "m1", "m3"],
        recommendationMovieIds: null,
      } as unknown as Parameters<typeof buildHomepagePortalModel>[0]["dailyRecommendations"],
    })

    expect(model.heroMovies.map((movie) => movie.id)).toEqual(["m4", "m2", "m1", "m3"])
    expect(model.recommendations.length).toBeGreaterThan(0)
    expect(model.recommendations.some((entry) => entry.movie.id === "m4")).toBe(false)
  })
})

it("resolves progress and daily cards from the same ordinary movie set", () => {
  // 长历史中的已删除影片和 FC2 不得混入普通影片首页。
  const movies = [makeMovie("one"), makeMovie("two"), makeMovie("other", { code: "FC2-PPV-1234567" })]
  const entries = Array.from({ length: 1000 }, /* 为不存在的影片生成历史。 */ (_, i) => makeProgress(`missing-${i}`))
  const result = buildHomepagePortalModel({
    movies, playbackEntries: [...entries, makeProgress("other"), makeProgress("two")],
    heroLimit: 1, dailyRecommendations: { heroMovieIds: ["other", "one"] },
  })
  expect(result.heroMovies).toEqual([movies[0]])
  expect(result.continueWatching).toHaveLength(1)
  expect(result.continueWatching[0]?.movie.id).toBe("two")
})
