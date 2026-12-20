<script setup lang="ts">
import { useI18n } from "vue-i18n"
import MediaEmptyState from "@/components/jav-library/MediaEmptyState.vue"

import { Button } from "@/components/ui/button"
import { useServerLocalAccess } from "@/composables/use-server-local-access"

const useWeb = import.meta.env.VITE_USE_WEB_API === "true"
const { isServerLocal } = useServerLocalAccess()
const { t } = useI18n()
</script>

<template>
  <div data-homepage-empty-state class="h-full min-h-0 page-scroll overflow-y-auto px-(--app-page-gutter) py-[var(--app-page-py)] lg:py-[var(--app-page-py-lg)]">
    <MediaEmptyState :description="t('home.emptyBody')">
      <template v-if="useWeb && isServerLocal" #default>
        <Button as-child variant="outline"><RouterLink :to="{ name: 'settings', query: { section: 'maintenance', migration: 'import' } }">{{ t('migration.import') }}</RouterLink></Button>
      </template>
    </MediaEmptyState>
  </div>
</template>
