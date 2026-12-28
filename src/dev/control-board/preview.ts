import { createApp, nextTick } from "vue"
import "@fontsource-variable/noto-sans/wght.css"
import "@fontsource-variable/noto-sans-jp/wght.css"
import "@fontsource-variable/outfit/wght.css"
import "vue-sonner/style.css"
import "@/style.css"
import { i18n, ensureLocaleMessages, syncHtmlLang } from "@/i18n"
import { OVERLAY_SPECIMENS } from "./registry/overlays"

// Reka controls own their document's focus, portal, scroll lock and pointer handling.
// This entry deliberately installs no router, application bootstrap or service adapters.
async function mountPreview(frame: Element) {
  const params = new URLSearchParams(location.hash.slice(1))
  const match = (item: typeof OVERLAY_SPECIMENS[number]) => item.isOverlay && item.id === params.get("id")
  const specimen = OVERLAY_SPECIMENS.find(match) ?? (await import("./registry/business")).BUSINESS_SPECIMENS.find(match)
  if (!specimen) throw new Error("未知浮层")
  const lang = params.get("locale")
  const locale = lang === "en" || lang === "ja" ? lang : "zh-CN"
  const interactive = params.has("try")
  document.body.inert = !interactive
  document.documentElement.classList.toggle("dark", params.get("theme") === "dark")
  syncHtmlLang(locale)
  await ensureLocaleMessages(locale)
  i18n.global.locale.value = locale
  const app = createApp(specimen.component, { ...specimen.props, interactive, resetKey: 0 })
  app.config.errorHandler = () => frame.dispatchEvent(new Event("preview-failed"))
  app.use(i18n).mount("#preview")
  await nextTick()
  if (interactive) {
    document.querySelector<HTMLElement>("#preview button, #preview [tabindex]")?.focus({ preventScroll: true })
    window.addEventListener("keydown", event => {
      if (event.key === "Escape" && !event.defaultPrevented && !document.querySelector('[data-state="open"][role]')) {
        frame.dispatchEvent(new Event("preview-exit"))
      }
    })
  }
  frame.dispatchEvent(new Event("preview-ready"))
}

const frame = window.frameElement
if (frame?.hasAttribute("data-board-preview")) {
  void mountPreview(frame).catch(() => frame.dispatchEvent(new Event("preview-failed")))
}
