<script setup lang="ts">
import { provide, computed, nextTick, onMounted, onBeforeUnmount, ref, shallowRef, watch } from "vue"
import { useI18n } from "vue-i18n"
import { usePlayerChromeLayout } from "@/composables/use-player-chrome-layout"
import { Camera, Film, Info, Loader2, Maximize2, Minimize2, Monitor, Repeat2, RotateCcw, SkipBack, SkipForward, X } from "lucide-vue-next"
import Button from "@/components/jav-library/PlayerButton.vue"
import { Slider } from "@/components/ui/slider"
import { Alert, AlertTitle } from "@/components/ui/alert"
import { Dialog, DialogClose, DialogContent, DialogTitle } from "@/components/ui/dialog"
import CaptureReceipt from "@/components/jav-library/CaptureReceipt.vue"
import FrameImageViewer from "@/components/jav-library/FrameImageViewer.vue"
import PlayerTransportControls from "@/components/jav-library/PlayerTransportControls.vue"
import PlayerProgressFrameMarkers from "@/components/jav-library/PlayerProgressFrameMarkers.vue"
import PlayerProgressHoverIndicator from "@/components/jav-library/PlayerProgressHoverIndicator.vue"
import PlayerSubtitleMenu from "@/components/jav-library/PlayerSubtitleMenu.vue"
import { useNativeSubtitles } from "./use-native-subtitles"
import PlayerPlaybackSettingsMenu from "@/components/jav-library/PlayerPlaybackSettingsMenu.vue"
import PlayerGlassHeader from "@/components/jav-library/PlayerGlassHeader.vue"
import PlayerControlPanel from "@/components/jav-library/PlayerControlPanel.vue"
import NativePlaybackInfo from "@/components/jav-library/NativePlaybackInfo.vue"
import NativeClipCaptureFeedback from "@/components/jav-library/NativeClipCaptureFeedback.vue"
import { nativePlaybackInfoMessages } from "@/lib/native-playback-info"
import { usePlayerImmersiveChrome } from "@/lib/player-immersive-chrome"
import { formatCuratedCaptureKeyLabel, shouldIgnoreGlobalPlaybackHotkeysForTarget } from "@/lib/player-shortcuts"
import { useNativeFrameCapture } from "./use-native-frame-capture"
import { useNativeVolume } from "./use-native-volume"
import type { DesktopPlaybackCommand, DesktopPlaybackSnapshot } from "../../electron/playback-contract"
import { nativeMessages, type NativeMessage } from "../native-player-prototype/messages"

const bridge = window.curatedPlayer
const snapshot = shallowRef<DesktopPlaybackSnapshot>()
const positionSec = ref(0)
const macChrome = computed(() => bridge?.windowChrome === "macos" && !snapshot.value?.fullscreen)
const { display: subtitleDisplay, error: subtitleError, update: updateSubtitles } = useNativeSubtitles(bridge, snapshot, receive)
const busy = ref(false)
const error = ref("")
const diagnostics = ref(false)
const infoBusy = ref(false)
const infoFeedback = ref("")
const settings = ref(false)
const subtitleSettings = ref(false)
const draft = ref<number>()
const surface = ref<HTMLElement>()
provide("playerTooltipPortal", surface)
const videoAspect = computed(() => {
  const info = snapshot.value?.state.diagnostics
  return info?.displayAspect ?? (info?.width && info.height ? info.width / info.height : undefined)
})
const { outside, width: surfaceWidth, footerHeight } = usePlayerChromeLayout(surface, videoAspect, true)
// 时间已并入进度条，整个浮动控制栏（含底部间距和报错）都需要避让。
const feedbackClearance = computed(() => footerHeight.value + 12)
const receiptBottom = computed(() => Math.max(surfaceWidth.value >= 640 ? 96 : 176, feedbackClearance.value))
const clipBottom = computed(() => Math.max(128, feedbackClearance.value))
const { locale, t: uiT } = useI18n()
const lang = computed(() => snapshot.value?.locale === "en-US" ? "en" : snapshot.value?.locale === "ja-JP" ? "ja" : "zh-CN")
const extra = computed(() => lang.value === "en" ? { web: "Use Web player", auto: "Auto-advance", previous: "Previous movie", next: "Next movie" }
  : lang.value === "ja" ? { web: "Web プレイヤーに切り替え", auto: "自動連続再生", previous: "前の作品", next: "次の作品" }
  : { web: "切换到 Web 播放器", auto: "自动连播", previous: "上一部影片", next: "下一部影片" })
