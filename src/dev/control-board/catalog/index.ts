import { defineAsyncComponent, type Component } from "vue"
import type { ControlSpecimen } from "../types"
import { settings } from "./settings"

const loaders = import.meta.glob<Component>([
  "/src/components/jav-library/settings/*.vue",
], { import: "default" })
const byName = new Map(Object.keys(loaders).map(path => [path.split("/").at(-1)!.slice(0, -4), path]))

export const MODULE_SPECIMENS = Object.entries({ ...settings }).flatMap(([group, examples]) =>
  examples.map(([id, title, symbolName, stageMinWidth, stageMinHeight, props]): ControlSpecimen => {
    const path = byName.get(symbolName)
    if (!path) throw new Error("未登记预览组件 " + symbolName)
    const sourceFile = path.slice(1)
    const desktop = /Desktop|^ConnectionPage|^Native|^SettingsServer/.test(symbolName)
    return {
      id, title, group, symbolName, sourceFile, section: "business", status: "active",
      subtitle: symbolName, variantLabel: title, implementationKind: "component", reuseScope: "local-exception",
      reuseNote: group, platform: desktop ? "desktop" : "all", specCompliance: "pending-review",
      platformNote: desktop ? "使用演示数据，需在桌面端复核。" : undefined,
      verificationStatus: desktop ? "pending-env" : "verified", states: ["default"],
      stageMinWidth, stageMinHeight, isOverlay: true, modulePreview: true, usedIn: [sourceFile], props,
      component: defineAsyncComponent(loaders[path]!),
    }
  }),
)

export async function loadProduct(item: ControlSpecimen) {
  return loaders["/" + item.sourceFile]!()
}
