import { describe, expect, it } from "vitest"
import type { Movie } from "@/domain/movie/types"
import {
  buildLibrarySearchIndex,
  searchLibraryIndex,
} from "@/lib/library-search-suggestions"

function m(partial: Partial<Movie> & Pick<Movie, "id" | "title" | "code">): Movie {
  return {
    studio: "",
    actors: [],
    tags: [],
    userTags: [],
    runtimeMinutes: 0,
    rating: 0,
    summary: "",
    isFavorite: false,
    addedAt: "",
    location: "",
    resolution: "",
    year: 0,
    tone: "",
    coverClass: "",
    ...partial,
  }
}

describe("library spotlight", () => {
  const index = buildLibrarySearchIndex([
    m({ id: "1", title: "Midnight Rain", code: "CAWD-123", actors: ["Mina Kaze"], tags: ["Drama"], userTags: ["Drama", "Rain"] }),
    m({ id: "2", title: "Rain", code: "cawd_124", actors: ["mina kaze"] }),
    m({ id: "3", title: "Summer", code: "FC2-PPV-999", tags: ["Drama"] }),
    m({ id: "4", title: "CAWD", code: "SONE-123" }),
  ])
  it("prioritizes a single counted series before individual titles", () => {
    expect(searchLibraryIndex(index, "  ")).toEqual([])
    expect(searchLibraryIndex(index, "caw")[0]).toMatchObject({ kind: "series", label: "CAWD", count: 2 })
    expect(searchLibraryIndex(index, "CAWD").map(item => item.label)).toEqual(["CAWD", "SONE-123"])
    expect(searchLibraryIndex(index, "fc2")[0]).toMatchObject({ kind: "series", category: "fc2" })
  })
  it("finds concrete movies by code, partial title or ordered characters", () => {
    for (const query of ["cawd123", "CAWD 123", "night", "mdnt"]) {
      expect(searchLibraryIndex(index, query)[0]).toMatchObject({ kind: "movie", movieId: "1" })
    }
    expect(searchLibraryIndex(index, "cawd1", 1)).toHaveLength(1)
    expect(searchLibraryIndex(index, "cawd13")).toEqual([])
  })
  it("accepts FC2 serials with and without the PPV marker", () => {
    for (const query of ["FC2-999", "fc2ppv999", "PPV-99", "999"]) {
      expect(searchLibraryIndex(index, query)[0]).toMatchObject({ kind: "movie", movieId: "3" })
    }
  })
  it("does not fill a series search with unrelated fuzzy title matches", () => {
    const titles = buildLibrarySearchIndex([
      m({ id: "1", title: "MKB-100", code: "MKB-100" }),
      m({ id: "2", title: "Midnight Kiss Broadcast", code: "AAA-001" }),
    ])
    expect(searchLibraryIndex(titles, "MKB")).toMatchObject([{ kind: "series" }])
  })
  it("counts a person or tag once per movie, preserving first spelling and category", () => {
    expect(searchLibraryIndex(index, "mka")[0]).toMatchObject({ kind: "actor", label: "Mina Kaze", count: 2 })
    expect(searchLibraryIndex(index, "Drama")).toMatchObject([
      { kind: "tag", count: 1, category: "library" }, { kind: "tag", count: 1, category: "fc2" },
    ])
    expect(searchLibraryIndex(index, "Rain")).toContainEqual(expect.objectContaining({ kind: "tag", label: "Rain" }))
  })
})
