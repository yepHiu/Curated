import { onBeforeUnmount, onMounted, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import type { LibraryPathStorageStatusDTO } from "@/api/types"
import { pushAppToast } from "@/composables/use-app-toast"
import { useNotificationCenter } from "@/composables/use-notification-center"
import { useLibraryService } from "@/services/library-service"

const USE_WEB = import.meta.env.VITE_USE_WEB_API === "true"
const STORAGE_ALERT_SEEN_KEY = "curated-library-storage-status-alert-seen"
const SETTINGS_LIBRARY_ROUTE = "/settings?section=library"

function abnormal(status: LibraryPathStorageStatusDTO): boolean {
  return status.status !== "online"
}

function statusKey(status: LibraryPathStorageStatusDTO): string {
  return [status.libraryPathId, status.status, status.currentVolumeId ?? "", status.message].join("\u001f")
}

function readSeen(): Set<string> {
  try {
    const raw = sessionStorage.getItem(STORAGE_ALERT_SEEN_KEY)
    if (!raw) return new Set()
    const arr = JSON.parse(raw) as unknown
    if (!Array.isArray(arr)) return new Set()
    return new Set(arr.filter((item): item is string => typeof item === "string" && item.length > 0))
  } catch {
    return new Set()
  }
}

function writeSeen(seen: Set<string>) {
  try {
    sessionStorage.setItem(STORAGE_ALERT_SEEN_KEY, JSON.stringify([...seen].slice(-200)))
  } catch {
    // session storage can be unavailable in private mode.
  }
}

export function useLibraryStorageStatusAlerts() {
  const { t } = useI18n()
  const libraryService = useLibraryService()

  const center = useNotificationCenter()
  const ready = ref(false)
  const statuses = libraryService.libraryPathStorageStatuses
  let timer: ReturnType<typeof setTimeout> | undefined
  let disposed = false

  async function check(ids?: string[]) {
    try {
      await libraryService.checkLibraryPathStorageStatus(ids)
      if (!disposed) ready.value = true
    } catch (err) {
      console.warn("[storage-status] check failed", err)
    } finally {
      // Only disconnected paths incur periodic checks. A failed startup read is retried.
      if (!disposed) schedule()
    }
  }

  function schedule() {
    clearTimeout(timer)
    const ids = statuses.value.filter(abnormal).map(item => item.libraryPathId)
    if (!ready.value || ids.length > 0) {
      timer = setTimeout(() => void check(ready.value ? ids : undefined), 60_000)
    }
  }

  watch([ready, statuses], ([loaded, items]) => {
    if (!loaded) return
    schedule()
    const offline = items.filter(abnormal)
    const seen = readSeen()
    const fresh = offline.filter(item => !seen.has(statusKey(item)))
    writeSeen(new Set(offline.map(statusKey)))
    center.reconcileStorageAlerts(new Set(offline.map(item => item.libraryPathId)))
    const active = new Set(center.needsYouNotifications.value
      .filter(item => item.messageId === "MSG-0010")
      .map(item => item.source?.libraryPathId))
    const describe = (item: LibraryPathStorageStatusDTO) => t("toasts.storagePathOffline", {
      title: item.title || item.path,
      message: t(`settings.storageStatusMessages.${item.status}`),
    })
    for (const item of offline) {
      if (active.has(item.libraryPathId) && seen.has(statusKey(item))) continue
      center.addNotification({
        messageId: "MSG-0010",
        type: "storage",
        severity: "warning",
        title: t("notificationCenter.titles.storageOffline"),
        message: describe(item),
        source: { route: SETTINGS_LIBRARY_ROUTE, libraryPathId: item.libraryPathId },
      })
    }
    if (fresh.length) {
      const message = fresh.length === 1 ? describe(fresh[0])
        : t("toasts.storagePathsAbnormal", { count: fresh.length })
      pushAppToast(message, { variant: "warning", durationMs: 8000 })
    }
  })

  onMounted(() => {
    if (USE_WEB) void check()
  })
  onBeforeUnmount(() => {
    disposed = true
    clearTimeout(timer)
  })
}
