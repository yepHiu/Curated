import { computed, inject, provide, ref, watch, type InjectionKey } from "vue"
import { useServerLocalAccess } from "@/composables/use-server-local-access"
import { localLibraryRevision, useLocalLibraryService, type LocalLibrary } from "@/services/local-library-service"

// One instance per unlocked shell, including the mobile drawer and child views.
const key: InjectionKey<ReturnType<typeof createLocalLibraries>> = Symbol("local-libraries")

export function provideLocalLibraries() {
  provide(key, createLocalLibraries())
}

export function useLocalLibraries() {
  return inject(key, createLocalLibraries, true)
}

function createLocalLibraries() {
  const { isServerLocal, isAccessReady } = useServerLocalAccess()
  const allowed = computed(() => import.meta.env.VITE_USE_WEB_API === "true" && isServerLocal.value)
  const libraries = ref<Pick<LocalLibrary, "id" | "name" | "category">[]>([])
  const failed = ref(false)
  const loading = ref(false)
  const retry = ref(0)
  const service = useLocalLibraryService()
  watch([allowed, localLibraryRevision, retry], async ([enabled], _, onCleanup) => {
    let stale = false
    onCleanup(() => { stale = true })
    failed.value = false
    loading.value = enabled
    if (!enabled) {
      libraries.value = []
      return
    }
    try {
      const { items } = await service.list()
      if (!stale) libraries.value = items.map(({ id, name, category }) => ({ id, name, category }))
    } catch {
      if (!stale) {
        failed.value = true
        libraries.value = []
      }
    } finally {
      if (!stale) loading.value = false
    }
  }, { immediate: true })
  return { libraries, failed, loading: computed(() => !isAccessReady.value || loading.value), refresh: () => { retry.value++ } }
}