function t(key: NativeMessage) { return nativeMessages[lang.value][key] }
const capture = useNativeFrameCapture(bridge, snapshot, code => t(code === "CAPTURE_SAVE_FAILED" ? "captureSaveFailed"
  : code === "CAPTURE_TOO_LARGE" ? "captureTooLarge" : code === "CAPTURE_NOT_READY" ? "captureNotReady" : "captureFailed"))
const captureLabel = computed(() => `${t("capture")} (${formatCuratedCaptureKeyLabel(capture.keyCode.value)})`)
const clipFeedback = capture.clipFeedback
const state = computed(() => snapshot.value?.state)
const playing = computed(() => state.value?.status === "playing")
const active = computed(() => state.value?.status === "playing" || state.value?.status === "paused")
const ended = computed(() => state.value?.status === "ended")
const replayable = computed(() => ended.value || state.value?.status === "stopped" || state.value?.status === "error")
const timelineSec = computed(() => ended.value && state.value?.durationSec ? state.value.durationSec : draft.value ?? positionSec.value)
const bufferedAheadStyle = computed(() => {
  const total = state.value?.durationSec ?? 0
  const position = positionSec.value
  const cached = state.value?.diagnostics?.cacheDurationSec ?? 0
  if (!active.value || !Number.isFinite(total) || total <= 0 || !Number.isFinite(position) || !Number.isFinite(cached) || cached <= 0) return undefined
  // 缓存终点基于引擎时钟，不能跟随拖动预览移动；只显示已播放色块前方的部分。
  const start = Math.max(0, position, draft.value ?? position)
  const end = Math.min(total, position + cached)
  if (end <= start) return undefined
  return { left: `${start / total * 100}%`, width: `${(end - start) / total * 100}%` }
})
const immersive = usePlayerImmersiveChrome({ hasPlayback: active, isPlaying: playing, outside })
const chromeShown = computed(() => immersive.chromeVisible.value || diagnostics.value || settings.value || subtitleSettings.value || busy.value || capture.busy.value || Boolean(clipFeedback.value) || Boolean(capture.receipt.value) || capture.previewOpen.value || Boolean(error.value))
const timelineRoot = ref<HTMLElement>()
const progressHoverRatio = ref<number | null>(null)
const canHoverTimeline = computed(() => active.value && Number.isFinite(state.value?.durationSec) && (state.value?.durationSec ?? 0) > 0)
watch([canHoverTimeline, chromeShown], ([canHover, shown]) => { if (!canHover || !shown) progressHoverRatio.value = null })
const files = computed(() => snapshot.value?.movie?.files.map((file, index) => ({ ...file, partIndex: index + 1 })) ?? [])
const queueIndex = computed(() => snapshot.value?.queue.indexOf(snapshot.value?.movie?.id ?? "") ?? -1)
const labels = computed(() => ({ play: t(replayable.value ? "replay" : "resume"), pause: t("pause"), seekBack: t("seekBack"), seekForward: t("seekForward"),
  volume: t("volume"), mute: t("mute"), unmute: t("unmute") }))
