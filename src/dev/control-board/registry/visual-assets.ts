import { defineComponent, h } from "vue"
import { ComicBook, Unicorn } from "@/components/jav-library/sidebar-library-icons"
import type { ControlSpecimen } from "../types"
import IconSetSample from "../samples/IconSetSample.vue"
import { icons, colors } from "./assets"

const common = {
  status: "active", reuseScope: "shared", platform: "all", verificationStatus: "verified",
  specCompliance: "pending-review", states: ["default"], stageMinWidth: 140,
} satisfies Partial<ControlSpecimen>

const custom = Object.entries({ ComicBook, Unicorn }).map(([name, component]) => ({
  name, component, usedIn: ["src/components/jav-library/AppSidebar.vue"],
}))

const individualIcons = [...custom, ...icons].map(({ name, component, usedIn }): ControlSpecimen => {
  const local = custom.some(item => item.name === name)
  const family = local ? "sidebar" : "lucide"
  return {
    ...common, stageMinHeight: 40, id: "icon." + family + "." + name.toLowerCase(), section: "icons",
    title: name, subtitle: family, symbolName: name, group: local ? "侧栏自绘图标" : "Lucide 图标",
    variantLabel: "size-4", implementationKind: "component", reuseNote: local ? "媒体库导航" : "Lucide 线性图标",
    sourceFile: local ? "src/components/jav-library/sidebar-library-icons.ts" : "package.json",
    usedIn, component: defineComponent({ inheritAttrs: false, setup: () => () => h(component, { class: "size-4" }) }),
  }
})

export const ICON_SPECIMENS: ControlSpecimen[] = [
  {
    id: "typo.icons.lucide-set",
    status: "active",
    section: "icons",
    group: "常用图标对照",
    title: "常用 Lucide 图标",
    subtitle: "size-4 · 线性轮廓",
    symbolName: "lucide-vue-next",
    variantLabel: "16 CSS px 代表性图标",
    reuseScope: "shared",
    reuseNote: "全站统一图标库",
    implementationKind: "component",
    sourceFile: "package.json",
    usedIn: ["src/layouts/AppShell.vue"],
    platform: "all",
    verificationStatus: "verified",
    specCompliance: "pending-review",
    states: ["default"],
    keywords: ["图标", "icon", "lucide"],
    stageMinWidth: 968,
    component: IconSetSample,
  },
  ...individualIcons,
]

function colorGroup(name: string) {
  if (name.startsWith("--sidebar")) return "侧栏"
  if (name.startsWith("--chart-")) return "图表"
  if (/^--(success|warning|danger|info|destructive)/.test(name)) return "状态与反馈"
  if (/^--(border|input|ring)/.test(name)) return "边框与焦点"
  if (/^--(primary|secondary|accent)/.test(name)) return "主色、次色与强调色"
  return "背景、表面与文字"
}

export const COLOR_SPECIMENS = colors.map((name): ControlSpecimen => ({
  ...common, stageMinHeight: 52, id: "token.color." + name.slice(2), section: "surfaces", group: colorGroup(name), keywords: ["语义色", "色板"],
  title: name, subtitle: "var(" + name + ")", symbolName: name, variantLabel: "--color-" + name.slice(2),
  implementationKind: "token", reuseNote: "跟随当前预览主题", sourceFile: "src/style.css", usedIn: ["src/style.css"],
  component: defineComponent({
    inheritAttrs: false,
    setup: () => () => h("div", { class: "h-7 w-28 rounded-md ring-1 ring-border", style: { background: "var(" + name + ")" } }),
  }),
}))
