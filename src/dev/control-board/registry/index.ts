import { VARIANT_SPECIMENS } from "./variants"
import { ICON_SPECIMENS, COLOR_SPECIMENS } from "./visual-assets"
import { usages } from "./usage"
import { BUSINESS_SPECIMENS } from "./business"
import { TYPOGRAPHY_SPECIMENS } from "./typography"
import { SURFACE_SPECIMENS } from "./surfaces"
import { PRIMITIVE_SPECIMENS } from "./primitives"
import { LOCAL_VARIANT_SPECIMENS, OVERLAY_SPECIMENS } from "./overlays"
import type { ControlSpecimen } from "../types"

export const BOARD_SPECIMENS: ControlSpecimen[] = [
  ...TYPOGRAPHY_SPECIMENS,
  ...COLOR_SPECIMENS,
  ...SURFACE_SPECIMENS,
  ...ICON_SPECIMENS,
  ...PRIMITIVE_SPECIMENS,
  ...OVERLAY_SPECIMENS,
  ...VARIANT_SPECIMENS,
  ...LOCAL_VARIANT_SPECIMENS,
  ...BUSINESS_SPECIMENS,
]

for (const specimen of BOARD_SPECIMENS) {
  const source = specimen.sourceFile.split("/").at(-1)?.replace(/\.vue$/, "")
  if (source && usages[source]?.length) specimen.usedIn = usages[source]!
}
