/** 每批最多两行、20 项。极宽的图片单独占一行，图片过窄时仍限制 DOM 数量。 */
export function previewBatchStarts(width: number, height: number, ratios: readonly number[]): number[] {
  const limit = width || 300
  const starts = [0]
  let used = 0
  let row = 1
  for (const [i, ratio] of ratios.entries()) {
    const next = Math.min(limit, height * ratio)
    if (used && used + 12 + next > limit) {
      row++
      used = 0
    }
    if (row > 2 || i - starts[starts.length - 1]! >= 20) {
      starts.push(i)
      row = 1
      used = 0
    }
    used += (used ? 12 : 0) + next
  }
  return starts
}

let previewReturn: { key: string; index: number } | undefined

/** 仅从预览进入时保留一次焦点位置，独立于后续翻页写入的阅读进度。 */
export function rememberPreview(key: string, index: number) {
  previewReturn = { key, index }
}

export function takePreviewReturn(key: string) {
  const saved = previewReturn
  previewReturn = undefined
  return saved?.key === key ? saved.index : undefined
}
