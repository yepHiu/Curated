import { createApp, nextTick } from "vue"
import "@fontsource-variable/noto-sans/wght.css"
import "@fontsource-variable/noto-sans-jp/wght.css"
import "@fontsource-variable/outfit/wght.css"
import "vue-sonner/style.css"
import "@/style.css"
import { i18n, ensureLocaleMessages, syncHtmlLang } from "@/i18n"
import { MODULE_SPECIMENS } from "./catalog"
import { isolatePreview } from "./catalog/environment"
import { OVERLAY_SPECIMENS } from "./registry/overlays"

// Reka controls own their document's focus, portal, scroll lock and pointer handling.
async function mountPreview(frame: Element) {
  const params = new URLSearchParams(location.hash.slice(1))
  const match = (item: typeof OVERLAY_SPECIMENS[number]) => item.isOverlay && item.id === params.get("id")
  const product = MODULE_SPECIMENS.find(match)
  const specimen = product ?? OVERLAY_SPECIMENS.find(match) ?? (await import("./registry/business")).BUSINESS_SPECIMENS.find(match)
  if (!specimen) throw new Error("未知浮层")
  const lang = params.get("locale")
  const locale = lang === "en" || lang === "ja" ? lang : "zh-CN"
  const interactive = params.has("try")
  document.body.inert = !interactive
  document.documentElement.classList.toggle("dark", params.get("theme") === "dark")
  syncHtmlLang(locale)
  await ensureLocaleMessages(locale)
  i18n.global.locale.value = locale
  if (product?.sourceFile.startsWith("src/desktop-connection/")) {
    const { connectionMessages } = await import("@/desktop-connection/messages")
    i18n.global.setLocaleMessage(locale, connectionMessages[locale])
  }
  if (product) await isolatePreview(product.platform === "desktop", locale)
  const demo = product ? await (await import("./catalog/mount")).productApp(product, interactive) : undefined
  const app = demo?.app ?? createApp(specimen.component, { ...specimen.props, interactive, resetKey: 0 })
  let failed = false
  app.config.errorHandler = error => {
    console.error(specimen.id, error)
    failed = true
    frame.dispatchEvent(new Event("preview-failed"))
  }
  app.use(i18n).mount("#preview")
  await demo?.expand()
  await nextTick()
  if (failed) return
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
  void mountPreview(frame).catch(error => {
    console.error(error)
    frame.dispatchEvent(new Event("preview-failed"))
  })
}
