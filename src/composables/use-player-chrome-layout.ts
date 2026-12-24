import { computed, useTemplateRef, type ComponentPublicInstance, type Ref } from "vue"
import { useElementSize } from "@vueuse/core"

// 从外层可用空间计算，避免移动控件后反过来改变判断条件。
export function usePlayerChromeLayout(
  viewport: Readonly<Ref<HTMLElement | null | undefined>>,
  aspect: Readonly<Ref<number | undefined>>,
  centeredVideo = false,
) {
  const header = useTemplateRef<ComponentPublicInstance>("playerHeader")
  const footer = useTemplateRef<HTMLElement>("playerFooter")
  const { width, height } = useElementSize(viewport)
  const { height: headerHeight } = useElementSize(header, undefined, { box: "border-box" })
  const { height: footerHeight } = useElementSize(footer, undefined, { box: "border-box" })
  const outside = computed(() => {
    const ratio = aspect.value
    if (!ratio || !Number.isFinite(ratio) || ratio <= 0 || width.value <= 0 || !headerHeight.value || !footerHeight.value) return false
    // mpv 居中绘制，上下留白必须各自容纳对应栏。Web 可以分配不同的上下间距。
    const required = centeredVideo
      ? 2 * Math.max(headerHeight.value, footerHeight.value)
      : headerHeight.value + footerHeight.value
    return height.value - width.value / ratio >= required
  })
  return { outside, width, headerHeight, footerHeight }
}
