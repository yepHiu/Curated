import { ref } from "vue"
import { expect, it, vi } from "vitest"
import { selectionRequest } from "./use-agent-selection"
import { useReferenceSelection } from "./use-reference-selection"

it("keeps selection across pages, limits Shift and select-all to the current page", () => {
  const visible = ref(["c", "b", "a"])
  const s = useReferenceSelection("wishlist", visible, vi.fn())
  s.batch.value = true
  s.toggle("a", false)
  s.toggle("c", true)
  visible.value = ["e", "f"]
  s.toggle("f", true)
  expect(s.selected.value.has("e")).toBe(false)
  s.selectVisible()
  s.copy(["c", "b", "a", "e", "f"])
  s.exit()
  expect(s.selected.value.size).toBe(0)
  expect(s.batch.value).toBe(false)
  expect(selectionRequest.value).toEqual({ kind: "wishlist", ids: ["c", "b", "a", "e", "f"], hidden: 3 })
  selectionRequest.value = undefined
})

it("keeps the loaded actors only and rejects over-limit ranges without losing earlier picks", () => {
  const warn = vi.fn()
  const visible = ref(["1", "2"])
  const s = useReferenceSelection("actor", visible, warn)
  s.batch.value = true
  s.selectVisible()
  visible.value = Array.from({ length: 101 }, (_, i) => String(i + 1))
  expect([...s.selected.value]).toEqual(["1", "2"])
  s.clear()
  s.toggle("101", false)
  s.toggle("1", true)
  expect(warn).toHaveBeenCalledOnce()
  expect([...s.selected.value]).toEqual(["101"])
  s.toggle("2", true)
  expect(s.selected.value.size).toBe(100)
})
