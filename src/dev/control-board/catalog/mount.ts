import { computed, createApp, h, nextTick, reactive, type App, type ComponentPublicInstance, type VNode } from "vue"
import { createMemoryHistory, createRouter, matchedRouteKey } from "vue-router"
import { Button } from "@/components/ui/button"
import { Tabs } from "@/components/ui/tabs"
import type { ControlSpecimen } from "../types"
import { loadProduct } from "./index"
import { wish } from "./media"
import { Play } from "lucide-vue-next"
import { prepareDemo, triggerDialog, triggeredDialogs } from "./demo-state"

async function installRoutes(app: App, name: string) {
  const names = ["control-board", "home", "library", "fc2", "favorites", "recent", "trash", "wishlist", "actors", "comics", "photos", "history",
    "insights", "curated-frames", "settings", "tasks", "player", "detail", "wishlist-detail", "comic-detail", "comic-reader",
    "photo-detail", "photo-viewer", "actor-detail", "task-detail"]
  const router = createRouter({ history: createMemoryHistory(), routes: names.map(name => ({
    name, path: "/" + name + "/:id?/:actorName?/:taskKey?", component: { render: () => null },
  })) })
  await router.push({ name, params: { id: wish.id, taskKey: "subtitle:demo" } })
  app.use(router)
  app.provide(matchedRouteKey, computed(() => router.currentRoute.value.matched[0]))
}

const expandTrigger = new Set(["ActorCurationDialog", "SettingsServerAddDialog", "BookCardContextMenu", "BookReaderSettingsMenu",
  "PlayerPlaybackSettingsMenu", "PlayerSubtitleMenu", "ImportMenu", "LibrarySpotlight", "NotificationCenter"])

export async function productApp(item: ControlSpecimen, interactive: boolean) {
  const { symbolName: name, id } = item
  if (name === "PreviewImageViewer") await import("@/components/jav-library/PreviewImageViewerInner.vue")
  const component = await loadProduct(item)
  const data = reactive({ ...item.props })
  await prepareDemo(name)
  const dialog = data.open === true
  if (dialog) data.open = !interactive
  const listeners: Record<string, (value: unknown) => void> = {}
  for (const key of Object.keys(data)) {
    listeners["onUpdate:" + key] = value => { data[key] = value }
  }
  if (name === "SettingsLibraryPathRemoveDialog" || name === "ComicDeleteConfirmDialog") listeners.onConfirm = () => { data.open = false }
  // Mirror the host's controlled values locally without persisting changes.
  const changes: Record<string, string> = {
    onChange: "enabled", onChangeTheme: "themePreference", onChangeLaunchAtLogin: "launchAtLogin",
    onChangeAutoLibraryWatch: "autoLibraryWatch", onChangeAutoActorProfileScrape: "autoActorProfileScrape",
    onSelectProvider: "metadataMovieProvider", onChangeOrganizeLibrary: "organizeLibrary", onChangeMaxBytes: "maxBytes",
  }
  for (const [event, field] of Object.entries(changes)) {
    if (field in data) listeners[event] = value => { data[field] = value }
  }
  if (name === "SettingsLibraryPathAddDialog") listeners.onSubmit = () => { data.open = false }
  if (name === "SettingsComicReaderSection") listeners.onPatchReader = patch => { data.reader = Object.assign({}, data.reader, patch) }
  if (name === "SettingsPhotoViewerSection") listeners.onPatchViewer = patch => { data.viewer = Object.assign({}, data.viewer, patch) }
  if (name === "LibraryFacetPickerPanel" || name === "LibraryTagFilterControl") {
    const field = name === "LibraryFacetPickerPanel" ? "selected" : "selectedTags"
    listeners.onClear = () => { data[field] = [] }
    listeners[field === "selected" ? "onToggle" : "onToggleTag"] = value => {
      const values = data[field]
      if (Array.isArray(values)) data[field] = values.includes(value) ? values.filter(v => v !== value) : [...values, value]
    }
  }
  let instance: ComponentPublicInstance | Element | null = null
  function activate() {
    if (triggeredDialogs.has(name)) return triggerDialog(name, instance)
    if (name.endsWith("PathActions") || expandTrigger.has(name)) document.querySelector<HTMLButtonElement>("#preview button")?.click()
  }
  const app = createApp({
    render() {
      const slots: Record<string, () => VNode> = {}
      if (name === "PlayerButton") slots.default = () => h(Play)
      if (name === "SettingsHint") slots.default = () => h("span", "显示偏好")
      if (name === "ActorProfileCard") slots.actions = () => h(Button, { variant: "outline" }, () => "合并")
      const product = h(component, { ...data, ...listeners, ref: (value: ComponentPublicInstance | Element | null) => { instance = value } }, slots)
      if (name === "CuratedFrameLibraryToolbar") return h(Tabs, { defaultValue: "timeline" }, () => product)
      return [dialog && interactive && !data.open && h(Button, { onClick: () => { data.open = true } }, () => item.title),
        interactive && triggeredDialogs.has(name) && h(Button, { onClick: activate }, () => item.title), product]
    },
  })
  if (!id.startsWith("settings.") || name === "SettingsPage") {
    const routes: Record<string, string> = { LibraryView: "trash", WishlistDetailView: "wishlist-detail", TaskDetailView: "task-detail",
      SettingsPage: "settings", ComicReader: "comic-reader", PhotoViewer: "photo-viewer", TaskCenterView: "tasks" }
    await installRoutes(app, routes[name] ?? "library")
  }
  async function expand() {
    if (interactive) return
    await nextTick()
    await activate()
  }
  return { app, expand }
}
