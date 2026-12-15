<script setup lang="ts">
import { onMounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import SettingsHint from "./SettingsHint.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import { Switch } from "@/components/ui/switch"
import { Alert, AlertTitle } from "@/components/ui/alert"
import type { DesktopPlaybackCapabilities } from "../../../../electron/playback-contract"
const bridge = window.javLibrary?.playback
const capability = ref<DesktopPlaybackCapabilities>()
const saving = ref(false)
const error = ref("")
const { t } = useI18n()
/** 按缺失的是平台、引擎、宿主还是页面，给出对应说明。 */
function unavailableCopy(reason: DesktopPlaybackCapabilities["reason"]) {
  if (reason === "platform") return t("desktopPlayback.unavailablePlatform")
  if (reason === "engine") return t("desktopPlayback.unavailableEngine")
  if (reason === "host") return t("desktopPlayback.unavailableHost")
  if (reason === "page") return t("desktopPlayback.unavailablePage")
  return t("desktopPlayback.unavailable")
}
onMounted(async () => { if (bridge) capability.value = await bridge.capabilities().catch(() => undefined) })
async function change(preferNative: boolean) {
  if (!bridge || !capability.value || saving.value) return
  saving.value = true; error.value = ""
  try { capability.value = await bridge.setPreferences({ preferNative }) }
  catch { error.value = t("desktopPlayback.saveFailed") }
  finally { saving.value = false }
}
</script>
<template>
  <div v-if="capability" class="flex flex-col gap-3 rounded-lg border border-border/50 bg-muted/5 p-4">
    <div class="flex items-center justify-between gap-3">
      <div class="flex min-w-0 flex-1 flex-wrap items-center gap-2 text-sm font-semibold text-foreground">
        <SettingsHint :text="t('desktopPlayback.localPreference')">
          <label for="prefer-desktop-native">{{ t('desktopPlayback.preferNative') }}</label>
        </SettingsHint>
        <SettingsScopeBadge scope="desktop" />
      </div>
      <Switch
        id="prefer-desktop-native"
        :model-value="capability.preferences.preferNative"
        :disabled="!capability.available || saving"
        :aria-describedby="capability.available ? undefined : 'desktop-native-unavailable'"
        @update:model-value="change"
      />
    </div>
    <p v-if="!capability.available" id="desktop-native-unavailable" class="text-xs leading-relaxed text-muted-foreground">
      {{ unavailableCopy(capability.reason) }}
    </p>
    <Alert v-if="error" variant="destructive"><AlertTitle>{{ error }}</AlertTitle></Alert>
  </div>
</template>
