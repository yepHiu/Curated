import { computed, onBeforeUnmount, ref, shallowReactive, shallowRef, watch, type Ref } from "vue"
import type { FrameMarkerInput } from "@/lib/player-frame-markers"
import type { DesktopPlaybackCapture, DesktopPlaybackSnapshot, DesktopPlayerBridge } from "../../electron/playback-contract"
import type { CaptureJob } from "@/composables/use-curated-capture-queue"
import { normalizeCuratedCaptureKeyCode } from "@/lib/player-shortcuts"
import { disposeCuratedCaptureFeedbackAudio, playCuratedCaptureTriggerCue } from "@/lib/curated-frames/capture-feedback-sound"
import { usePlayerClipCapture } from "@/composables/use-player-clip-capture"

type Receipt = Pick<CaptureJob, "phase" | "positionSec" | "preview" | "error" | "committed"> & { movie: { code: string } }

/** 会话切换后丢弃旧回执；保存失败的重试使用主进程保留的同一帧。 */
export function useNativeFrameCapture(bridge: DesktopPlayerBridge | undefined, snapshot: Ref<DesktopPlaybackSnapshot | undefined>,
  message: (code: string) => string) {
  const busy = ref(false), receipt = ref<Receipt>(), previewOpen = ref(false)
  const keyCode = ref("KeyC"), feedbackSoundEnabled = ref(true)
  const result = shallowRef<DesktopPlaybackCapture>()
  const markers = shallowReactive(new Map<string, FrameMarkerInput>())
  const frameMarkers = computed(() => [...markers.values()])
  let receiptTimer: ReturnType<typeof setTimeout> | undefined
  let clipTimer: ReturnType<typeof setTimeout> | undefined
  const dismissedClip = ref("")
  let disposed = false
  let generation = 0
  let prepared: Promise<DesktopPlaybackCapture | undefined> | undefined
  let pressSession = ""
  let pressed = false
  const available = computed(() => Boolean(bridge && !busy.value && snapshot.value && snapshot.value.clip?.phase !== "processing" && ["playing", "paused"].includes(snapshot.value.state.status)))
  const retryable = computed(() => available.value && result.value?.phase === "error" && receipt.value?.phase === "error")
  const clip = usePlayerClipCapture({ currentTime: computed(() => snapshot.value?.state.positionSec ?? 0),
    duration: computed(() => snapshot.value?.state.durationSec ?? 0), onClipReady: () => commit(true) })
  const recording = clip.isRecording
  const clipKey = computed(() => snapshot.value?.clip ? `${snapshot.value.sessionId}:${snapshot.value.clip.frameId}:${snapshot.value.clip.phase}` : "")
  const clipStatus = computed(() => clipKey.value !== dismissedClip.value ? snapshot.value?.clip : undefined)
  const clipFeedback = computed(() => recording.value || Boolean(clipStatus.value))

  function dismissReceipt() { clearTimeout(receiptTimer); receipt.value = undefined; result.value = undefined; previewOpen.value = false }
  function dismiss() {
    clearTimeout(clipTimer)
    dismissedClip.value = clipKey.value
    clip.reset()
    dismissReceipt()
  }
  function expire() {
    clearTimeout(receiptTimer)
    // GIF 的起始静态帧只作为同一次录制的回执，不在 GIF 提示退出后重新出现。
    if (receipt.value?.committed && !previewOpen.value && snapshot.value?.clip?.frameId !== result.value?.id) {
      receiptTimer = setTimeout(dismissReceipt, 2000)
    }
  }
  watch(() => snapshot.value?.sessionId, () => { invalidatePress(); clip.reset(); dismiss() }, { flush: "sync" })
  // 窗口初次加载时主进程还在创建播放器，等分部进入播放或暂停状态再读取。
  watch(() => {
    const current = snapshot.value
    return current && ["playing", "paused"].includes(current.state.status) ? current.sessionId : undefined
  }, async sessionId => {
    markers.clear()
    if (!bridge || !sessionId) return
    const history = await bridge.frameMarkers(sessionId).catch(() => [])
    if (disposed || snapshot.value?.sessionId !== sessionId) return
    for (const marker of history) markers.set(marker.id, marker)
  }, { immediate: true })
  // 静态帧、GIF 起始帧和重试共用保存结果。回执消失后只保留刻度，丢弃预览图。
  watch(result, frame => {
    if (frame?.phase === "saved") markers.set(frame.id, { id: frame.id, positionSec: frame.positionSec })
  })
  watch(previewOpen, expire)
  watch(clipKey, () => {
    clearTimeout(clipTimer)
    const task = snapshot.value?.clip
    if (!task) return
    clearTimeout(receiptTimer)
    clip.phase.value = task.phase === "processing" ? "processing" : task.phase === "saved" ? "success" : task.phase === "error" ? "error" : "idle"
    if (task.phase === "saved" || task.phase === "cancelled") clipTimer = setTimeout(dismiss, 1600)
  })

  async function preferences() {
    try {
      const value = await bridge?.capturePreferences()
      if (disposed || !value) return
      keyCode.value = normalizeCuratedCaptureKeyCode(value.keyCode)
      feedbackSoundEnabled.value = value.feedbackSoundEnabled
    } catch { /* 当前主页面暂不可用时保留已知偏好。 */ }
  }
  async function capture(retry = false) {
    const current = snapshot.value
    if (!bridge || !current || !available.value || pressed || prepared) return
    const candidate = result.value, preview = receipt.value?.preview ?? ""
    const retryId = retry ? candidate?.id : undefined
    if (retry && !retryable.value) return
    dismiss()
    busy.value = true
    receipt.value = { movie: { code: current.movie?.code ?? "" }, phase: "saving", committed: false,
      positionSec: retry ? candidate!.positionSec : current.state.positionSec, preview: retry ? preview : "", error: "" }
    if (!retry) { result.value = undefined; void playCuratedCaptureTriggerCue(feedbackSoundEnabled.value) }
    try {
      const next = await bridge.capture(current.sessionId, retryId)
      if (disposed || snapshot.value?.sessionId !== current.sessionId) return
      result.value = next
      receipt.value = { movie: { code: next.code }, phase: next.phase === "saved" ? "saved" : "error", committed: next.phase === "saved",
        positionSec: next.positionSec, preview: next.preview, error: next.error ? message(next.error) : "" }
      expire()
    } catch (failure) {
      if (disposed || snapshot.value?.sessionId !== current.sessionId) return
      const code = failure instanceof Error ? failure.message.match(/\b[A-Z][A-Z_0-9]{3,}\b/g)?.at(-1) : undefined
      receipt.value = { ...receipt.value!, phase: "error", error: message(code ?? "CAPTURE_FAILED") }
    } finally { busy.value = false }
  }
  function startPress() {
    if (!bridge || !available.value || pressed || prepared || previewOpen.value) return
    dismiss()
    const current = snapshot.value!
    const epoch = ++generation
    pressSession = current.sessionId; pressed = true
    void playCuratedCaptureTriggerCue(feedbackSoundEnabled.value)
    clip.startPress()
    prepared = bridge.prepareCapture(pressSession).then(async frame => {
      if (disposed || epoch !== generation || snapshot.value?.sessionId !== current.sessionId) {
        await bridge.discardCapture(current.sessionId, frame.id).catch(() => {})
        return undefined
      }
      // 以引擎冻结帧的真实时间修正起点，避免 IPC/编码耗时混入媒体范围。
      clip.startSec.value = frame.positionSec
      return frame
    }).catch(failure => {
      if (epoch === generation && !disposed) {
        clip.cancelPress(); pressed = false; prepared = undefined
        receipt.value = { movie: { code: current.movie?.code ?? "" }, positionSec: current.state.positionSec, preview: "", phase: "error", committed: false,
          error: message(failure instanceof Error ? failure.message.match(/\b[A-Z][A-Z_0-9]{3,}\b/g)?.at(-1) ?? "CAPTURE_FAILED" : "CAPTURE_FAILED") }
      }
      return undefined
    })
  }
  async function commit(gif: boolean) {
    const pending = prepared, epoch = generation, sessionId = pressSession
    if (!pending || !bridge) return
    pressed = false
    busy.value = true
    try {
      const frame = await pending
      if (!frame || epoch !== generation || snapshot.value?.sessionId !== sessionId || disposed) return
      receipt.value = { movie: { code: frame.code }, positionSec: frame.positionSec, preview: frame.preview, phase: "saving", committed: false, error: "" }
      const next = await bridge.commitCapture(sessionId, frame.id, gif)
      if (epoch !== generation || snapshot.value?.sessionId !== sessionId || disposed) return
      result.value = next
      receipt.value = { movie: { code: next.code }, positionSec: next.positionSec, preview: next.preview, phase: next.phase === "saved" ? "saved" : "error",
        committed: next.phase === "saved", error: next.error ? message(next.error) : "" }
      if (snapshot.value.clip?.frameId !== next.id) clip.reset()
      expire()
    } catch (failure) {
      if (epoch === generation && !disposed) {
        clip.reset()
        receipt.value = { ...receipt.value!, phase: "error", error: message(failure instanceof Error ? failure.message.match(/\b[A-Z][A-Z_0-9]{3,}\b/g)?.at(-1) ?? "CAPTURE_FAILED" : "CAPTURE_FAILED") }
      }
    } finally { if (prepared === pending) prepared = undefined; busy.value = false }
  }
  function finishPress() {
    if (!pressed) return
    const finished = clip.finishPress()
    if (!finished.wasLongPress && !clip.consumeClick()) void commit(false)
  }
  function invalidatePress() {
    const pending = prepared, sessionId = pressSession
    generation++; pressed = false; prepared = undefined
    clip.cancelPress()
    if (pending && bridge) void pending.then(frame => frame && bridge.discardCapture(sessionId, frame.id)).catch(() => {})
  }
  function cancelPress() {
    if (pressed) invalidatePress()
  }
  async function clipAction(action: "cancel" | "retry") {
    const current = snapshot.value
    if (!current || !bridge || busy.value) return
    busy.value = true
    try { await (action === "cancel" ? bridge.cancelClip(current.sessionId) : bridge.retryClip(current.sessionId)) }
    catch { /* 主进程快照保留当前任务结果，切会话的迟到操作不显示。 */ }
    finally { busy.value = false }
  }
  onBeforeUnmount(() => { disposed = true; invalidatePress(); dismiss(); disposeCuratedCaptureFeedbackAudio() })
  return { busy, receipt, frameMarkers, previewOpen, keyCode, available, retryable, capture, dismiss, preferences, startPress, finishPress, cancelPress,
    recording, phase: clip.phase, elapsedSec: clip.elapsedSec, progress: clip.progress, clipStatus, clipFeedback, clipAction }
}
