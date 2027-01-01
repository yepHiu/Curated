import type { SubtitleJob } from "@/services/contracts/subtitle-service"
import { items, movies, wish } from "./media"

const createdAt = "2026-01-01T12:00:00Z"
const subtitle: SubtitleJob = {
  id: "demo", movieId: "demo-0", fileId: "file-1", fileName: "Demo-1.mp4", state: "running", stage: "translating",
  total: 200, completed: 85, translationModel: "configured-ai", createdAt, updatedAt: createdAt, assets: [],
}

// Only invoked inside the disposable document after the Mock adapters have
// been selected. Never import these stores into the board's own application.
export async function prepareDemo(name: string) {
  if (name === "BookOrganizationConfirmDialog") {
    const { useAIPermissions } = await import("@/lib/ai-permissions")
    useAIPermissions().setEnabled(true)
  }
  if (["CuratedFramesLibrary", "CuratedFramesSection", "DetailPage", "UserCoverDialog", "CuratedFrameDetailDialog"].includes(name)) {
    const { putCuratedFrame } = await import("@/lib/curated-frames/db")
    for (const { row } of items) await putCuratedFrame(row)
  }
  if (name.startsWith("Wishlist")) localStorage.setItem("curated-wishlist-mock-v1", JSON.stringify([wish]))
  if (name === "ActorPhotos") {
    const { mockPhotoLibraryService } = await import("@/services/adapters/mock/mock-photo-library-service")
    const { mockLibraryService } = await import("@/services/adapters/mock/mock-library-service")
    await mockPhotoLibraryService.setPhotoLibraryEnabled(true)
    mockLibraryService.actorPhotos = async () => ({ items: movies, total: movies.length })
  }
  if (["ActorsPage", "ActorCurationDialog", "ActorProfileCard"].includes(name)) {
    const { mockLibraryService } = await import("@/services/adapters/mock/mock-library-service")
    await mockLibraryService.patchActorUserTags("Mina Kaze", ["自然", "关注"])
  }
  if (name === "HomeTopicSection") {
    const { mockLibraryService } = await import("@/services/adapters/mock/mock-library-service")
    mockLibraryService.getHomepageTopics = async () => [{ topic: { id: "demo", name: "自然与旅行", movieCount: 3, hidden: false, description: "" }, movies }]
  }
  if (name === "SidebarPlaybackEntry") {
    const { updateActivePlaybackSession } = await import("@/composables/use-active-playback-session")
    updateActivePlaybackSession({ movieId: "demo-0", title: movies[0]!.title, positionSec: 90, durationSec: 300, status: "paused" })
  }
  if (name === "SidebarSubtitleEntry") {
    const { useSubtitleJobs } = await import("@/composables/use-subtitle-jobs")
    useSubtitleJobs().remember(subtitle)
  }
  if (name === "TaskKindIcon") {
    // Normally loaded by the parent task list and detail pages.
    const style = document.createElement("style")
    style.textContent = (await import("@/components/jav-library/task-center.css?inline")).default
    document.head.append(style)
  }
  if (name === "NotificationCenter") {
    const { useNotificationCenter } = await import("@/composables/use-notification-center")
    useNotificationCenter().addNotification({ type: "scan", severity: "success", title: "扫描完成", message: "新增 3 部影片" })
  }
  if (name === "TaskCenterView" || name === "TaskDetailDialog" || name === "TaskDetailView") {
    const { mockSubtitleService } = await import("@/services/adapters/mock/mock-subtitle-service")
    mockSubtitleService.jobs = async () => [subtitle]
  }
  if (name === "SidebarTagOrganizationEntry" || name === "TagOrganizationDialog") {
    const { useTagOrganization } = await import("@/composables/use-tag-organization")
    useTagOrganization().jobs.value = [{
      id: "demo", taskId: "demo", status: "running", stage: "classifying", triggerReason: "manual", total: 12,
      processed: 4, succeeded: 4, unresolved: 0, failed: 0, revision: 1, createdAt, updatedAt: createdAt,
    }]
  }
  if (name === "BookOrganizationResults") {
    const { mockBookOrganizationService } = await import("@/services/adapters/mock/mock-book-organization-service")
    mockBookOrganizationService.items = async () => ["海岸", "秋日列车"].map((title, index) => ({
      bookId: "demo-" + index, title, revision: 1, status: "applied", reason: "",
      before: { title, originalTitle: title, sourceFileName: title + ".zip" }, metadata: { cleanTitle: title },
    }))
  }
}

export const triggeredDialogs = new Set(["CuratedFrameDetailDialog", "BookOrganizationConfirmDialog", "BookOrganizationDialog",
  "TagOrganizationDialog", "AIOrganizationConfirmDialog", "AgentSelectionDialog", "DesktopReloadMenu"])

export async function triggerDialog(name: string, instance: object | null) {
  if (name === "CuratedFrameDetailDialog" && instance && "open" in instance && typeof instance.open === "function") instance.open(items[0])
  if (name === "BookOrganizationConfirmDialog" && instance && "openFor" in instance && typeof instance.openFor === "function") {
    instance.openFor([{ id: "mock-comic-1", title: "海岸", sourceFileName: "demo.zip" }])
  }
  if (name === "BookOrganizationDialog") {
    const { useBookOrganization } = await import("@/composables/use-book-organization")
    useBookOrganization("comic").openDialog()
  }
  if (name === "TagOrganizationDialog" || name === "AIOrganizationConfirmDialog") {
    const { useTagOrganization } = await import("@/composables/use-tag-organization")
    if (name === "TagOrganizationDialog") useTagOrganization().openAll()
    else useTagOrganization().openSelected([movies[0]!.id], movies[0]!.title)
  }
  if (name === "AgentSelectionDialog") {
    const { showRecentSelections } = await import("@/composables/use-agent-selection")
    showRecentSelections()
  }
  if (name === "DesktopReloadMenu") document.body.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, clientX: 20, clientY: 20 }))
}
