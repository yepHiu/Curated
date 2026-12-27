import { ref, shallowRef } from "vue"
import type { SelectionKind } from "@/services/agent-selections"

type Request = { kind: SelectionKind; ids: string[]; hidden: number } | { recent: true }
export const selectionRequest = shallowRef<Request>()
export const creatingSelection = ref(false)

export function copyForAgent(kind: SelectionKind, ids: readonly string[], hidden = 0) {
  if (!ids.length || creatingSelection.value) return
  selectionRequest.value = { kind, ids: [...new Set(ids)], hidden }
}
export function showRecentSelections() {
  if (creatingSelection.value) return
  selectionRequest.value = { recent: true }
}

/** Preserve off-screen selections and flag items omitted by the current filter. */
export function orderedSelection(selected: Iterable<string>, displayed: Iterable<string>) {
  const rest = new Set(selected)
  const ids: string[] = []
  for (const id of displayed) {
    if (rest.delete(id)) ids.push(id)
    if (!rest.size) break
  }
  return { ids: [...ids, ...rest], hidden: rest.size }
}
