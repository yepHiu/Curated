import { computed, shallowRef, watch, type Ref } from "vue"
import { useI18n } from "vue-i18n"
import { pushAppToast } from "@/composables/use-app-toast"
import { batchSelectionRange } from "@/lib/library-batch-selection"

export type BookBatchToggle = { id: string; shiftKey: boolean }

const BATCH_SELECT_VISIBLE_MAX = 100

/** 用筛选、排序后的完整列表计算范围，包含虚拟滚动尚未挂载的卡片。 */
export function useBookBatchSelection(
  kind: "comics" | "photos",
  books: Readonly<Ref<readonly { id: string }[]>>,
  busy: Readonly<Ref<boolean>>,
) {
  const { t } = useI18n()
  const orderedIds = computed(() => books.value.map(book => book.id))
  const batchSelectedIds = shallowRef(new Set<string>())
  let anchorId: string | null = null

  function clearBatchSelection() {
    batchSelectedIds.value = new Set()
    anchorId = null
  }

  function addRange(next: Set<string>, ids: readonly string[]) {
    for (const id of ids) {
      if (next.has(id)) continue
      if (next.size >= BATCH_SELECT_VISIBLE_MAX) {
        pushAppToast(t(`${kind}.batchSelectVisibleCap`, { max: BATCH_SELECT_VISIBLE_MAX }), { variant: "warning" })
        break
      }
      next.add(id)
    }
    batchSelectedIds.value = next
  }

  function selectAllVisibleInBatch() {
    if (busy.value) return
    addRange(new Set(), orderedIds.value)
    anchorId = orderedIds.value[0] ?? null
  }

  function toggleBatchSelect({ id, shiftKey }: BookBatchToggle) {
    if (busy.value || !id) return
    const range = shiftKey && anchorId ? batchSelectionRange(orderedIds.value, anchorId, id) : null
    const next = new Set(batchSelectedIds.value)
    if (range) {
      // 反向连选达到上限时也从起点连续选取，避免在起点附近留下空档。
      if (range[0] !== anchorId) range.reverse()
      addRange(next, range)
      return
    }
    if (next.has(id)) next.delete(id)
    else next.add(id)
    anchorId = id
    batchSelectedIds.value = next
  }

  watch(orderedIds, ids => {
    if (!anchorId && !batchSelectedIds.value.size) return
    const visible = new Set(ids)
    if (anchorId && !visible.has(anchorId)) anchorId = null
    const next = new Set([...batchSelectedIds.value].filter(id => visible.has(id)))
    if (next.size !== batchSelectedIds.value.size) batchSelectedIds.value = next
  })

  return { batchSelectedIds, clearBatchSelection, selectAllVisibleInBatch, toggleBatchSelect }
}
