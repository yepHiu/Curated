import { BUSINESS_SPECIMENS } from "./business"
import { TYPOGRAPHY_SPECIMENS } from "./typography"
import { SURFACE_SPECIMENS } from "./surfaces"
import { PRIMITIVE_SPECIMENS } from "./primitives"
import { LOCAL_VARIANT_SPECIMENS, OVERLAY_SPECIMENS } from "./overlays"
import type { ControlSpecimen } from "../types"

export const BOARD_SPECIMENS: ControlSpecimen[] = [
  ...TYPOGRAPHY_SPECIMENS,
  ...SURFACE_SPECIMENS,
  ...PRIMITIVE_SPECIMENS,
  ...OVERLAY_SPECIMENS,
  ...LOCAL_VARIANT_SPECIMENS,
  ...BUSINESS_SPECIMENS,
]
