<script setup lang="ts">
import { computed, getCurrentInstance, provide, ref, watch } from "vue"
import { I18nInjectionKey } from "vue-i18n"
import { overlayHostContextKey } from "@/lib/overlay-host-context"
import { createPreviewI18n, syncPreviewI18nLocale } from "./i18n-scope"
import type { BoardLocale, BoardThemeMode, BoardWidthPreset } from "./types"

const props = withDefaults(
  defineProps<{
    theme: BoardThemeMode
    locale: BoardLocale
    containerWidth: BoardWidthPreset
    /** 浮层样例在非试用态下使用静态展开上下文 */
    isOverlay?: boolean
    /** 是否处于独立「试用」交互态 */
    interactive?: boolean
    /** 独立试用宿主容器（仅 interactive=true 且 isOverlay=true 时生效） */
    tryPortalTarget?: HTMLElement | null
    stageMinWidth?: number
    stageMinHeight?: number
  }>(),
  {
    isOverlay: false,
    interactive: false,
    tryPortalTarget: null,
    stageMinWidth: undefined,
    stageMinHeight: undefined,
  },
)

const stageRef = ref<HTMLElement | null>(null)
const previewI18n = createPreviewI18n(props.locale)

// 向下注入独立 i18n 实例，绝不改变全局 i18n / html.lang / localStorage。
// vue-i18n v9 在非 CE 模式下通过 app.__VUE_I18N_SYMBOL__ 读取注入实例，因此同时覆盖该 symbol。
provide(I18nInjectionKey, previewI18n)
const appI18nSymbol = (
  getCurrentInstance()?.appContext.app as { __VUE_I18N_SYMBOL__?: symbol } | undefined
)?.__VUE_I18N_SYMBOL__
if (appI18nSymbol) {
  provide(appI18nSymbol, previewI18n)
}

watch(
  () => props.locale,
  (nextLocale) => {
    void syncPreviewI18nLocale(previewI18n, nextLocale).catch(() => {
      // 离线/单测环境无法拉取词典时保持局部 locale 回退，不触发未捕获异常
    })
  },
  { immediate: true },
)

const portalTo = computed<HTMLElement | string | undefined>(() => {
  if (props.interactive && props.tryPortalTarget) return props.tryPortalTarget
  if (props.isOverlay && stageRef.value) return stageRef.value
  return undefined
})

const staticPreview = computed(() => props.isOverlay && !props.interactive)

provide(overlayHostContextKey, {
  portalTo,
  staticPreview,
})

const themeClass = computed(() =>
  props.theme === "dark" ? "board-theme-dark dark" : "board-theme-light",
)

const containerStyle = computed(() => {
  const style: Record<string, string> = {
    containerType: "inline-size",
  }
  if (props.containerWidth !== "auto") {
    style.width = `${props.containerWidth}px`
  } else if (props.stageMinWidth) {
    style.minWidth = `${props.stageMinWidth}px`
  }
  if (props.isOverlay && !props.interactive) {
    style.minHeight = `${props.stageMinHeight ?? 260}px`
  } else if (props.stageMinHeight) {
    style.minHeight = `${props.stageMinHeight}px`
  }
  return style
})
</script>

<template>
  <div
    ref="stageRef"
    :data-board-theme="theme"
    :data-board-locale="locale"
    :data-board-overlay-stage="isOverlay && !interactive ? 'static' : undefined"
    :lang="locale"
    :class="[
      themeClass,
      'relative rounded-xl border border-border bg-background text-foreground font-sans transition-colors',
      isOverlay && !interactive ? 'board-overlay-stage overflow-hidden p-4' : 'p-4',
    ]"
    :style="containerStyle"
    @pointerdown.stop
  >
    <slot :portal-target="portalTo" />
  </div>
</template>

<style scoped>
.board-overlay-stage {
  /* 建立 CSS containing block，确保内部 fixed 浮层与遮罩仅约束在当前样例舞台内，不覆盖整张画板 */
  transform: translateZ(0);
  isolation: isolate;
}
</style>
