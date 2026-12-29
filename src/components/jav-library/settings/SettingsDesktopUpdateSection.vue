<script setup lang="ts">
import SettingsHint from "./SettingsHint.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import { useI18n } from "vue-i18n"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import type { DesktopInfo, DesktopUpdateInstallState, DesktopUpdateResult } from "../../../../electron/desktop-contract"

const { t } = useI18n()
defineProps<{
  desktopOnly?: boolean
  info: DesktopInfo | null
  infoError: boolean
  result: DesktopUpdateResult | null
  canInAppInstall?: boolean
  installState?: DesktopUpdateInstallState
}>()

defineEmits<{
  download: []
  install: []
}>()
</script>

<template>
  <div class="min-w-0 rounded-lg border border-border/50 bg-background/55 p-3" data-desktop-update-section>
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-0">
        <SettingsHint :text="t(canInAppInstall ? 'settings.desktopInAppInstallHint' : 'settings.desktopManualInstallHint')">
          <p class="flex flex-wrap items-center gap-2 text-xs font-medium text-muted-foreground">
            <span>Curated Desktop</span>
            <SettingsScopeBadge scope="desktop" />
          </p>
        </SettingsHint>
        <div class="mt-1 flex flex-wrap items-center gap-2">
          <span v-if="info" class="break-all font-mono text-sm text-foreground" data-desktop-version>{{ info.version }}</span>
          <span v-else class="text-xs text-muted-foreground">{{ t(infoError ? 'settings.desktopInfoError' : 'settings.desktopInfoLoading') }}</span>
          <Badge v-if="info?.development" variant="secondary">{{ t('settings.desktopDevelopment') }}</Badge>
        </div>
      </div>
    </div>
    <p v-if="info?.buildStamp" class="mt-1 break-all text-xs text-muted-foreground" data-desktop-build-stamp>
      {{ t('settings.buildStampLabel') }} <span class="font-mono">{{ info.buildStamp }}</span>
    </p>
    <p v-if="result && result.status !== 'development'" class="mt-2 text-xs leading-relaxed text-muted-foreground" role="status" data-desktop-update-status>
      {{ t(desktopOnly && result.status === 'bundled' ? 'settings.desktopStandaloneUnavailable' : `settings.desktopUpdateStatus.${result.status}`, { version: result.latestVersion }) }}
    </p>
    <div v-if="result?.status === 'update-available' && result.downloadUrl" class="mt-2 flex flex-wrap items-center gap-2">
      <template v-if="canInAppInstall">
        <Button
          v-if="!installState || installState.phase === 'idle' || installState.phase === 'error'"
          variant="default"
          class="rounded-2xl"
          data-desktop-inapp-download
          @click="$emit('download')"
        >
          {{ t('settings.desktopInAppDownloadAction') }}
        </Button>
        <Button
          v-else-if="installState.phase === 'downloading' || installState.phase === 'verifying'"
          variant="secondary"
          disabled
          class="rounded-2xl"
          data-desktop-downloading
        >
          {{
            installState.phase === 'verifying'
              ? t('settings.desktopVerifyingAction')
              : t('settings.desktopDownloadingAction', { percent: installState.percent ?? 0 })
          }}
        </Button>
        <Button
          v-else-if="installState.phase === 'ready' || installState.phase === 'launching'"
          variant="default"
          class="rounded-2xl"
          :disabled="installState.phase === 'launching'"
          data-desktop-install-now
          @click="$emit('install')"
        >
          {{
            installState.phase === 'launching'
              ? t('settings.desktopLaunchingInstallerAction')
              : t('settings.desktopInstallNowAction')
          }}
        </Button>
      </template>
      <Button as-child variant="outline" class="rounded-2xl" data-desktop-download>
        <a :href="result.downloadUrl" target="_blank" rel="noopener noreferrer">{{ t('settings.desktopDownloadAction') }}</a>
      </Button>
    </div>
    <p
      v-if="installState?.phase === 'error' && installState.error"
      class="mt-2 text-xs text-destructive"
      role="alert"
      data-desktop-install-error
    >
      {{ installState.error }}
    </p>
  </div>
</template>
