<script setup lang="ts">
import { computed, getCurrentInstance, provide, watch } from "vue"
import { I18nInjectionKey } from "vue-i18n"
import { createPreviewI18n, syncPreviewI18nLocale } from "./i18n-scope"
import type { BoardLocale, BoardThemeMode, BoardWidthPreset } from "./types"

const props = withDefaults(
  defineProps<{
    theme: BoardThemeMode
    locale: BoardLocale
    containerWidth: BoardWidthPreset
    staticAsset?: boolean
    connection?: boolean
    fullWidth?: boolean
    stageMinWidth?: number
    stageMinHeight?: number
  }>(),
  {
    stageMinWidth: undefined,
    stageMinHeight: undefined,
  },
)

// Individual icons and color tokens contain no localized text.
if (!props.staticAsset) {
  const previewI18n = createPreviewI18n(props.locale, props.connection)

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
}

const themeClass = computed(() =>
  props.theme === "dark" ? "board-theme-dark dark" : "board-theme-light",
)

const containerStyle = computed(() => {
  const style: Record<string, string> = {
    containerType: "inline-size",
    colorScheme: props.theme,
  }
  if (props.containerWidth !== "auto") {
    style.width = `${props.containerWidth}px`
  } else if (props.stageMinWidth) {
    style.width = `${props.stageMinWidth}px`
  }
  if (props.stageMinHeight) style.minHeight = props.stageMinHeight + "px"
  return style
})
</script>

<template>
  <div
    :data-board-theme="theme"
    :data-board-locale="locale"
    :lang="locale"
    :class="themeClass"
    class="relative flex items-center justify-center overflow-auto px-4 py-3 font-sans text-foreground"
    :style="containerStyle"
    data-board-scroll-inner
  >
    <div data-board-content class="min-w-0 max-w-full" :class="{ 'w-full': fullWidth }"><slot /></div>
  </div>
</template>
