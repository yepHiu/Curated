<script setup lang="ts">
import { ref, provide } from "vue"
import { useI18n } from "vue-i18n"
import { Slider } from "@/components/ui/slider"
import PlayerTransportControls from "@/components/jav-library/PlayerTransportControls.vue"
import PlayerControlPanel from "@/components/jav-library/PlayerControlPanel.vue"
import PlayerProgressFrameMarkers from "@/components/jav-library/PlayerProgressFrameMarkers.vue"
import NativeClipCaptureFeedback from "@/components/jav-library/NativeClipCaptureFeedback.vue"
import BookReaderChrome from "@/components/jav-library/books/BookReaderChrome.vue"
import DesktopProxyFields from "@/desktop-connection/DesktopProxyFields.vue"
import SettingsMetadataModeSection from "@/components/jav-library/settings/SettingsMetadataModeSection.vue"
import ScanProgressDockView from "@/components/jav-library/ScanProgressDockView.vue"
import type { ComicReaderSettings } from "@/domain/comic/types"
import type { DesktopProxyMode } from "../../../../electron/desktop-contract"
import { formatPlaybackClock } from "@/lib/player-playback-timeline"

defineProps<{ kind: string }>()
const { t } = useI18n()
const playing = ref(false)
const muted = ref(false)
const volume = ref([65])
const time = ref([120])
const visible = ref(true)
const page = ref(6)
const adjacent = ref<number | undefined>(7)
const preferences = ref<ComicReaderSettings>({ mode: "page", fit: "contain", direction: "ltr" })
const proxy = ref<DesktopProxyMode>("manual")
const address = ref("https://proxy.example.invalid")
const source = ref<"auto" | "specified" | "chain">("auto")
provide("playerTooltipPortal", ref(document.body))
</script>

<template>
  <div>
    <PlayerControlPanel v-if="kind === 'player'" :elapsed="formatPlaybackClock(time[0] ?? 0)" :duration="formatPlaybackClock(600)">
      <template #timeline>
        <div class="relative flex-1">
          <Slider v-model="time" :max="600" />
          <PlayerProgressFrameMarkers :duration-sec="600" :markers="[{ id: 'frame', positionSec: 360 }]" @seek="time = [$event]" />
        </div>
      </template>
      <PlayerTransportControls :playing="playing" :volume-values="volume" :volume-percent="volume[0] ?? 0" :muted="muted" in-glass-panel
        :labels="{ play: t('player.ariaPlay'), pause: t('player.ariaPause'), seekBack: t('player.seekBackAria', { seconds: 10 }), seekForward: t('player.seekForwardAria', { seconds: 10 }), volume: t('player.volumeAria'), mute: t('player.ariaMute'), unmute: t('player.ariaUnmute') }"
        @toggle="playing = !playing" @seek-back="time = [Math.max(0, (time[0] ?? 0) - 10)]" @seek-forward="time = [Math.min(600, (time[0] ?? 0) + 10)]" @mute="muted = !muted" @volume="volume = $event ?? [0]" />
    </PlayerControlPanel>
    <template v-else-if="kind === 'clip'">
      <NativeClipCaptureFeedback v-if="visible" recording :busy="false" :elapsed-sec="2.4" :progress="0.4" @cancel="visible = false" />
    </template>
    <BookReaderChrome v-else-if="kind === 'reader'" kind="comics" :page-index="page" :page-count="36" :adjacent="adjacent"
      v-model:mode="preferences.mode" v-model:fit="preferences.fit" v-model:direction="preferences.direction"
      @previous="adjacent = undefined; page--" @next="adjacent = undefined; page++" @clear-stitch="adjacent = undefined" @pick="adjacent = page + 1" @swap="adjacent = page - 1" />
    <DesktopProxyFields v-else-if="kind === 'proxy'" v-model:mode="proxy" v-model:url="address" :disabled="false" />
    <SettingsMetadataModeSection v-else-if="kind === 'metadata'" :metadata-movie-mode-ui="source" :metadata-movie-saving="false" :metadata-movie-chain-saving="false" :provider-ping-all-busy="false" can-pick-specified-metadata can-use-metadata-chain-mode
      @select-auto="source = 'auto'" @select-specified="source = 'specified'" @select-chain="source = 'chain'" />
    <ScanProgressDockView v-else-if="kind === 'scan' && visible" :progress-poll-error="null" :progress-task="{ taskId: 'demo', createdAt: '', type: 'scan.movies', status: 'running', progress: 60, metadata: { scanProcessed: 12, scanTotal: 20 } }" @dismiss="visible = false" />
    <span v-if="!visible" role="status">{{ t('common.cancelled') }}</span>
  </div>
</template>
