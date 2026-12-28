import { inject, type ComputedRef, type InjectionKey } from "vue"

/**
 * 画板等测试宿主可选注入的浮层渲染上下文。
 * 生产环境无提供方时返回 `undefined`，所有 UI 原语保持 100% 默认行为。
 */
export interface OverlayHostContext {
  /** 浮层内容 Teleport/Portal 的目标容器 */
  portalTo: ComputedRef<HTMLElement | string | undefined>
  /** 是否处于画板静态展开对照模式（关闭 modal 锁体与外部点击自动收起） */
  staticPreview: ComputedRef<boolean>
}

export const overlayHostContextKey: InjectionKey<OverlayHostContext> = Symbol("curated-overlay-host-context")

export function useOverlayHostContext(): OverlayHostContext | undefined {
  return inject(overlayHostContextKey, undefined)
}
