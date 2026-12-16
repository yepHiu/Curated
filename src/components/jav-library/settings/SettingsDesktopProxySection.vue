<script setup lang="ts">
import { onMounted, onUnmounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { Monitor, Settings2 } from "lucide-vue-next"
import type { DesktopProxyStatus } from "../../../../electron/desktop-contract"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import SettingsHint from "./SettingsHint.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"

const { t } = useI18n()
const readStatus = window.javLibrary?.getDesktopProxyStatus
const openSettings = window.javLibrary?.openDesktopProxySettings
const status = ref<DesktopProxyStatus>()
const readFailed = ref(false)
const openFailed = ref(false)
const opening = ref(false)
const modeLabels = {
  direct: "settings.proxyModeDirect",
  manual: "settings.proxyModeManual",
  system: "settings.proxyModeSystem",
}

// 保存通知不包含设置内容，只重新读取主进程提供的模式摘要。
async function refresh() {
  if (!readStatus) return
  try {
    status.value = await readStatus()
    readFailed.value = false
  } catch {
    readFailed.value = true
  }
}

async function edit() {
  if (!openSettings || opening.value) return
  opening.value = true
  openFailed.value = false
  try { await openSettings() }
  catch { openFailed.value = true }
  finally { opening.value = false }
}

let unsubscribe: (() => void) | undefined
onMounted(() => {
  if (!readStatus || !openSettings) return
  unsubscribe = window.javLibrary?.onDesktopProxyChanged?.(refresh)
  void refresh()
})
onUnmounted(() => unsubscribe?.())
</script>

<template>
  <Card v-if="readStatus && openSettings" class="gap-2" data-desktop-proxy>
    <CardHeader class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-2.5 pb-0">
      <span class="flex size-9 items-center justify-center rounded-lg border border-primary/25 bg-primary/10 text-primary" aria-hidden="true">
        <Monitor class="size-[1.15rem]" />
      </span>
      <CardTitle class="flex min-w-0 flex-wrap items-center gap-2 text-lg tracking-tight">
        <SettingsHint :text="t('settings.desktopProxy.hint')"><span>{{ t('settings.desktopProxy.title') }}</span></SettingsHint>
        <SettingsScopeBadge scope="desktop" />
      </CardTitle>
    </CardHeader>
    <CardContent class="pt-0">
      <div class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border/50 bg-muted/5 p-4">
        <div class="min-w-0 flex-1 basis-48 space-y-1" aria-live="polite">
          <p class="text-sm font-semibold">{{ t('settings.desktopProxy.active') }}</p>
          <p v-if="readFailed" class="text-sm text-destructive" role="alert">{{ t('settings.desktopProxy.loadError') }}</p>
          <template v-else-if="status">
            <p class="text-sm text-muted-foreground">{{ t(modeLabels[status.active]) }}</p>
            <p v-if="status.restartRequired" class="text-xs text-muted-foreground" role="status">
              {{ status.active === status.saved ? t('settings.desktopProxy.restart') : t('settings.desktopProxy.pending', { mode: t(modeLabels[status.saved]) }) }}
            </p>
          </template>
          <p v-else class="text-sm text-muted-foreground">{{ t('common.loading') }}</p>
          <p v-if="openFailed" class="text-sm text-destructive" role="alert">{{ t('settings.desktopProxy.openError') }}</p>
        </div>
        <Button variant="outline" type="button" class="min-h-11 rounded-full pointer-fine:min-h-9" :disabled="opening" @click="edit">
          <Settings2 class="size-4" aria-hidden="true" />{{ t('settings.desktopProxy.edit') }}
        </Button>
      </div>
    </CardContent>
  </Card>
</template>
