<script setup lang="ts">
import { onErrorCaptured, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { RouterView } from "vue-router"
import AppFaultState from "@/components/AppFaultState.vue"
import { Toaster } from "@/components/ui/sonner"
import DesktopReloadMenu from "@/components/jav-library/DesktopReloadMenu.vue"
import { useMobileViewport } from "@/composables/use-mobile-viewport"
import { useTheme } from "@/composables/use-theme"
import { syncHtmlLang } from "@/i18n"
import { persistLocale, type SupportedLocale } from "@/lib/locale-storage"

useMobileViewport()
const { resolvedMode } = useTheme()

const { locale, t } = useI18n()
const appFault = ref(false)
const isDesktop = Boolean(window.javLibrary)

watch(
  locale,
  (l) => {
    persistLocale(l as SupportedLocale)
    syncHtmlLang(l as SupportedLocale)
  },
  { immediate: true },
)

onErrorCaptured((err, _instance, info) => {
  console.error("[App] captured routed subtree error", err, info)
  appFault.value = true
  return false
})

function reloadApp() {
  window.location.reload()
}
</script>

<template>
  <div class="desktop-fallback-titlebar" aria-hidden="true" />
  <AppFaultState v-if="appFault" @reload="reloadApp" />
  <RouterView v-else />
  <Toaster :theme="resolvedMode" />
  <DesktopReloadMenu v-if="isDesktop" :label="t('common.reload')" />
</template>
