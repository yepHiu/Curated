import { createSharedComposable, useStorage } from "@vueuse/core"

export const useDesktopSidebarCollapsed = createSharedComposable(() =>
  useStorage("curated-ui-sidebar-collapsed", false, undefined, {
    flush: "sync",
    writeDefaults: false,
  }),
)
