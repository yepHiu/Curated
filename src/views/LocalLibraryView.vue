<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import { RouterLink, useRoute } from "vue-router"
import { Button } from "@/components/ui/button"
import LocalLibraryBrowser from "@/components/jav-library/settings/LocalLibraryBrowser.vue"
import { useLibraryViews } from "@/composables/use-library-views"
import { activeLibraryView } from "@/services/library-views"
import { useLocalLibraries } from "@/composables/use-local-libraries"

const { t } = useI18n()
const route = useRoute()
const { libraries: all, loading, failed, refresh } = useLocalLibraries()
const { localOwners } = useLibraryViews()
const libraries = computed(() => all.value.filter(lib => !localOwners.value || localOwners.value.has(lib.id)))
const id = computed(() => String(route.params.libraryId || ""))
const scope = computed(() => id.value ? libraries.value.find(lib => lib.id === id.value) : null)
</script>

<template>
  <section class="min-h-0 flex-1 overflow-y-auto" data-local-browser>
    <div class="mx-auto w-full max-w-5xl space-y-5 pb-6">
      <p v-if="loading" role="status">{{ t('localLibrary.loading') }}</p>
      <div v-else-if="failed" class="space-y-3">
        <p role="alert">{{ t('localLibrary.failed') }}</p>
        <Button variant="outline" @click="refresh">{{ t('localLibrary.retry') }}</Button>
      </div>
      <p v-else-if="!libraries.length || scope === undefined" role="status">{{ t('localLibrary.noAccess') }}</p>
      <template v-else>
        <header class="flex flex-wrap items-center justify-between gap-2">
          <h1 class="min-w-0 break-words text-2xl font-semibold tracking-tight">{{ scope?.name ?? activeLibraryView?.name ?? t('localLibrary.aggregate') }}</h1>
          <Button as-child variant="outline" class="max-sm:min-h-11">
            <RouterLink :to="{ name: 'settings', query: { section: scope?.category === 'anime' || scope?.category === 'series' ? scope.category : 'library' } }">{{ t('localLibrary.manage') }}</RouterLink>
          </Button>
        </header>
        <LocalLibraryBrowser :initial-movie="String(route.query.movie || '')" :view-id="activeLibraryView?.id" :key="id" :library-id="scope?.id ?? null" :libraries="libraries" />
      </template>
    </div>
  </section>
</template>
