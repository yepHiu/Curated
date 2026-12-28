import type { Component } from "vue"

export type ControlSectionId =
  | "typography"
  | "surfaces"
  | "primitives"
  | "overlays"
  | "business"

export type SpecimenStateId =
  | "default"
  | "hover"
  | "focus"
  | "active"
  | "selected"
  | "disabled"
  | "loading"
  | "empty"
  | "error"
  | "restricted"
  | "confirm"

export type BoardThemeMode = "light" | "dark"
export type BoardLocale = "zh-CN" | "en" | "ja"
export type BoardWidthPreset = "auto" | 320 | 375 | 448 | 640 | 768 | 1024

export type ImplementationKind = "component" | "style-class" | "token" | "local-variant"
export type ReuseScope = "shared" | "local-exception"
export type SpecimenPlatform = "all" | "web" | "desktop"
export type VerificationStatus = "verified" | "pending-env"
export type SpecCompliance = "compliant" | "diff-pending" | "pending-review"

export interface ControlSectionMeta {
  id: ControlSectionId
  title: string
  subtitle: string
  plannedPhase: string
}

export interface SpecimenRenderProps {
  state: SpecimenStateId
  interactive: boolean
  containerWidth: BoardWidthPreset
  locale: BoardLocale
  theme: BoardThemeMode
  resetKey: number
}

export interface ControlSpecimen {
  /** 全局唯一稳定标识；改名、排序、移动文件不得变更 */
  id: string
  status: "active"
  section: ControlSectionId
  /** 同分区内分组标题 */
  group: string
  /** 可读显示名（外置常驻标注） */
  title: string
  /** 区分同组样例的变体、尺寸或状态说明 */
  subtitle: string
  /** 组件名或样式/令牌名 */
  symbolName: string
  /** 变体说明（如 variant=outline · size=default） */
  variantLabel: string
  /** 尺寸说明（可选） */
  sizeLabel?: string
  /** 复用范围说明（通用 vs 页面局部例外） */
  reuseScope: ReuseScope
  reuseNote: string
  implementationKind: ImplementationKind
  /** 仓库相对路径，禁止本机绝对路径 */
  sourceFile: string
  /** 使用位置（仓库相对路径列表） */
  usedIn: string[]
  platform: SpecimenPlatform
  platformNote?: string
  verificationStatus: VerificationStatus
  specCompliance: SpecCompliance
  specNote?: string
  /** 该样例支持切换/检查的状态 */
  states: SpecimenStateId[]
  /** 默认展示的状态 */
  defaultState?: SpecimenStateId
  /** 搜索关键词补充 */
  keywords?: string[]
  /** 默认容器宽预设（px 或 auto） */
  defaultWidth?: BoardWidthPreset
  /** 卡片舞台推荐最小宽度（CSS px） */
  stageMinWidth?: number
  /** 卡片舞台推荐最小高度（CSS px，常用于浮层同屏展开） */
  stageMinHeight?: number
  /** 是否为浮层类样例（静态展开使用 overlayHostContext） */
  isOverlay?: boolean
  /** 直接引用产品唯一实现的渲染组件 */
  component: Component
  /** 传给渲染包装的固定标识数据（不含业务副本样式） */
  props?: Record<string, unknown>
}

export interface DeprecatedSpecimen {
  id: string
  status: "deprecated"
  title: string
  formerPurpose: string
  deprecatedAt: string
  deprecatedReason: string
  replacedById?: string
  formerSourceFile?: string
}

export type CoverageClassification = "covered" | "deduped" | "excluded" | "pending"

export interface CoverageEntry {
  /** 源码模块或目录的仓库相对路径 */
  path: string
  section: ControlSectionId
  name: string
  classification: CoverageClassification
  /** covered 或 deduped 时关联的稳定样例 ID */
  specimenIds: string[]
  /** excluded 或 pending 时填写说明 */
  reason?: string
}

export interface CoverageSummaryRow {
  section: ControlSectionId
  title: string
  expected: number
  covered: number
  missing: number
  pendingEnv: number
  excluded: number
  pendingInventory: number
  renderFailed: number
}

export interface SpecimenReferenceContext {
  state: SpecimenStateId
  theme: BoardThemeMode
  locale: BoardLocale
  containerWidth: BoardWidthPreset
  measuredWidthPx?: number
}

export interface CatalogValidationIssue {
  code:
    | "duplicate-id"
    | "reused-deprecated-id"
    | "invalid-source-path"
    | "invalid-used-in-path"
    | "missing-specimen-ref"
    | "missing-exclude-reason"
    | "invalid-replaced-by"
  targetId: string
  message: string
}

export const BOARD_SECTIONS: ControlSectionMeta[] = [
  {
    id: "typography",
    title: "文字、字符与图标",
    subtitle: "字级、字重、行高、中英日混排、数值标点与图标",
    plannedPhase: "Phase 2",
  },
  {
    id: "surfaces",
    title: "颜色与表面",
    subtitle: "语义色、边框、圆角、阴影、Liquid Glass 与焦点样式",
    plannedPhase: "Phase 2",
  },
  {
    id: "primitives",
    title: "基础控件",
    subtitle: "src/components/ui 非浮层组件与实际变体、尺寸、状态",
    plannedPhase: "Phase 2",
  },
  {
    id: "overlays",
    title: "浮层与反馈",
    subtitle: "弹窗、菜单、气泡、选择器、提示、骨架、空态与错误态",
    plannedPhase: "Phase 3",
  },
  {
    id: "business",
    title: "业务组合与局部样式",
    subtitle: "页面局部变体样板已接入；其余业务目录将在 Phase 4 全量反查收敛",
    plannedPhase: "Phase 4",
  },
]
