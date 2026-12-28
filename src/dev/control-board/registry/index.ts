import { TYPOGRAPHY_SPECIMENS } from "./typography"
import { SURFACE_SPECIMENS } from "./surfaces"
import { PRIMITIVE_SPECIMENS } from "./primitives"
import type { ControlSpecimen } from "../types"

export const BOARD_SPECIMENS: ControlSpecimen[] = [
  ...TYPOGRAPHY_SPECIMENS,
  ...SURFACE_SPECIMENS,
  ...PRIMITIVE_SPECIMENS,
]
