import { defineComponent, h } from "vue"
import { ComicBook, Unicorn } from "@/components/jav-library/sidebar-library-icons"
import type { ControlSpecimen } from "../types"
import { icons, colors } from "./assets"

const common = {
  status: "active", reuseScope: "shared", platform: "all", verificationStatus: "verified",
  specCompliance: "pending-review", states: ["default"], stageMinWidth: 140,
} satisfies Partial<ControlSpecimen>

const custom = Object.entries({ ComicBook, Unicorn }).map(([name, component]) => ({
  name, component, usedIn: ["src/components/jav-library/AppSidebar.vue"],
}))

export const ICON_SPECIMENS = [...custom, ...icons].map(({ name, component, usedIn }): ControlSpecimen => {
  const local = custom.some(item => item.name === name)
  const family = local ? "sidebar" : "lucide"
  return {
    ...common, id: "icon." + family + "." + name.toLowerCase(), section: "typography",
    title: name, subtitle: family, symbolName: name, group: local ? "侧栏自绘图标" : "Lucide 图标",
    variantLabel: "size-4", implementationKind: "component", reuseNote: local ? "媒体库导航" : "Lucide 线性图标",
    sourceFile: local ? "src/components/jav-library/sidebar-library-icons.ts" : "package.json",
    usedIn, component: defineComponent({ inheritAttrs: false, setup: () => () => h(component, { class: "size-4" }) }),
  }
})

export const COLOR_SPECIMENS = colors.map((name): ControlSpecimen => ({
  ...common, id: "token.color." + name.slice(2), section: "surfaces", group: "语义色变量",
  title: name, subtitle: "var(" + name + ")", symbolName: name, variantLabel: "--color-" + name.slice(2),
  implementationKind: "token", reuseNote: "跟随当前预览主题", sourceFile: "src/style.css", usedIn: ["src/style.css"],
  component: defineComponent({
    inheritAttrs: false,
    setup: () => () => h("div", { class: "h-5 w-24 rounded-md ring-1 ring-border", style: { background: "var(" + name + ")" } }),
  }),
}))
