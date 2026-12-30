import { createApp, h, nextTick, reactive } from "vue"
import { Button } from "@/components/ui/button"
import type { ControlSpecimen } from "../types"
import { loadProduct } from "./index"

export async function productApp(item: ControlSpecimen, interactive: boolean) {
  const component = await loadProduct(item)
  const data = reactive({ ...item.props })
  const dialog = data.open === true
  if (dialog) data.open = !interactive
  const listeners: Record<string, (value: unknown) => void> = {}
  for (const key of Object.keys(data)) {
    listeners["onUpdate:" + key] = value => { data[key] = value }
  }
  if (dialog) listeners.onConfirm = () => { data.open = false }
  return createApp({
    mounted() {
      if (interactive) return
      void nextTick(() => {
        if (item.symbolName.endsWith("PathActions") || item.symbolName === "SettingsServerAddDialog") {
          document.querySelector<HTMLButtonElement>("#preview button")?.click()
        }
      })
    },
    render() {
      const slots = item.symbolName === "SettingsHint" ? { default: () => h("span", "显示偏好") } : {}
      return [dialog && interactive && !data.open && h(Button, { onClick: () => { data.open = true } }, () => item.title),
        h(component, { ...data, ...listeners }, slots)]
    },
  })
}