let unsubscribe: (() => void) | undefined
let clickTimer: ReturnType<typeof setTimeout> | undefined
let unmutedVolume = 100
const nativeVolume = useNativeVolume(bridge, snapshot, receive, () => { error.value = t("failure") })
function receive(next: DesktopPlaybackSnapshot) {
  if (snapshot.value && snapshot.value.revision > next.revision) return
  const previous = snapshot.value
  if (previous && positionTick(previous, next)) {
    positionSec.value = next.state.positionSec
    previous.state.positionSec = next.state.positionSec
    previous.revision = next.revision
    return
  }
  if (previous?.sessionId !== next.sessionId || previous?.state.status !== next.state.status) clearTimeout(clickTimer)
  if (previous?.sessionId !== next.sessionId || next.state.status === "ended") draft.value = undefined
  snapshot.value = next
  positionSec.value = next.state.positionSec
  locale.value = lang.value
  document.documentElement.lang = lang.value
  if (previous?.sessionId !== next.sessionId) { progressHoverRatio.value = null; error.value = ""; infoFeedback.value = ""; immersive.revealChrome() }
}
/** 只有播放时间变化时不替换快照，避免整页计算跟着每一帧重跑。 */
function positionTick(previous: DesktopPlaybackSnapshot, next: DesktopPlaybackSnapshot): boolean {
  if (previous.sessionId !== next.sessionId || previous.fullscreen !== next.fullscreen || previous.maximized !== next.maximized) return false
  if (previous.autoAdvance !== next.autoAdvance || previous.locale !== next.locale || previous.movie?.id !== next.movie?.id) return false
  if (previous.queue.length !== next.queue.length || previous.queue.some((id, index) => id !== next.queue[index])) return false
  const current = previous.state
  const incoming = next.state
  return current.status === incoming.status && current.fileId === incoming.fileId && current.movieId === incoming.movieId
    && current.durationSec === incoming.durationSec && current.volume === incoming.volume && current.speed === incoming.speed
    && current.error === incoming.error && current.progressError === incoming.progressError && current.codec === incoming.codec
    && JSON.stringify(current.diagnostics) === JSON.stringify(incoming.diagnostics)
}
function closeDiagnostics() {
  diagnostics.value = false
  void nextTick(() => surface.value?.querySelector<HTMLButtonElement>("[data-native-info-trigger]")?.focus())
}
async function exportDiagnostics(action: "copy" | "save") {
  const sessionId = snapshot.value?.sessionId
  if (!bridge || !sessionId || infoBusy.value) return
  infoBusy.value = true; infoFeedback.value = ""
  const labels = nativePlaybackInfoMessages[lang.value]
  try {
    const result = action === "copy" ? await bridge.copyDiagnostics(sessionId) : await bridge.saveDiagnostics(sessionId)
    if (snapshot.value?.sessionId === sessionId && result !== "cancelled") infoFeedback.value = action === "copy" ? labels.copied : labels.saved
  } catch {
    if (snapshot.value?.sessionId === sessionId) infoFeedback.value = labels.failed
  } finally { infoBusy.value = false }
}
async function command(input: DesktopPlaybackCommand) {
  if (!bridge || !snapshot.value || busy.value) return
  if (["seek", "part", "movie", "web", "stop", "close", "replay"].includes(input.action)) capture.cancelPress()
  busy.value = true; error.value = ""
  try { await bridge.command(snapshot.value.sessionId, input); receive(await bridge.snapshot()) }
  catch (failure) {
    const code = failure instanceof Error ? failure.message.match(/\b[A-Z][A-Z_0-9]{3,}\b/g)?.at(-1) : undefined
    error.value = `${t("failure")}${code ? ` · ${code}` : ""}`
  } finally { busy.value = false }
}
function time(value: number) {
  const total = Math.max(0, Math.floor(value))
  return `${total >= 3600 ? `${Math.floor(total / 3600)}:` : ""}${String(Math.floor(total / 60) % 60).padStart(total >= 3600 ? 2 : 1, "0")}:${String(total % 60).padStart(2, "0")}`
}
async function toggle() {
  if (!active.value && !replayable.value) return
  await command(active.value ? { action: playing.value ? "pause" : "resume" } : { action: "replay" })
  immersive.revealChrome()
}
async function seek(delta: number) {
  await command({ action: "seek", value: Math.max(0, Math.min(state.value?.durationSec ?? 0, positionSec.value + delta)) })
  immersive.showSeekFeedback(delta)
}
async function mute() {
  const value = nativeVolume.percent.value
  nativeVolume.cancel()
  if (value > 0) unmutedVolume = value
  await command({ action: "volume", value: value > 0 ? 0 : unmutedVolume })
}
function click() {
  clearTimeout(clickTimer)
  clickTimer = setTimeout(() => { void toggle() }, 220)
}
function doubleClick() { clearTimeout(clickTimer); void command({ action: "fullscreen" }) }
function keydown(event: KeyboardEvent) {
  if (event.defaultPrevented || settings.value || subtitleSettings.value) return
  if (event.key === "Escape" && diagnostics.value && !capture.previewOpen.value) { event.preventDefault(); closeDiagnostics(); return }
  if (event.ctrlKey || event.altKey || event.metaKey || event.shiftKey || capture.previewOpen.value || shouldIgnoreGlobalPlaybackHotkeysForTarget(event.target)) return
  if (event.code === capture.keyCode.value) {
    event.preventDefault()
    if (!event.repeat && !busy.value) capture.startPress()
    immersive.revealChrome()
    return
  }
  const key = event.key.toLowerCase()
  if (!active.value && ["arrowleft", "arrowright", "arrowup", "arrowdown", "j", "l", "m"].includes(key)) return
  const action = key === " " || key === "k" ? toggle : key === "arrowleft" || key === "j" ? () => seek(-10)
    : key === "arrowright" || key === "l" ? () => seek(10) : key === "m" ? mute
    : key === "f" ? () => command({ action: "fullscreen" }) : key === "escape" && snapshot.value?.fullscreen ? () => command({ action: "fullscreen" })
    : key === "arrowup" ? () => command({ action: "volume", value: Math.min(100, (state.value?.volume ?? 0) + 5) })
    : key === "arrowdown" ? () => command({ action: "volume", value: Math.max(0, (state.value?.volume ?? 0) - 5) })
    : key === "d" ? () => { diagnostics.value = !diagnostics.value } : undefined
  if (action) { event.preventDefault(); void action(); immersive.revealChrome() }
}
function keyup(event: KeyboardEvent) {
  if (event.code !== capture.keyCode.value) return
  event.preventDefault(); capture.finishPress()
}
function startCapture(event: PointerEvent) {
  if (event.button !== 0 || busy.value) return
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
  capture.startPress()
}
function captureClick(event: MouseEvent) {
  if (event.detail === 0) void capture.capture()
}
function toggleGif() {
  if (capture.recording.value || capture.phase.value === "armed") capture.finishPress()
  else capture.startPress()
}
function cancelGif() {
  if (capture.recording.value) capture.cancelPress()
  else void capture.clipAction("cancel")
}
function onTimelineHoverMove(event: MouseEvent) {
  if (!timelineRoot.value || !canHoverTimeline.value) { progressHoverRatio.value = null; return }
  const rect = timelineRoot.value.getBoundingClientRect()
  if (!(rect.width > 0)) return
  const ratio = (event.clientX - rect.left) / rect.width
  if (!Number.isFinite(ratio)) return
  progressHoverRatio.value = Math.min(1, Math.max(0, ratio))
}
function onTimelineHoverLeave() { progressHoverRatio.value = null }
function onWindowBlur() { capture.cancelPress(); onTimelineHoverLeave() }
onMounted(async () => {
  if (!bridge) { error.value = t("failure"); return }
  unsubscribe = bridge.subscribe(receive)
  receive(await bridge.snapshot())
  await capture.preferences()
  window.addEventListener("keydown", keydown)
  window.addEventListener("keyup", keyup)
  window.addEventListener("blur", onWindowBlur)
  window.addEventListener("focus", capture.preferences)
})
onBeforeUnmount(() => {
  unsubscribe?.(); clearTimeout(clickTimer)
  immersive.dispose()
  window.removeEventListener("keydown", keydown)
  window.removeEventListener("keyup", keyup)
  window.removeEventListener("blur", onWindowBlur)
  window.removeEventListener("focus", capture.preferences)
})
</script>

