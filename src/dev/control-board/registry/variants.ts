import { OVERLAY_SPECIMENS } from "./overlays"
import { PRIMITIVE_SPECIMENS } from "./primitives"
import type { ControlSpecimen } from "../types"

// Preserve existing comparison IDs while making each option independently addressable.
function option(parent: string, id: string, title: string, props: Record<string, string>, overrides: Partial<ControlSpecimen> = {}): ControlSpecimen {
  const original = [...PRIMITIVE_SPECIMENS, ...OVERLAY_SPECIMENS].find(item => item.id === parent)
  if (!original) throw new Error("找不到对照样例 " + parent)
  const variantLabel = Object.entries(props).map(([key, value]) => key + "=" + value).join(" · ")
  return {
    ...original, id, title, subtitle: original.symbolName + " · " + variantLabel, variantLabel,
    props: { ...original.props, ...props }, ...overrides,
  }
}

export const VARIANT_SPECIMENS = [
  ...["horizontal", "responsive"].map(orientation => option("ui.field.vertical", "ui.field." + orientation,
    orientation === "horizontal" ? "字段组合 · 横向" : "字段组合 · 响应式", { orientation }, { stageMinWidth: 524 })),
  ...["default", "outline"].flatMap(variant => ["sm", "default", "lg"].map(size => option("ui.toggle.variants",
    "ui.toggle." + variant + "." + size, "切换 · " + variant + " · " + size, { variant, size },
    { states: ["default", "selected", "disabled"], stageMinWidth: 210, sizeLabel: size }))),
  ...["default", "secondary", "destructive", "success", "warning", "danger", "info", "outline"].map(variant =>
    option("ui.badge.variants", "ui.badge." + variant, "徽标 · " + variant, { variant }, { stageMinWidth: 154 })),
  option("ui.alert.variants", "ui.alert.default", "提示 · 常规", { variant: "default" }, { states: ["default"] }),
  option("ui.alert.variants", "ui.alert.destructive", "提示 · 错误", { variant: "destructive" }, { states: ["error"] }),
  option("ui.empty.default", "ui.empty.media.default", "空态 · 透明图标底色", { variant: "default" }),
  option("ui.empty.default", "ui.empty.media.icon", "空态 · 带底图标", { variant: "icon" }),
]
