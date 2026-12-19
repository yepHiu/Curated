import { computed, useTemplateRef, type ComponentPublicInstance } from "vue"
import { useElementSize } from "@vueuse/core"

/** Keep the first row and the gradient aligned when controls wrap or change in batch mode. */
export function usePageToolbar(refName: string) {
  const toolbar = useTemplateRef<HTMLElement | ComponentPublicInstance>(refName)
  const { height } = useElementSize(toolbar, { width: 0, height: 0 }, { box: "border-box" })
  return computed(() => ({ "--page-toolbar-height": `${height.value}px` }))
}
