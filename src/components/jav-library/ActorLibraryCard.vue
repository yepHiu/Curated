<script setup lang="ts">
import { Check } from "lucide-vue-next"
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import { useRouter } from "vue-router"
import type { ActorListItemDTO } from "@/api/types"
import { Badge } from "@/components/ui/badge"
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar"

const props = defineProps<{
  actor: ActorListItemDTO
  compact?: boolean
  batch?: boolean
  selected?: boolean
}>()

const { t } = useI18n()
const router = useRouter()

const visibleTags = computed(() => props.compact ? props.actor.userTags ?? [] : [])

const initials = computed(() => {
  const n = props.actor.name.trim()
  if (!n) return "?"
  const parts = n.split(/\s+/).filter(Boolean)
  if (parts.length >= 2) {
    return (parts[0]![0]! + parts[1]![0]!).toUpperCase()
  }
  return n.slice(0, 2).toUpperCase()
})

const emit = defineEmits<{
  toggle: [id: string, shift: boolean]
  filterTag: [tag: string]
}>()
function goFilmography(event: MouseEvent) {
  if (props.batch) {
    if (props.actor.actorId) emit("toggle", props.actor.actorId, event.shiftKey)
    return
  }
  void router.push({
    name: "actor-detail",
    params: { actorName: props.actor.name },
  })
}
</script>

<template>
  <div
    data-actor-card
    class="group relative flex w-full min-w-0 select-none rounded-xl"
    :class="[
      compact ? 'items-center gap-3 p-1 hover:bg-muted' : 'flex-col gap-1.5',
      batch && selected && 'ring-2 ring-primary ring-offset-2 ring-offset-background',
    ]"
  >
    <span v-if="batch" aria-hidden="true" class="pointer-events-none absolute top-2 right-2 z-[3] grid size-5 place-items-center rounded-full border shadow-sm" :class="selected ? 'border-primary bg-primary text-primary-foreground' : 'border-muted-foreground bg-background/90'">
      <Check v-if="selected" class="size-4" />
    </span>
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
    <span class="flex w-full min-w-0 flex-col gap-1">
      <button
        type="button"
        :aria-pressed="batch ? selected : undefined"
        :disabled="batch && !actor.actorId"
        :aria-description="visibleTags.length ? visibleTags.join(' · ') : undefined"
        :aria-label="`${actor.name} · ${t('actors.movieCount', { n: actor.movieCount })}`"
        :title="[actor.name, ...visibleTags].join(' · ')"
        class="flex min-w-0 cursor-pointer text-left text-sm leading-5 outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:after:ring-2 focus-visible:after:ring-ring"
        :class="compact ? 'flex-1 flex-col gap-0.5' : 'w-full items-center justify-between gap-1'"
        @click="goFilmography"
      >
        <span class="truncate font-medium group-hover:text-primary">{{ actor.name }}</span>
        <span class="shrink-0 text-xs whitespace-nowrap text-muted-foreground tabular-nums">
          {{ t(compact ? 'actors.movieCount' : 'actors.shortMovieCount', { n: actor.movieCount }) }}
        </span>
      </button>
      <span v-if="visibleTags.length" class="flex min-w-0 items-center gap-1">
        <Badge
          v-for="tag in visibleTags.slice(0, 2)"
          :key="tag"
          as="button"
          type="button"
          variant="secondary"
          class="relative z-[1] min-h-6 min-w-0 shrink border-border/60 bg-secondary/70 px-1.5 enabled:cursor-pointer enabled:hover:bg-secondary enabled:hover:underline"
          :aria-label="t('actors.ariaFilterActorTag', { tag })"
          :title="tag"
          :disabled="batch"
          @click="emit('filterTag', tag)"
        >
          <span class="truncate">{{ tag }}</span>
        </Badge>
        <span v-if="visibleTags.length > 2" class="text-xs text-muted-foreground">+{{ visibleTags.length - 2 }}</span>
      </span>
    </span>
  </div>
</template>
