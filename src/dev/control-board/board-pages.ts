import { computed, ref } from "vue"
import { BOARD_SECTIONS, type ControlSectionId, type ControlSpecimen } from "./types"

export interface CustomPage {
  id: string
  title: string
  ids: string[]
}

const storageKey = "curated.control-board.pages.v1"
const builtins: { id: string; title: string; sections: ControlSectionId[] }[] = [
  { id: "all", title: "全部控件", sections: BOARD_SECTIONS.map(section => section.id) },
  { id: "foundations", title: "设计基础", sections: ["typography", "surfaces", "icons"] },
  { id: "controls", title: "通用控件", sections: ["primitives", "overlays"] },
  { id: "business", title: "业务组合", sections: ["business"] },
]

export function useBoardPages(specimens: readonly ControlSpecimen[]) {
  const custom = ref<CustomPage[]>([])
  const storageError = ref(false)
  const validIds = new Set(specimens.map(item => item.id))
  try {
    const stored = JSON.parse(localStorage.getItem(storageKey) ?? "[]")
    if (Array.isArray(stored)) {
      for (const page of stored) {
        if (typeof page?.id !== "string" || !page.id.startsWith("page-") || custom.value.some(p => p.id === page.id)
          || typeof page.title !== "string" || !page.title.trim() || !Array.isArray(page.ids)) continue
        const ids = new Set<string>(page.ids)
        custom.value.push({ id: page.id, title: page.title, ids: [...ids].filter(id => validIds.has(id)) })
      }
    }
  } catch {
    storageError.value = true
  }

  const systemPages = builtins.map(page => ({
    ...page, ids: new Set(specimens.filter(item => page.sections.includes(item.section)).map(item => item.id)),
  }))
  const pages = computed(() => [
    ...systemPages.map(page => ({ ...page, custom: false })),
    ...custom.value.map(page => ({ ...page, custom: true, ids: new Set(page.ids) })),
  ])
  function persist(next: CustomPage[]) {
    custom.value = next
    try {
      localStorage.setItem(storageKey, JSON.stringify(next))
      storageError.value = false
    } catch {
      storageError.value = true
    }
  }
  function save(page: CustomPage) {
    persist(custom.value.some(p => p.id === page.id)
      ? custom.value.map(p => p.id === page.id ? page : p)
      : [...custom.value, page])
  }
  function remove(id: string) {
    persist(custom.value.filter(page => page.id !== id))
  }
  function homeFor(section: ControlSectionId) {
    return systemPages.find(page => page.id !== "all" && page.sections.includes(section))!.id
  }
  return { pages, custom, storageError, save, remove, homeFor }
}
