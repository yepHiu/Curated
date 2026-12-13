<script setup lang="ts">
import { useI18n } from "vue-i18n"
import MediaEmptyState from "@/components/jav-library/MediaEmptyState.vue"

const { t } = useI18n()
</script>

<template>
  <div data-homepage-empty-state class="h-full min-h-0 page-scroll overflow-y-auto px-(--app-page-gutter) py-[var(--app-page-py)] lg:py-[var(--app-page-py-lg)]">
    <MediaEmptyState :description="t('home.emptyBody')" />
  </div>
</template>
