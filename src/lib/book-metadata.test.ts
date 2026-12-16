import { expect, it } from "vitest"
import { bookDisplayTags, bookTagCounts } from "./book-metadata"

it("counts each visible book tag once per book and preserves exact spelling", /* 个人标签和同名人物合并，保留大小写不同的标签。 */ () => {
  const book = {
    tags: ["Aoi", "studio", "studio"],
    metadata: {
      authors: [{ name: "Aoi", evidence: "Aoi" }],
      models: [{ name: "Mika", evidence: "Mika" }],
      photographers: [{ name: "Hidden", evidence: "Hidden" }],
    },
  }
  expect(bookDisplayTags(book, "models")).toEqual(["Mika", "Aoi", "studio"])
  const counts = bookTagCounts([book, { tags: ["Aoi", "STUDIO"] }], "authors")
  expect(counts).toHaveLength(3)
  expect(counts[0]).toEqual({ tag: "Aoi", count: 2 })
  expect(counts).toContainEqual({ tag: "studio", count: 1 })
  expect(counts).toContainEqual({ tag: "STUDIO", count: 1 })
})
