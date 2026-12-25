import { computed, ref, watch, type Ref } from "vue"
import { useI18n } from "vue-i18n"
import { api } from "@/api/endpoints"
import type { ScrapeQueueDTO, TaskDTO } from "@/api/types"
import { batchScrapeProgress } from "@/composables/batch-scrape-progress"
import { useScanTaskTracker } from "@/composables/use-scan-task-tracker"

export interface MessageCenterNowItem {
  id: string
  title: string
  message: string
}

function isActiveTask(task: TaskDTO | null | undefined): task is TaskDTO {
  if (!task) return false
  return (
    task.status !== "completed" &&
    task.status !== "failed" &&
    task.status !== "cancelled" &&
    task.status !== "partial_failed"
  )
}

function metaNumber(task: TaskDTO, key: string): number | null {
  const value = task.metadata?.[key]
  if (typeof value === "number" && Number.isFinite(value)) {
    return value
  }
  if (typeof value === "string") {
    const n = Number(value)
    return Number.isFinite(n) ? n : null
  }
  return null
}

// Query only while this popover is open. A retired request must not update a reopened panel.
function useScrapeQueue(open: Ref<boolean>) {
  const queue = ref<ScrapeQueueDTO>()
  watch(open, (visible, _, onCleanup) => {
    queue.value = undefined
    if (!visible || import.meta.env.VITE_USE_WEB_API !== "true") return
    let retired = false
    let timer: ReturnType<typeof setTimeout> | undefined
    async function refresh() {
      try {
        const { scrapeQueue } = await api.getRecentTasks(1)
        if (retired || !scrapeQueue) return
        queue.value = scrapeQueue
      } catch {
        if (retired) return
        queue.value = undefined
      }
      timer = setTimeout(refresh, 2000)
    }
    onCleanup(() => {
      retired = true
      clearTimeout(timer)
    })
    void refresh()
  }, { immediate: true })
  return queue
}

export function useMessageCenterNow(open: Ref<boolean>) {
  const queue = useScrapeQueue(open)
  const { t } = useI18n()
  const { activeTask, progressTask } = useScanTaskTracker()

  const nowItems = computed((): MessageCenterNowItem[] => {
    const items: MessageCenterNowItem[] = []
    const dockTask = progressTask.value
    if (isActiveTask(dockTask)) {
      if (dockTask.type.startsWith("import.")) {
        const completed = metaNumber(dockTask, "completedFiles")
        const total = metaNumber(dockTask, "totalFiles")
        items.push({
          id: "MSG-0002",
          title: t("notificationCenter.nowImportingTitle"),
          message:
            completed != null && total != null
              ? t("notificationCenter.nowImportingMessage", { completed, total })
              : (dockTask.message ?? t("notificationCenter.nowImportingTitle")),
        })
      } else {
        items.push({
          id: "MSG-0001",
          title: t("notificationCenter.nowScanningTitle"),
          message: dockTask.message?.trim() || t("notificationCenter.nowScanningMessage"),
        })
      }
    }

    const scrapeTask = activeTask.value
    const snapshot = queue.value
    const batch = batchScrapeProgress.value
    if (batch || (snapshot && snapshot.running + snapshot.waiting > 0)) {
      const { running, waiting, finished } = snapshot ?? { running: 0, waiting: 0, finished: 0 }
      items.push({
        id: "MSG-0004",
        title: t("notificationCenter.nowScrapingTitle"),
        message: [
          batch && t("notificationCenter.batchProgress", batch),
          running + waiting > 0 && t("notificationCenter.scrapeQueue", {
            running, waiting, finished, total: running + waiting + finished,
          }),
        ].filter(Boolean).join(" · "),
      })
    } else if (!snapshot && isActiveTask(scrapeTask) && scrapeTask.type === "scrape.movie") {
      items.push({
        id: "MSG-0003",
        title: t("notificationCenter.nowScrapingTitle"),
        message: scrapeTask.message?.trim() || t("notificationCenter.nowScrapingMessage"),
      })
    }
    return items
  })

  return { nowItems }
}
