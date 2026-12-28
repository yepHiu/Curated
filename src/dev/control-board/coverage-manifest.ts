import type { CoverageEntry } from "./types"

/**
 * 全库反向盘点清单（Phase 0–3 状态）：
 * - src/components/ui/ 全部 26 个受跟踪组件目录已完成 100% 核对与登记（本地空目录 glass 不入 Git，其样式由 src/style.css 表面分区覆盖）。
 * - 业务与 Desktop 目录如实标记为 pending，将在 Phase 4 分 5 批反查收敛，严禁虚报全覆盖。
 */
export const COVERAGE_MANIFEST: CoverageEntry[] = [
  // 分区 1–2：样式与令牌
  { path: "src/style.css", section: "surfaces", name: "全局主题令牌与 Liquid Glass", classification: "covered", specimenIds: ["typo.scale.hierarchy", "typo.brand.curated", "token.color.semantic-palette", "token.surface.radii-shadow", "surface.glass.materials"] },

  // 分区 3：基础控件（非浮层）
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

  // 分区 4：浮层与反馈
  { path: "src/components/ui/dialog", section: "overlays", name: "Dialog / DialogScrollContent", classification: "covered", specimenIds: ["ui.dialog.default", "ui.dialog.scroll"] },
  { path: "src/components/ui/dropdown-menu", section: "overlays", name: "DropdownMenu", classification: "covered", specimenIds: ["ui.dropdown-menu.default"] },
  { path: "src/components/ui/context-menu", section: "overlays", name: "ContextMenu", classification: "covered", specimenIds: ["ui.context-menu.default"] },
  { path: "src/components/ui/popover", section: "overlays", name: "Popover", classification: "covered", specimenIds: ["ui.popover.default"] },
  { path: "src/components/ui/select", section: "overlays", name: "Select", classification: "covered", specimenIds: ["ui.select.default"] },
  { path: "src/components/ui/sonner", section: "overlays", name: "Toaster (vue-sonner)", classification: "covered", specimenIds: ["ui.sonner.toaster"] },
  { path: "src/components/ui/skeleton", section: "overlays", name: "Skeleton", classification: "covered", specimenIds: ["ui.skeleton.default"] },
  { path: "src/components/ui/empty", section: "overlays", name: "Empty", classification: "covered", specimenIds: ["ui.empty.default"] },

  // 分区 5：已接入的单一实现样板 + Phase 4 待反查收敛目录
  { path: "src/components/jav-library/MovieDeleteConfirmDialog.vue", section: "business", name: "MovieDeleteConfirmDialog（局部取消按钮样板）", classification: "covered", specimenIds: ["movie.delete-dialog.trash", "movie.delete-dialog.permanent", "movie.delete-dialog.cancel"] },
  { path: "src/components/jav-library", section: "business", name: "业务组件全量目录", classification: "pending", specimenIds: [], reason: "待 Phase 4A–4D 分批反查与薄解耦接入" },
  { path: "src/views", section: "business", name: "路由视图目录", classification: "pending", specimenIds: [], reason: "待 Phase 4 核对内联控件与页面局部覆盖" },
  { path: "src/components/notification-center", section: "business", name: "通知中心组件", classification: "pending", specimenIds: [], reason: "待 Phase 4D 接入" },
  { path: "src/desktop-connection", section: "business", name: "Desktop 连接与代理设置界面", classification: "pending", specimenIds: [], reason: "待 Phase 4E 接入并在 desktop-test 环境实测" },
  { path: "src/desktop-player", section: "business", name: "Desktop 独立播放器界面", classification: "pending", specimenIds: [], reason: "待 Phase 4E 接入并在 desktop-test 环境实测" },
]
