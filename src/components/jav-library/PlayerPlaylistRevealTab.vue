<script setup lang="ts">
import PlayerButton from "@/components/jav-library/PlayerButton.vue"
import { ChevronLeft, ChevronRight } from "lucide-vue-next"
import { useI18n } from "vue-i18n"

const { t } = useI18n()

withDefaults(
  defineProps<{
    visible?: boolean
    expanded?: boolean
  }>(),
  {
    visible: false,
    expanded: false,
  },
)

const emit = defineEmits<{
  enter: []
  leave: []
  open: []
  close: []
}>()
</script>

<template>
  <PlayerButton unstyled
    v-if="expanded"
    type="button"
    data-player-playlist-tab
    class="flex h-16 w-6 items-center justify-center rounded-l-full border border-r-0 border-border glass-panel text-foreground"
    :aria-label="t('player.playlistCloseAria')"
    :title="t('player.playlistCloseAria')"
    @click.stop="emit('close')"
  >
    <ChevronRight class="size-4" aria-hidden="true" />
  </PlayerButton>
  <div
    v-else
    data-player-playlist-hotzone
    class="absolute right-0 top-1/2 z-20 flex h-40 max-h-[40%] w-10 -translate-y-1/2 items-center justify-end"
    @mouseenter="emit('enter')"
    @mouseleave="emit('leave')"
    @click.stop
  >
    <PlayerButton unstyled
      v-if="visible"
      type="button"
      data-player-playlist-tab
      class="flex h-16 w-6 items-center justify-center rounded-l-full border border-r-0 border-border glass-panel text-foreground"
      :aria-label="t('player.playlistOpenAria')"
    :title="t('player.playlistOpenAria')"
      @click.stop="emit('open')"
    >
      <ChevronLeft class="size-4" aria-hidden="true" />
    </PlayerButton>
  </div>
</template>
