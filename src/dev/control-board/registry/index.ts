import { MODULE_SPECIMENS } from "../catalog"
import { VARIANT_SPECIMENS } from "./variants"
import { ICON_SPECIMENS, COLOR_SPECIMENS } from "./visual-assets"
import { COVERAGE_MANIFEST } from "../coverage-manifest"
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
  ...MODULE_SPECIMENS,
]

for (const specimen of BOARD_SPECIMENS) {
  const source = specimen.sourceFile.split("/").at(-1)?.replace(/\.vue$/, "")
  if (source && usages[source]?.length) specimen.usedIn = usages[source]!
  else if (specimen.sourceFile.startsWith("src/views/") || source === "AppShell") specimen.usedIn = ["src/router/index.ts"]
  else if (source === "ConnectionPage") specimen.usedIn = ["src/desktop-connection/main.ts"]
  else if (source === "DesktopPlayer") specimen.usedIn = ["src/desktop-player/main.ts"]
}

for (const entry of COVERAGE_MANIFEST) {
  if (entry.classification !== "deduped") continue
  for (const id of entry.specimenIds) {
    const item = BOARD_SPECIMENS.find(candidate => candidate.id === id)
    if (item && !item.usedIn.includes(entry.path)) item.usedIn = [...item.usedIn, entry.path]
  }
}
