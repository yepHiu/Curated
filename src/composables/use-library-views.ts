import { computed, inject, onBeforeUnmount, provide, ref, shallowRef, watch, type InjectionKey } from "vue"
import { useRouter } from "vue-router"
import { useServerLocalAccess } from "@/composables/use-server-local-access"
import { localLibraryRevision } from "@/services/local-library-service"
import { activeLibraryView, libraryViews, type LibraryViewCatalog } from "@/services/library-views"

const key: InjectionKey<ReturnType<typeof createLibraryViews>> = Symbol("library-views")

export function provideLibraryViews() {
  const state = createLibraryViews()
  provide(key, state)
  return state
}
export function useLibraryViews() {
  return inject(key, createLibraryViews, true)
}

function createLibraryViews() {
  const router = useRouter()
  const { isServerLocal } = useServerLocalAccess()
  const enabled = computed(() => import.meta.env.VITE_USE_WEB_API === "true" && isServerLocal.value)
  const catalog = shallowRef<LibraryViewCatalog>({ items: [], paths: [] })
  const failed = ref(false)
  const loading = ref(false)
  let generation = 0
  function reset() {
    generation++
    catalog.value = { items: [], paths: [] }
    activeLibraryView.value = null
    loading.value = failed.value = false
  }
  async function refresh() {
    if (!enabled.value) return false
    const request = ++generation
    loading.value = true
    try {
      const result = await libraryViews.list()
      if (request !== generation) return false
      catalog.value = result
      const current = activeLibraryView.value
      if (current) {
        // An externally removed view must never silently widen the scope.
        const next = result.items.find(item => item.id === current.id) ?? { ...current, sources: [] }
        if (next.name !== current.name || next.sources.length !== current.sources.length ||
            next.sources.some((key, i) => key !== current.sources[i])) activeLibraryView.value = next
      }
      failed.value = false
      return true
    } catch {
      if (request === generation) failed.value = true
      return false
    } finally {
      if (request === generation) loading.value = false
    }
  }
  watch([enabled, localLibraryRevision], ([allowed]) => {
    if (allowed) void refresh()
    else reset()
  }, { immediate: true })
  onBeforeUnmount(reset)
  const viewKey = computed(() => JSON.stringify([activeLibraryView.value?.id, activeLibraryView.value?.sources]))
  const localOwners = computed(() => {
    const view = activeLibraryView.value
    if (!view) return null
    const selected = new Set(view.sources)
    return new Set(catalog.value.paths.filter(p => p.owner && selected.has(p.key)).map(p => p.owner))
  })
  async function select(id: string) {
    const view = catalog.value.items.find(item => item.id === id)
    if (id && !view) return
    if (router.currentRoute.value.name !== "home" && await router.push({ name: "home" })) return
    activeLibraryView.value = view ?? null
  }
  return { enabled, catalog, failed, loading, refresh, select, viewKey, localOwners }
}
