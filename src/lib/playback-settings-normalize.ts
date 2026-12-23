import type { HardwareEncoderPreference } from "@/api/types"

const HARDWARE_ENCODER_OPTIONS: readonly HardwareEncoderPreference[] = [
  "auto",
  "amf",
  "qsv",
  "vaapi",
  "nvenc",
  "videotoolbox",
  "software",
]

/** 与后端 `config.NormalizeHardwareEncoderPreference` 对齐，避免非法值搞乱 Select / 比较逻辑 */
export function normalizeHardwareEncoderPreference(
  raw: string | undefined | null,
): HardwareEncoderPreference {
  const v = (raw ?? "auto").trim().toLowerCase()
  return (HARDWARE_ENCODER_OPTIONS as readonly string[]).includes(v)
    ? (v as HardwareEncoderPreference)
    : "auto"
}

/** Follow the Server OS even when the browser or Desktop runs on a different platform. */
export function hardwareEncoderOptions(platform: string | undefined, current: HardwareEncoderPreference) {
  const byPlatform: Record<string, readonly HardwareEncoderPreference[]> = {
    windows: ["nvenc", "qsv", "amf"],
    linux: ["qsv", "vaapi"],
    darwin: ["videotoolbox"],
  }
  const supported = platform ? byPlatform[platform] : undefined
  return HARDWARE_ENCODER_OPTIONS.filter((key) =>
    key === current || key === "auto" || key === "software" ||
    (supported ? supported.includes(key) : key !== "vaapi"),
  )
}