<template>
  <main
    ref="surface" class="dark relative h-screen overflow-hidden text-white"
    :class="active ? 'native-player-surface' : 'bg-black'"
    @pointermove="immersive.revealChrome" @pointerdown.capture="immersive.revealChrome"
    @wheel.passive.capture="immersive.revealChrome" @focusin="immersive.revealChrome"
  >
    <div v-if="macChrome" class="mac-player-drag absolute inset-x-0 top-0 z-20 h-9" aria-hidden="true" />
    <button type="button" tabindex="-1" class="absolute inset-0 outline-none" :disabled="!active && !replayable" :aria-label="playing ? labels.pause : labels.play" @click="click" @dblclick="doubleClick" />
    <PlayerGlassHeader
      ref="playerHeader"
      :title="snapshot?.movie?.title" :code="snapshot?.movie?.code" :files="files" :file-id="state?.fileId"
      :visible="chromeShown" :mac-chrome="macChrome" :diagnostics="diagnostics" :disabled="busy"
      @select="command({ action: 'part', fileId: $event })"
    />
    <div v-if="state?.status === 'starting'" class="pointer-events-none absolute inset-0 flex items-center justify-center">
      <span role="status" class="player-glass glass-media flex items-center gap-2 rounded-full border border-white/15 px-5 py-3 text-sm">
        <Loader2 class="size-4 animate-spin motion-reduce:animate-none" aria-hidden="true" />{{ t('starting') }}
      </span>
    </div>
    <div v-if="immersive.feedback.value && !chromeShown" class="pointer-events-none absolute inset-0 flex items-center justify-center">
      <span class="player-glass glass-media rounded-full border border-white/15 px-6 py-3 text-xl tabular-nums">{{ immersive.feedback.value.label }}</span>
    </div>
    <div v-if="replayable" class="pointer-events-none absolute inset-0 flex flex-col items-center justify-center gap-4">
      <p v-if="ended" role="status" class="text-xl font-medium">{{ t('ended') }}</p>
      <Button data-player-replay size="lg" class="pointer-events-auto" :disabled="busy" @click="toggle"><RotateCcw aria-hidden="true" />{{ t('replay') }}</Button>
    </div>
    <NativePlaybackInfo v-if="diagnostics" :state="state" :lang="lang" :busy="infoBusy" :feedback="infoFeedback"
      :style="{ bottom: `${feedbackClearance}px` }" @close="closeDiagnostics" @copy="exportDiagnostics('copy')" @save="exportDiagnostics('save')" />
    <NativeClipCaptureFeedback v-if="clipFeedback" :recording="capture.recording.value" :elapsed-sec="capture.elapsedSec.value" :progress="capture.progress.value" :clip="capture.clipStatus.value" :busy="capture.busy.value"
      :style="{ bottom: `${clipBottom}px` }" @cancel="cancelGif" @retry="capture.clipAction('retry')" @dismiss="capture.dismiss" />
    <CaptureReceipt v-if="capture.receipt.value && !clipFeedback" :job="capture.receipt.value" :pending="capture.busy.value ? 1 : 0" :retryable="capture.retryable.value"
      :style="{ bottom: `${receiptBottom}px` }"
      @retry="capture.capture(true)" @view="capture.previewOpen.value = true" @dismiss="capture.dismiss" />
    <p class="sr-only" role="status" aria-live="polite">{{ capture.receipt.value ? uiT(capture.busy.value ? 'curated.captureSaving' : capture.receipt.value.committed ? 'curated.captureSaved' : 'curated.captureFailed') : '' }} {{ capture.receipt.value?.error }}</p>
    <Dialog v-model:open="capture.previewOpen.value">
      <DialogContent :portal-to="surface" :show-close-button="false" minimal-motion class="flex max-h-[90vh] flex-col sm:max-w-[90vw]" :aria-describedby="undefined">
        <DialogTitle>{{ uiT('curated.captureView') }}</DialogTitle>
        <DialogClose as-child><Button variant="ghost" size="icon" class="absolute right-3 top-3 rounded-full" :aria-label="uiT('common.close')"><X /></Button></DialogClose>
        <div class="h-[75vh]"><FrameImageViewer :src="capture.receipt.value?.preview ?? ''" :alt="capture.receipt.value?.movie.code ?? ''" /></div>
      </DialogContent>
    </Dialog>
    <footer ref="playerFooter" class="absolute inset-x-0 bottom-0 mx-auto flex max-w-[70rem] flex-col gap-3 px-4 pb-4 transition-opacity motion-reduce:transition-none sm:px-5 sm:pb-5" :class="chromeShown ? 'opacity-100' : 'pointer-events-none opacity-0 has-[:focus-visible]:pointer-events-auto has-[:focus-visible]:opacity-100'">
      <Alert v-if="error || state?.error || state?.progressError" variant="destructive" class="rounded-2xl"><AlertTitle>{{ error || state?.error || t('saveFailed') }}</AlertTitle></Alert>
      <PlayerControlPanel :elapsed="time(timelineSec)" :duration="time(state?.durationSec ?? 0)">
        <template #timeline>
          <!-- 禁用时整条时间轴一起淡出，避免 Slider 单独形成堆叠上下文，把滑块压到刻度下方。 -->
          <div ref="timelineRoot" class="relative isolate min-w-0 flex-1" :class="{ 'opacity-50': !active || busy }" @mousemove="onTimelineHoverMove" @mouseleave="onTimelineHoverLeave">
            <Slider :model-value="[timelineSec]" :max="Math.max(1, state?.durationSec ?? 0)" :step="0.1" :disabled="!active || busy" :aria-label="t('time')" class="data-[disabled]:opacity-100 [&_[data-slot=slider-thumb]]:z-20" @update:model-value="draft = $event?.[0]" @value-commit="command({ action: 'seek', value: $event?.[0] }); draft = undefined" />
            <div v-if="bufferedAheadStyle" class="pointer-events-none absolute inset-x-0 top-1/2 z-10 h-1.5 -translate-y-1/2 overflow-hidden rounded-full" aria-hidden="true">
              <div data-slot="native-player-buffered-ahead" class="absolute inset-y-0 rounded-full bg-white/26" :style="bufferedAheadStyle" />
            </div>
            <PlayerProgressFrameMarkers v-if="active && state && state.durationSec > 0 && capture.frameMarkers.value.length"
              :markers="capture.frameMarkers.value" :duration-sec="state.durationSec"
              :class="{ '[&_button]:pointer-events-none': !chromeShown || busy }" @seek="command({ action: 'seek', value: $event })" />
            <PlayerProgressHoverIndicator :ratio="canHoverTimeline ? progressHoverRatio : null" />
          </div>
        </template>
        <PlayerTransportControls in-glass-panel follow-volume-pointer :playing="playing" :disabled="!active || busy" :can-replay="ended && !busy" :volume-values="[nativeVolume.percent.value]" :volume-percent="nativeVolume.percent.value" :muted="nativeVolume.percent.value === 0" :labels="labels" @toggle="toggle" @seek-back="seek(-10)" @seek-forward="seek(10)" @mute="mute" @volume="nativeVolume.update">
          <template #previous><Button variant="ghost" size="icon" class="rounded-full" :disabled="queueIndex <= 0 || busy" :aria-label="extra.previous" @click="command({ action: 'movie', movieId: snapshot!.queue[queueIndex - 1]! })"><SkipBack /></Button></template>
          <template #next><Button variant="ghost" size="icon" class="rounded-full" :disabled="queueIndex < 0 || queueIndex >= (snapshot?.queue.length ?? 0) - 1 || busy" :aria-label="extra.next" @click="command({ action: 'movie', movieId: snapshot!.queue[queueIndex + 1]! })"><SkipForward /></Button></template>
          <Button data-player-capture variant="ghost" size="icon" class="rounded-full" :disabled="!capture.available.value || busy" :aria-label="captureLabel" :title="captureLabel" @pointerdown="startCapture" @pointerup="capture.finishPress" @pointercancel="capture.cancelPress" @click="captureClick"><Loader2 v-if="capture.busy.value" class="animate-spin motion-reduce:animate-none" /><Camera v-else /></Button>
          <Button data-player-capture variant="ghost" size="icon" class="rounded-full" :disabled="((!playing || !capture.available.value) && !capture.recording.value) || busy" :aria-label="capture.recording.value ? uiT('curated.stopClip') : 'GIF'" :title="capture.recording.value ? uiT('curated.stopClip') : 'GIF'" :aria-pressed="capture.recording.value" @click="toggleGif"><Film /></Button>
          <Button data-player-auxiliary variant="ghost" size="icon" class="rounded-full" :aria-label="extra.auto" :aria-pressed="snapshot?.autoAdvance" @click="command({ action: 'autoAdvance', enabled: !snapshot?.autoAdvance })"><Repeat2 /></Button>
          <PlayerSubtitleMenu :model-value="subtitleDisplay" :available="snapshot?.subtitles?.available ?? []" :error="subtitleError" :disabled="!active || busy" @update:model-value="updateSubtitles" @update:open="subtitleSettings = $event" />
          <PlayerPlaybackSettingsMenu native :disabled="!active || busy" :playback-rate="state?.speed ?? 1" @update:playback-rate="command({ action: 'speed', value: $event })" @update:open="settings = $event" />
          <Button data-player-auxiliary variant="ghost" size="icon" class="rounded-full" :aria-label="extra.web" :title="extra.web" @click="command({ action: 'web' })"><Monitor /></Button>
          <Button data-player-auxiliary data-native-info-trigger variant="ghost" size="icon" class="rounded-full" :aria-label="nativePlaybackInfoMessages[lang].title" :aria-pressed="diagnostics" @click="diagnostics = !diagnostics"><Info /></Button>
          <Button variant="ghost" size="icon" class="rounded-full" :aria-label="snapshot?.fullscreen ? t('exitFullscreen') : t('fullscreen')" :aria-pressed="snapshot?.fullscreen" @click="command({ action: 'fullscreen' })"><Minimize2 v-if="snapshot?.fullscreen" /><Maximize2 v-else /></Button>
        </PlayerTransportControls>
      </PlayerControlPanel>
    </footer>
  </main>
</template>

<style scoped>
.mac-player-drag { -webkit-app-region: drag; }
</style>
