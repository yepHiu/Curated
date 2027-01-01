import { computed, ref } from "vue"
import { BOARD_SECTIONS, type ControlSectionId, type ControlSpecimen } from "./types"

export interface CustomPage {
  id: string
  title: string
  ids: string[]
}

const storageKey = "curated.control-board.pages.v1"
const builtins: { id: string; title: string; sections: ControlSectionId[] }[] = [
  { id: "general", title: "General 总览", sections: BOARD_SECTIONS.map(section => section.id) },
  { id: "all", title: "全部控件", sections: BOARD_SECTIONS.map(section => section.id) },
  { id: "foundations", title: "设计基础", sections: ["typography", "surfaces", "icons"] },
  { id: "controls", title: "通用控件", sections: ["primitives", "overlays"] },
  { id: "business", title: "业务组合", sections: ["business"] },
]

// A module may contain both business components and their product dialogs.
const modules: [string, string, string[]][] = [
  ["home", "首页与导航", ["home.", "shell."]],
  ["library", "资料库与导入", ["library.", "agent.", "media."]],
  ["movies", "影片与演员", ["movie.", "actor.", "detail.userTag", "biz.movie-card"]],
  ["wishlist", "愿望单", ["wishlist."]],
  ["frames", "萃取帧", ["frames."]],
  ["books", "漫画与写真", ["book.", "comic.", "photo."]],
  ["player", "播放与字幕", ["player.", "desktop.player."]],
  ["tasks", "任务与通知", ["tasks.", "biz.scan-progress-dock."]],
  ["desktop", "桌面连接", ["desktop.connection."]],
  ["settings", "设置 · General 总览", ["settings.general.", "settings.scope.", "settings.watch."]],
  ["settings-library", "设置 · 资料库与元数据", ["settings.library.", "settings.metadata."]],
  ["settings-media", "设置 · 漫画与写真", ["settings.media."]],
  ["settings-player", "设置 · 播放与萃取", ["settings.player."]],
  ["settings-network", "设置 · 网络与连接", ["settings.network."]],
  ["settings-ai", "设置 · AI 与 MCP", ["settings.ai."]],
  ["settings-system", "设置 · 维护与更新", ["settings.system."]],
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
    ...page, ids: new Set(specimens.filter(item => page.sections.includes(item.section)
      && (page.id !== "general" || !item.modulePreview || item.id.startsWith("settings.general."))).map(item => item.id)),
  }))
  const modulePages = modules.map(([id, title, prefixes]) => ({
    id, title, ids: new Set(specimens.filter(item => prefixes.some(prefix => item.id.startsWith(prefix))).map(item => item.id)),
  })).filter(page => page.ids.size)
  const pages = computed(() => [
    ...systemPages.map(page => ({ ...page, custom: false, module: false })),
    ...modulePages.map(page => ({ ...page, custom: false, module: true })),
    ...custom.value.map(page => ({ ...page, custom: true, module: false, ids: new Set(page.ids) })),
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
    return systemPages.find(page => page.id !== "general" && page.id !== "all" && page.sections.includes(section))!.id
  }
  function pageFor(item: ControlSpecimen) {
    return modulePages.find(page => page.ids.has(item.id))?.id ?? homeFor(item.section)
  }
  return { pageFor, pages, custom, storageError, save, remove, homeFor }
}
