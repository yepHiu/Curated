<script setup lang="ts">
import { ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { RouterLink } from "vue-router"
import type { PhotoBookListItemDTO } from "@/api/types"
import { Button } from "@/components/ui/button"
import { useLibraryService } from "@/services/library-service"
import { usePhotoLibraryService } from "@/services/photo-library-service"

const props = defineProps<{ actorId: string }>()
const { t } = useI18n()
const library = useLibraryService()
const photos = usePhotoLibraryService()
const items = ref<Pick<PhotoBookListItemDTO, "id" | "title" | "coverUrl">[]>([])
const total = ref(0)
const busy = ref(false)
const failed = ref(false)
let revision = 0
async function load() {
  const request = ++revision
  busy.value = true
  failed.value = false
  try {
    const page = await library.actorPhotos(props.actorId, items.value.length)
    if (request !== revision) return
    items.value.push(...page.items)
    total.value = page.total
  } catch {
    if (request === revision) failed.value = true
  } finally {
    if (request === revision) busy.value = false
  }
}
watch([() => props.actorId, photos.photoLibraryEnabled], ([id, enabled]) => {
  revision++
  items.value = []
  total.value = 0
  failed.value = false
  if (id && enabled) void load()
}, { immediate: true })
</script>

<template>
  <section v-if="items.length || failed" data-actor-photos class="min-w-0 space-y-3">
    <h2 class="text-lg font-semibold tracking-tight">{{ t('actors.curation.photos') }} <span class="ml-1 text-sm font-normal text-muted-foreground">{{ total }}</span></h2>
    <div class="flex items-center gap-3 overflow-x-auto pb-2">
      <RouterLink v-for="photo in items" :key="photo.id" :to="{ name: 'photo-detail', params: { id: photo.id } }"
        class="group w-28 shrink-0 space-y-1.5 rounded-xl focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring sm:w-32" :title="photo.title">
        <div class="aspect-[3/4] overflow-hidden rounded-xl bg-muted">
          <img v-if="photo.coverUrl" :src="photo.coverUrl" alt="" loading="lazy" class="size-full object-cover motion-safe:transition-transform motion-safe:group-hover:scale-105">
        </div>
        <p class="truncate text-sm font-medium group-hover:text-primary">{{ photo.title }}</p>
      </RouterLink>
      <Button v-if="failed || items.length < total" :disabled="busy" variant="outline" @click="load">{{ t(failed ? 'common.reload' : 'actors.loadMore') }}</Button>
    </div>
  </section>
</template>
