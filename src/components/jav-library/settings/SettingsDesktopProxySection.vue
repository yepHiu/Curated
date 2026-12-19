<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { Monitor, LoaderCircle } from "lucide-vue-next"
import type { DesktopProxyPreferences, DesktopProxyStatus } from "../../../../electron/desktop-contract"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import DesktopProxyFields from "@/desktop-connection/DesktopProxyFields.vue"
import SettingsHint from "./SettingsHint.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"

const { t } = useI18n()
const readStatus = window.javLibrary?.getDesktopProxyStatus
const saveProxy = window.javLibrary?.saveDesktopProxy
const status = ref<DesktopProxyStatus>()
const draft = ref<DesktopProxyPreferences>({ proxyMode: "system", proxyUrl: "" })
const readFailed = ref(false)
const saving = ref(false)
const saveFailed = ref(false)
const dirty = computed(() => status.value && (draft.value.proxyMode !== status.value.proxyMode ||
  (draft.value.proxyMode === "manual" && draft.value.proxyUrl !== status.value.proxyUrl)))
const modeLabels = {
  direct: "settings.proxyModeDirect",
  manual: "settings.proxyModeManual",
  system: "settings.proxyModeSystem",
}

function apply(next: DesktopProxyStatus) {
  status.value = next
  draft.value = { proxyMode: next.proxyMode, proxyUrl: next.proxyUrl }
  readFailed.value = false
  saveFailed.value = false
}

async function refresh() {
  if (!readStatus) return
  try { apply(await readStatus()) }
  catch { readFailed.value = true }
}

async function save() {
  if (!saveProxy || !dirty.value || saving.value || readFailed.value) return
  saving.value = true
  saveFailed.value = false
  try {
    const next = await saveProxy({ ...draft.value })
    if (next) apply(next)
  } catch { saveFailed.value = true }
  finally { saving.value = false }
}

let unsubscribe: (() => void) | undefined
onMounted(() => {
  if (!readStatus || !saveProxy) return
  unsubscribe = window.javLibrary?.onDesktopProxyChanged?.(refresh)
  void refresh()
})
onUnmounted(() => unsubscribe?.())
</script>

<template>
  <Card v-if="readStatus && saveProxy" class="gap-2" data-desktop-proxy>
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
      <div v-if="readFailed" class="flex items-center justify-between gap-2">
        <p role="alert" class="text-sm text-destructive">{{ t('settings.desktopProxy.loadError') }}</p>
        <Button type="button" variant="outline" @click="refresh">{{ t('common.reload') }}</Button>
      </div>
      <form v-else-if="status" class="flex min-w-0 flex-col gap-3" @submit.prevent="save">
        <fieldset class="flex min-w-0 flex-col gap-4 rounded-lg border border-border/50 bg-muted/5 p-4" :disabled="saving">
          <legend class="sr-only">{{ t('settings.desktopProxy.title') }}</legend>
          <DesktopProxyFields v-model:mode="draft.proxyMode" v-model:url="draft.proxyUrl" inline :disabled="saving" />
        </fieldset>
        <p v-if="saveFailed" role="alert" class="text-sm text-destructive">{{ t('settings.desktopProxy.saveError') }}</p>
        <div class="flex flex-wrap items-center justify-end gap-3">
          <p v-if="status.restartRequired" class="min-w-0 flex-1 basis-52 text-xs leading-relaxed text-muted-foreground" role="status">
            {{ t('settings.desktopProxy.restart', { active: t(modeLabels[status.active]) }) }}
          </p>
          <Button type="submit" class="min-h-11 rounded-full pointer-fine:min-h-9" :disabled="saving || !dirty">
            <LoaderCircle v-if="saving" class="size-4 motion-safe:animate-spin" aria-hidden="true" />
            {{ t(saving ? 'common.saving' : 'settings.proxySave') }}
          </Button>
        </div>
      </form>
      <p v-else class="text-sm text-muted-foreground" role="status">{{ t('common.loading') }}</p>
    </CardContent>
  </Card>
</template>
