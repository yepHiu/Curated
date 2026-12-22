import { afterEach, expect, it } from "vitest"
import { activeLibraryView, includesSource, visibleBooks, visibleMovies } from "./library-views"

afterEach(() => { activeLibraryView.value = null })

it("keeps All library dynamic and shares the same records across overlapping selections", () => {
  const film = { sourcePathIds: ["A", "B"], favorite: false }
  const rows = [film, { sourcePathIds: ["C"], favorite: true }]
  expect(visibleMovies(rows)).toBe(rows)
  activeLibraryView.value = { id: "1", name: "One", sources: ["movie:A", "movie:B", "comic:C"] }
  expect(visibleMovies(rows)).toEqual([film])
  visibleMovies(rows)[0]!.favorite = true
  activeLibraryView.value = { id: "2", name: "Two", sources: ["movie:B"] }
  expect(visibleMovies(rows)[0]).toBe(film)
  expect(visibleMovies(rows)[0]?.favorite).toBe(true)
  rows.push({ sourcePathIds: ["D"], favorite: false })
  expect(visibleMovies(rows)).toHaveLength(1)
  activeLibraryView.value = null
  expect(visibleMovies(rows)).toHaveLength(3)
})

it("distinguishes source types and never treats a selection with missing paths as all", () => {
  const rows = [{ sourcePathId: "A" }, { sourcePathId: "B" }]
  activeLibraryView.value = { id: "1", name: "Mixed", sources: ["comic:A", "photo:B"] }
  expect(visibleBooks("comic", rows)).toEqual([rows[0]])
  expect(visibleBooks("photo", rows)).toEqual([rows[1]])
  expect(includesSource("movie")).toBe(false)
  activeLibraryView.value = { id: "1", name: "Mixed", sources: [] }
  expect(visibleBooks("comic", rows)).toEqual([])
  expect(visibleMovies([{ sourcePathIds: ["A"] }])).toEqual([])
})
