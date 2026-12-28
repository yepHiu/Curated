import type { CoverageEntry } from "./types"

/**
 * 全库反向盘点清单（Phase 2：先完成分区 1–3 非浮层基础控件登记；Phase 3 补齐浮层 UI 与业务目录状态）。
 */
export const COVERAGE_MANIFEST: CoverageEntry[] = [
  { path: "src/style.css", section: "surfaces", name: "全局主题令牌与 Liquid Glass", classification: "covered", specimenIds: ["typo.scale.hierarchy", "typo.brand.curated", "token.color.semantic-palette", "token.surface.radii-shadow", "surface.glass.materials"] },
  { path: "src/components/ui/glass", section: "surfaces", name: "ui/glass（空目录）", classification: "excluded", specimenIds: [], reason: "目录当前为空；玻璃材质统一定义在 src/style.css，已由 surface.glass.materials 覆盖" },
  { path: "src/components/ui/button", section: "primitives", name: "Button", classification: "covered", specimenIds: ["ui.button.default.default", "ui.button.secondary.default", "ui.button.outline.default", "ui.button.destructive.default", "ui.button.ghost.default", "ui.button.link.default", "ui.button.outline.icon", "ui.button.ghost.icon-sm", "ui.button.secondary.icon-lg"] },
  { path: "src/components/ui/input", section: "primitives", name: "Input", classification: "covered", specimenIds: ["ui.input.default"] },
  { path: "src/components/ui/label", section: "primitives", name: "Label", classification: "covered", specimenIds: ["ui.label.default"] },
  { path: "src/components/ui/field", section: "primitives", name: "Field", classification: "covered", specimenIds: ["ui.field.vertical"] },
  { path: "src/components/ui/checkbox", section: "primitives", name: "Checkbox", classification: "covered", specimenIds: ["ui.checkbox.default"] },
  { path: "src/components/ui/switch", section: "primitives", name: "Switch", classification: "covered", specimenIds: ["ui.switch.default"] },
  { path: "src/components/ui/slider", section: "primitives", name: "Slider", classification: "covered", specimenIds: ["ui.slider.default"] },
  { path: "src/components/ui/toggle", section: "primitives", name: "Toggle", classification: "covered", specimenIds: ["ui.toggle.variants"] },
  { path: "src/components/ui/badge", section: "primitives", name: "Badge", classification: "covered", specimenIds: ["ui.badge.variants"] },
  { path: "src/components/ui/tabs", section: "primitives", name: "Tabs", classification: "covered", specimenIds: ["ui.tabs.default"] },
  { path: "src/components/ui/card", section: "primitives", name: "Card", classification: "covered", specimenIds: ["ui.card.default"] },
  { path: "src/components/ui/avatar", section: "primitives", name: "Avatar", classification: "covered", specimenIds: ["ui.avatar.sizes"] },
  { path: "src/components/ui/alert", section: "primitives", name: "Alert", classification: "covered", specimenIds: ["ui.alert.variants"] },
  { path: "src/components/ui/progress", section: "primitives", name: "Progress", classification: "covered", specimenIds: ["ui.progress.default"] },
  { path: "src/components/ui/separator", section: "primitives", name: "Separator", classification: "covered", specimenIds: ["ui.separator.orientations"] },
  { path: "src/components/ui/collapsible", section: "primitives", name: "Collapsible", classification: "covered", specimenIds: ["ui.collapsible.default"] },
  { path: "src/components/ui/carousel", section: "primitives", name: "Carousel", classification: "covered", specimenIds: ["ui.carousel.default"] },
  { path: "src/components/ui/scroll-area", section: "primitives", name: "ScrollArea", classification: "covered", specimenIds: ["ui.scroll-area.default"] },
]
