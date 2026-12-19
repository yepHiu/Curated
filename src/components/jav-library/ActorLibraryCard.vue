<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import { useRouter } from "vue-router"
import type { ActorListItemDTO } from "@/api/types"
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar"

const props = defineProps<{
  actor: ActorListItemDTO
  compact?: boolean
}>()

const { t } = useI18n()
const router = useRouter()

const initials = computed(() => {
  const n = props.actor.name.trim()
  if (!n) return "?"
  const parts = n.split(/\s+/).filter(Boolean)
  if (parts.length >= 2) {
    return (parts[0]![0]! + parts[1]![0]!).toUpperCase()
  }
  return n.slice(0, 2).toUpperCase()
})

function goFilmography() {
  void router.push({
    name: "actor-detail",
    params: { actorName: props.actor.name },
  })
}
</script>

<template>
  <button
    type="button"
    class="group flex w-full min-w-0 rounded-xl text-left focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
    :class="compact ? 'items-center gap-3 p-1 hover:bg-muted' : 'flex-col gap-1.5'"
    :aria-label="`${actor.name} · ${t('actors.movieCount', { n: actor.movieCount })}`"
    :title="actor.name"
    @click="goFilmography"
  >
    <Avatar
      class="rounded-[0.625rem] bg-muted"
      :class="compact ? 'size-14' : 'aspect-square h-auto w-full'"
    >
      <AvatarImage
        v-if="actor.avatarUrl"
        :src="actor.avatarUrl"
        :alt="actor.name"
        class="object-cover motion-safe:transition-transform motion-safe:duration-200 motion-safe:group-hover:scale-[1.035]"
      />
      <AvatarFallback
        class="rounded-none font-medium text-muted-foreground"
        :class="compact ? 'text-base' : 'text-xl'"
      >
        {{ initials }}
      </AvatarFallback>
    </Avatar>
    <span
      class="flex min-w-0 text-sm leading-5"
      :class="compact ? 'flex-1 flex-col gap-0.5' : 'w-full items-center justify-between gap-1'"
    >
      <span class="truncate font-medium group-hover:text-primary">{{ actor.name }}</span>
      <span class="shrink-0 text-xs whitespace-nowrap text-muted-foreground tabular-nums">
        {{ t(compact ? 'actors.movieCount' : 'actors.shortMovieCount', { n: actor.movieCount }) }}
      </span>
    </span>
  </button>
</template>
