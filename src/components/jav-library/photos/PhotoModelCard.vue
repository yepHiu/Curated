<script setup lang="ts">
import { computed, shallowRef, useId, watch } from "vue"
import { RouterLink } from "vue-router"
import { useI18n } from "vue-i18n"
import { ArrowUpRight } from "lucide-vue-next"
import type { ActorProfileDTO } from "@/api/types"
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar"
import { useLibraryService } from "@/services/library-service"

const props = defineProps<{ name: string; actorName?: string }>()
const emit = defineEmits<{ browseByTag: [name: string] }>()
const { t } = useI18n()
const library = useLibraryService()
const profile = shallowRef<ActorProfileDTO>()
const factsId = useId()
const height = computed(() => profile.value?.height && profile.value.height > 0 ? profile.value.height : undefined)
const initials = computed(() => props.name.split(/\s+/).slice(0, 2)
  .map(part => Array.from(part)[0]).join("").toUpperCase())

// 只读取已匹配的演员资料。缺少资料时仍可按写真原署名筛选。
watch(() => props.actorName, async (name, _, onCleanup) => {
  profile.value = undefined
  if (!name) return
  let stale = false
  onCleanup(() => { stale = true })
  const data = await library.getActorProfile(name).catch(() => undefined)
  if (!stale) profile.value = data
}, { immediate: true })
</script>

<template>
  <li class="glass-control flex min-w-0 max-w-full items-center gap-2 rounded-2xl border border-border/70 p-2">
    <button
      type="button"
      class="flex min-h-11 min-w-0 items-center gap-2.5 rounded-xl px-1 text-left hover:bg-primary/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      :data-book-credit-tag="name"
      :aria-label="t('detailPanel.ariaSearchInLibrary', { tag: name })"
      :aria-describedby="profile?.birthday || height ? factsId : undefined"
      @click="emit('browseByTag', name)"
    >
      <Avatar class="size-10 border border-border/70" aria-hidden="true">
        <AvatarImage v-if="profile?.avatarUrl" :src="profile.avatarUrl" alt="" class="object-cover" />
        <AvatarFallback class="bg-primary/15 text-sm font-medium text-primary">{{ initials }}</AvatarFallback>
      </Avatar>
      <span class="flex min-w-0 flex-col gap-0.5">
        <span class="text-sm font-medium [overflow-wrap:anywhere]">{{ name }}</span>
        <span
          v-if="profile?.birthday || height"
          :id="factsId"
          class="flex flex-wrap gap-x-2 text-xs text-muted-foreground tabular-nums [overflow-wrap:anywhere]"
        >
          <span v-if="profile?.birthday"><span class="sr-only">{{ t('library.actorBirthday') }}</span>{{ profile.birthday }}</span>
          <span v-if="height"><span class="sr-only">{{ t('library.actorHeight') }}</span>{{ height }} cm</span>
        </span>
      </span>
    </button>
    <RouterLink
      v-if="actorName"
      :to="{ name: 'actor-detail', params: { actorName } }"
      :aria-label="t('bookAI.actorMatch', { name: actorName })"
      :class="actorName === name ? 'shrink-0 whitespace-nowrap' : 'max-w-[45%]'"
      class="inline-flex min-h-11 min-w-0 items-center gap-1 rounded-xl px-1 text-xs text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <span class="[overflow-wrap:anywhere]">{{ actorName === name ? t('library.actorCardTitle') : actorName }}</span>
      <ArrowUpRight class="size-4 shrink-0" aria-hidden="true" />
    </RouterLink>
    <slot />
  </li>
</template>
