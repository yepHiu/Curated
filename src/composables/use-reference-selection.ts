import { ref, shallowRef, type Ref } from "vue"
import { applyLibraryBatchToggle } from "@/lib/library-batch-selection"
import { copyForAgent, orderedSelection } from "./use-agent-selection"

/** Range selection stays on the loaded page. Only explicitly selected IDs survive pagination. */
export function useReferenceSelection(kind: "actor" | "wishlist", visible: Ref<string[]>, warn: () => void) {
  const batch = ref(false)
  const selected = shallowRef(new Set<string>())
  let anchor: string | null = null
  function clear() {
    selected.value = new Set()
    anchor = null
  }
  function exit() {
    clear()
    batch.value = false
  }
  function toggle(id: string, shiftKey: boolean) {
    if (!batch.value || !visible.value.includes(id)) return
    const result = applyLibraryBatchToggle({
      selectedIds: selected.value, orderedIds: visible.value, movieId: id,
      anchorId: anchor, shiftKey, maxCount: 100,
    })
    if (result.truncated) return warn()
    selected.value = result.selectedIds
    anchor = result.anchorId
  }
  function selectVisible() {
    const next = new Set([...selected.value, ...visible.value])
    if (next.size > 100) return warn()
    selected.value = next
    anchor = null
  }
  function copy(order = visible.value) {
    const { hidden } = orderedSelection(selected.value, visible.value)
    copyForAgent(kind, orderedSelection(selected.value, order).ids, hidden)
  }
  return { batch, selected, toggle, selectVisible, clear, exit, copy }
}
