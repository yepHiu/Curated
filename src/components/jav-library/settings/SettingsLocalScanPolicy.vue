<script setup lang="ts">
import { useI18n } from "vue-i18n"
import { Switch } from "@/components/ui/switch"
import type { ScanPolicy } from "@/lib/media-directories"

const draft = defineModel<ScanPolicy>({ required: true })
const { t } = useI18n()
</script>

<template>
  <div class="space-y-3 text-sm">
    <fieldset class="flex flex-wrap gap-4">
      <legend class="mb-2 font-semibold">{{ t('localLibrary.policy') }}</legend>
      <label v-for="profile in ['filename', 'title-year']" :key="profile" class="flex items-center gap-2">
        <input v-model="draft.profile" type="radio" :value="profile" />{{ t(`localLibrary.${profile}`) }}
      </label>
    </fieldset>
    <div class="space-y-1.5">
      <label class="flex items-center gap-2"><Switch v-model="draft.readNfo" />{{ t('localLibrary.readNfo') }}</label>
      <p class="text-xs text-muted-foreground">{{ t('localLibrary.nfoHint') }}</p>
    </div>
    <label class="flex items-center gap-2"><Switch v-model="draft.readSidecars" />{{ t('localLibrary.readSidecars') }}</label>
    <div class="space-y-1.5">
      <label class="flex items-center gap-2"><Switch v-model="draft.allowWikidata" />{{ t('localLibrary.allowWikidata') }}</label>
      <p class="text-xs text-muted-foreground">{{ t('localLibrary.onlineHint') }}</p>
    </div>
    <label class="flex items-center gap-2"><Switch v-model="draft.autoScan" />{{ t('localLibrary.watch') }}</label>
  </div>
</template>
