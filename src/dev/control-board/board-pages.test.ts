import { expect, it } from "vitest"
import { useBoardPages } from "./board-pages"
import { BOARD_SPECIMENS } from "./registry"

it("gives every business sample a unique functional page, with General first under settings", () => {
  const { pages, pageFor } = useBoardPages(BOARD_SPECIMENS)
  const modules = pages.value.filter(page => page.module)
  expect(pages.value[0]?.id).toBe("general")
  expect(modules.find(page => page.id.startsWith("settings"))?.id).toBe("settings")
  for (const item of BOARD_SPECIMENS.filter(item => item.section === "business")) {
    expect(modules.filter(page => page.ids.has(item.id)).map(page => page.id), item.id).toEqual([pageFor(item)])
  }
  expect(modules.find(page => page.id === "movies")?.ids).toContain("movie.delete-dialog.trash")
})
