<script setup lang="ts">
import { copyForAgent } from "@/composables/use-agent-selection"
import { Send } from "lucide-vue-next"
import CardActionMenu from "./CardActionMenu.vue"
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import { Copy, FolderOpen, Heart, HeartOff, Pencil, Play, RefreshCw, Sparkles, Trash2 } from "lucide-vue-next"
import type { Movie } from "@/domain/movie/types"
import { cn } from "@/lib/utils"
import { useAIPermissions } from "@/lib/ai-permissions"
import { useTagOrganization } from "@/composables/use-tag-organization"

const props = defineProps<{
  movie: Movie
  x: number
  y: number
  metadataRefreshBusy?: boolean
}>()

const emit = defineEmits<{
  close: []
  copyCode: [movie: Movie]
  play: [movieId: string]
  toggleFavorite: [payload: { movieId: string; nextValue: boolean }]
  edit: []
  refreshMetadata: []
  revealInFileManager: []
  moveToTrash: []
  restore: []
  deletePermanently: []
}>()

const { t } = useI18n()
const { writeEnabled: aiEnabled } = useAIPermissions()
const tagOrganization = useTagOrganization()

const useWebApi = import.meta.env.VITE_USE_WEB_API === "true"
const isTrashed = computed(() => Boolean(props.movie.trashedAt?.trim()))
const canRevealInFileManager = computed(
  () => useWebApi && Boolean(props.movie.location?.trim()) && !isTrashed.value,
)

const itemClass = cn(
  "relative flex w-full cursor-default items-center gap-2 rounded-sm px-2 py-1.5 text-left text-sm outline-hidden select-none transition-colors",
  "hover:bg-accent hover:text-accent-foreground",
  "focus-visible:bg-accent focus-visible:text-accent-foreground",
  "disabled:pointer-events-none disabled:opacity-50",
  "[&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4 [&_svg:not([class*='text-'])]:text-muted-foreground",
)

const destructiveItemClass = cn(
  itemClass,
  "text-destructive hover:bg-destructive/10 hover:text-destructive dark:hover:bg-destructive/20",
  "focus-visible:bg-destructive/10 focus-visible:text-destructive dark:focus-visible:bg-destructive/20",
  "[&_svg]:!text-destructive",
)

/** 由父页面释放当前卡片引用。 */
function close() {
  emit("close")
}

function onEdit() {
  emit("edit")
  close()
}

function onRefresh() {
  if (props.metadataRefreshBusy) return
  emit("refreshMetadata")
  close()
}

function onReveal() {
  if (!canRevealInFileManager.value) return
  emit("revealInFileManager")
  close()
}

function onTrash() {
  emit("moveToTrash")
  close()
}

function onRestore() {
  emit("restore")
  close()
}

function onPermanent() {
  emit("deletePermanently")
  close()
}
</script>

<template>
  <CardActionMenu v-slot="{ touch }" :title="movie.code" :x="x" :y="y" close-on-leave @close="close">
    <button
      type="button"
      role="menuitem"
      :class="itemClass"
      @click="emit('copyCode', movie); close()"
    >
      <Copy aria-hidden="true" />
      {{ t("library.copyCode") }}
    </button>
    <button type="button" role="menuitem" :class="itemClass" data-copy-for-agent @click="copyForAgent('movie', [movie.id]); close()">
      <Send aria-hidden="true" />{{ t('references.copy') }}
    </button>
    <template v-if="!isTrashed">
      <template v-if="touch">
        <button type="button" role="menuitem" :class="itemClass" @click="emit('play', movie.id); close()">
          <Play aria-hidden="true" />{{ t('detailPanel.play') }}
        </button>
        <button type="button" role="menuitem" data-card-favorite :class="itemClass" @click="emit('toggleFavorite', { movieId: movie.id, nextValue: !movie.isFavorite }); close()">
          <HeartOff v-if="movie.isFavorite" aria-hidden="true" /><Heart v-else aria-hidden="true" />
          {{ t(movie.isFavorite ? 'library.batchRemoveFavorite' : 'library.batchAddFavorite') }}
        </button>
      </template>
      <button v-if="aiEnabled" type="button" role="menuitem" data-ai-organize-movie :class="itemClass" :disabled="tagOrganization.busy.value || Boolean(tagOrganization.active.value)" @click="tagOrganization.openSelected([movie.id], movie.title); close()">
        <Sparkles aria-hidden="true" />
        {{ t("topics.action") }}
      </button>
      <button
        type="button"
        role="menuitem"
        :class="itemClass"
        @click="onEdit"
      >
        <Pencil
          class="size-4 shrink-0"
          aria-hidden="true"
        />
        {{ t("detailPanel.editMovie") }}
      </button>
      <button
        type="button"
        role="menuitem"
        :class="itemClass"
        :disabled="metadataRefreshBusy"
        @click="onRefresh"
      >
        <RefreshCw
          class="size-4 shrink-0"
          :class="metadataRefreshBusy ? 'animate-spin' : ''"
          aria-hidden="true"
        />
        {{
          metadataRefreshBusy
            ? t("detailPanel.scrapeSubmitting")
            : t("detailPanel.refreshMetadata")
        }}
      </button>
      <button
        type="button"
        role="menuitem"
        :class="itemClass"
        :disabled="!canRevealInFileManager"
        :title="
          !useWebApi
            ? t('detailPanel.revealInFileManagerMockHint')
            : !movie.location?.trim()
              ? t('detailPanel.revealInFileManagerNoPath')
              : undefined
        "
        @click="onReveal"
      >
        <FolderOpen
          class="size-4 shrink-0"
          aria-hidden="true"
        />
        {{ t("detailPanel.revealInFileManager") }}
      </button>
      <button
        type="button"
        role="menuitem"
        :class="destructiveItemClass"
        @click="onTrash"
      >
        <Trash2
          class="size-4 shrink-0"
          aria-hidden="true"
        />
        {{ t("detailPanel.moveToTrash") }}
      </button>
    </template>
    <template v-else>
      <button
        type="button"
        role="menuitem"
        :class="itemClass"
        @click="onRestore"
      >
        {{ t("detailPanel.restoreMovie") }}
      </button>
      <button
        type="button"
        role="menuitem"
        :class="destructiveItemClass"
        @click="onPermanent"
      >
        {{ t("detailPanel.deleteMoviePermanently") }}
      </button>
    </template>
  </CardActionMenu>
</template>
