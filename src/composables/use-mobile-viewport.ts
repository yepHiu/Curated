import { onBeforeUnmount } from "vue"
import { useEventListener } from "@vueuse/core"

/** 弹窗会传送至 body，统一在根节点同步键盘上方的可视区域，保持虚拟列表的布局高度。 */
export function useMobileViewport() {
  const viewport = window.visualViewport
  if (!viewport) return
  const root = document.documentElement
  let frame = 0
  let revealFrame = 0

  /** 键盘收起或用户捏合缩放时恢复浏览器默认布局。 */
  function reset() {
    root.removeAttribute("data-viewport-reduced")
    root.style.removeProperty("--viewport-top")
    root.style.removeProperty("--viewport-height")
  }

  /** Safari 聚焦时可能同时平移视口，不能只减去键盘高度。 */
  function sync() {
    frame = 0
    cancelAnimationFrame(revealFrame)
    if (!viewport || viewport.scale !== 1 || viewport.height >= window.innerHeight - 1) {
      reset()
      return
    }
    root.setAttribute("data-viewport-reduced", "")
    root.style.setProperty("--viewport-top", viewport.offsetTop + "px")
    root.style.setProperty("--viewport-height", viewport.height + "px")
    // 等待弹窗按新高度重排，避免滚动锚定将焦点带回旧位置。
    revealFrame = requestAnimationFrame(revealField)
  }

  /** 只在焦点仍是文本控件时滚动，避免切换弹层时移动后台列表。 */
  function revealField() {
    const field = document.activeElement
    if (field instanceof HTMLElement && field.matches('input, textarea, [contenteditable="true"]')) {
      field.scrollIntoView({ block: "nearest", inline: "nearest" })
    }
  }

  /** 合并键盘动画中同一帧的平移和缩放通知。 */
  function schedule() {
    if (!frame) frame = requestAnimationFrame(sync)
  }

  useEventListener(viewport, "resize", schedule)
  useEventListener(viewport, "scroll", schedule)
  useEventListener(window, "resize", schedule)
  useEventListener(document, "focusin", schedule)
  sync()
  // 卸载时清理尚未提交的布局更新和全局变量。
  onBeforeUnmount(() => {
    cancelAnimationFrame(frame)
    cancelAnimationFrame(revealFrame)
    reset()
  })
}
