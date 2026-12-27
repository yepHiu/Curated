import { computed, nextTick, ref, watch, type ComputedRef, type Ref } from "vue"
import type { PlaybackDescriptorDTO } from "@/api/types"
import { copyTextToClipboard } from "@/lib/clipboard"
import type { HlsInstance, HlsLevel } from "@/lib/hls-player"
import { nativePlaybackInfoMessages } from "@/lib/native-playback-info"
import { playbackInfoText, webPlaybackInfoGroups } from "@/lib/web-playback-info"
import {
  formatBitrateLabel,
  formatCountLabel,
  formatEncoderSpeedLabel,
  formatFpsLabel,
  formatPercentLabel,
  formatReasonLabel,
  formatResolutionLabel,
  formatSeekKindLabel,
  formatSessionKindLabel,
  formatSourceFormatLabel,
  formatTimecodeLabel,
  formatTranscodeProfileLabel,
} from "@/lib/player-playback-stats-format"
import {
  applyHlsBandwidthEstimateToPlaybackStats,
  applyHlsFragmentToPlaybackStats,
  applyHlsLevelToPlaybackStats,
  applyVideoDimensionsToPlaybackStats,
  createEmptyPlaybackStats,
  getHlsLevelFrameRate,
  toFiniteNumber,
  type PlaybackStatsSnapshot,
} from "@/lib/player-playback-stats"
import type { LibraryService } from "@/services/contracts/library-service"

export interface SessionDiagnosticsState {
  encoderSpeed: string
  writtenDurationSec: number | null
  lastSeekKind: string
}

export interface UsePlayerStatsDiagnosticsOptions {
  libraryService: Pick<LibraryService, "getPlaybackSession">
  locale: Ref<string>
  videoRef: Ref<HTMLVideoElement | null>
  surfaceRef: Ref<HTMLElement | null>
  playbackSrc: Ref<string | null>
  playbackDescriptor: Ref<PlaybackDescriptorDTO | null>
  playbackError: Ref<string>
  isPlaying: Ref<boolean>
  currentTime: Ref<number>
  displayedCurrentTimeSec: ComputedRef<number>
  totalDurationSec: ComputedRef<number>
  progressPercent: ComputedRef<number>
  fileBasename: ComputedRef<string>
  pipSupported: Ref<boolean>
  isPipActive: Ref<boolean>
  volumePercent: ComputedRef<number>
  playbackMuted: Ref<boolean>
  getHlsInstance: () => HlsInstance | null
  isPlaybackDisposed: () => boolean
  onSessionUnavailable: (unavailable: boolean) => void
  onFatalHlsError: (errorType: string) => void
  onRestorePreviousPlayback: () => boolean
  closePlayerContextMenu: () => void
  onHlsLevelFrameRate: (fps: number | null) => void
  onFrameStepObserve: (
    metadata: { mediaTime: number; presentedFrames: number },
    isActive: boolean,
  ) => void
  onFrameStepInterrupt: () => void
}

const SESSION_DIAGNOSTICS_POLL_MS = 1000

export function usePlayerStatsDiagnostics(options: UsePlayerStatsDiagnosticsOptions) {
  const detailedStatsVisible = ref(false)
  const statsExportBusy = ref(false)
  const statsExportFeedback = ref("")

  const playbackStats = ref<PlaybackStatsSnapshot>(createEmptyPlaybackStats())
  const sessionDiagnostics = ref<SessionDiagnosticsState>({
    encoderSpeed: "",
    writtenDurationSec: null,
    lastSeekKind: "",
  })

  let detachHlsStatsListeners: (() => void) | null = null
  let sessionDiagnosticsPollId: number | null = null
  let sessionDiagnosticsPollGen = 0
  let frameCallbackId: number | null = null
  let fallbackFpsTimer: number | null = null
  let fpsSampleWindowStartAt = 0
  let fpsSampleFrameCount = 0
  let fallbackLastDecodedFrames = 0
  let fallbackLastDecodedAt = 0

  const infoLocale = computed(() =>
    options.locale.value === "ja" ? "ja" : options.locale.value === "en" ? "en" : "zh-CN",
  )

  const statsLabels = computed(() => nativePlaybackInfoMessages[infoLocale.value])

  function stopSessionDiagnosticsPoll() {
    if (sessionDiagnosticsPollId !== null) {
      window.clearInterval(sessionDiagnosticsPollId)
      sessionDiagnosticsPollId = null
    }
  }

  function invalidateSessionDiagnosticsPoll() {
    sessionDiagnosticsPollGen += 1
  }

  function markHlsSeekKind(kind: "reuse" | "swap") {
    sessionDiagnostics.value = {
      ...sessionDiagnostics.value,
      lastSeekKind: kind,
    }
  }

  async function refreshSessionDiagnostics(sessionId: string, gen: number) {
    const status = await options.libraryService.getPlaybackSession(sessionId)
    if (gen !== sessionDiagnosticsPollGen) return
    if (!status) return
    const unavailable = ["expired", "failed", "stopped", "closed", "replaced"].includes(status.state ?? "")
    options.onSessionUnavailable(unavailable)
    const localKind = sessionDiagnostics.value.lastSeekKind
    const written = status.writtenDurationSec
    sessionDiagnostics.value = {
      encoderSpeed: status.encoderSpeed?.trim() || sessionDiagnostics.value.encoderSpeed,
      writtenDurationSec:
        written != null && Number.isFinite(written) ? written : sessionDiagnostics.value.writtenDurationSec,
      lastSeekKind: localKind === "reuse" ? "reuse" : status.lastSeekKind?.trim() || localKind,
    }
  }

  function syncSessionDiagnosticsPoll() {
    stopSessionDiagnosticsPoll()
    const sessionId = options.playbackDescriptor.value?.sessionId?.trim() || ""
    if (!sessionId || options.playbackDescriptor.value?.mode !== "hls") {
      sessionDiagnosticsPollGen += 1
      sessionDiagnostics.value = {
        encoderSpeed: "",
        writtenDurationSec: null,
        lastSeekKind: "",
      }
      return
    }
    const gen = ++sessionDiagnosticsPollGen
    void refreshSessionDiagnostics(sessionId, gen)
    sessionDiagnosticsPollId = window.setInterval(() => {
      void refreshSessionDiagnostics(sessionId, gen)
    }, SESSION_DIAGNOSTICS_POLL_MS)
  }

  watch(
    () => options.playbackDescriptor.value?.sessionId,
    () => {
      syncSessionDiagnosticsPoll()
    },
    { immediate: true },
  )

  function toggleDetailedStats() {
    if (!options.playbackSrc.value) return
    detailedStatsVisible.value = !detailedStatsVisible.value
    statsExportFeedback.value = ""
    options.closePlayerContextMenu()
  }

  function closeDetailedStats() {
    detailedStatsVisible.value = false
    void nextTick(() =>
      options.surfaceRef.value
        ?.querySelector<HTMLButtonElement>("[data-web-info-trigger]")
        ?.focus({ preventScroll: true }),
    )
  }

  function resetPlaybackStats() {
    playbackStats.value = createEmptyPlaybackStats()
    stopFpsTracking()
  }

  function refreshPlaybackStatsFromVideo() {
    const v = options.videoRef.value
    if (!v) return
    playbackStats.value = applyVideoDimensionsToPlaybackStats(
      playbackStats.value,
      v.videoWidth,
      v.videoHeight,
    )
  }

  function updatePlaybackStatsFromHlsLevel(level?: HlsLevel | null) {
    options.onHlsLevelFrameRate(getHlsLevelFrameRate(level))
    playbackStats.value = applyHlsLevelToPlaybackStats(playbackStats.value, level)
  }

  function updatePlaybackStatsFromHlsBandwidthEstimate(value: unknown) {
    playbackStats.value = applyHlsBandwidthEstimateToPlaybackStats(playbackStats.value, value)
  }

  function updatePlaybackStatsFromHlsFragment(data?: unknown) {
    playbackStats.value = applyHlsFragmentToPlaybackStats(playbackStats.value, data)
  }

  function detachHlsStats() {
    detachHlsStatsListeners?.()
    detachHlsStatsListeners = null
  }

  function bindHlsStats(
    player: HlsInstance,
    events?: Record<string, string>,
    bindOptions: { onManifestParsed?: () => void } = {},
  ) {
    detachHlsStats()
    const on = player.on
    if (!on || !events) return

    const extractLevelIndex = (data?: unknown): number | null => {
      if (typeof data !== "object" || data === null) {
        return null
      }
      const explicitLevel =
        "level" in data ? toFiniteNumber((data as { level?: unknown }).level) : null
      if (explicitLevel !== null && explicitLevel >= 0) {
        return explicitLevel
      }
      if ("frag" in data && typeof (data as { frag?: unknown }).frag === "object") {
        const fragLevel = toFiniteNumber(
          ((data as { frag?: Record<string, unknown> }).frag ?? null)?.level,
        )
        if (fragLevel !== null && fragLevel >= 0) {
          return fragLevel
        }
      }
      return null
    }

    const updateCurrentLevelStats = (data?: unknown) => {
      const levels = player.levels
      if (!Array.isArray(levels) || levels.length === 0) return

      const levelCandidates = [
        extractLevelIndex(data),
        toFiniteNumber(player.currentLevel),
        toFiniteNumber(player.loadLevel),
        toFiniteNumber(player.nextLoadLevel),
        toFiniteNumber(player.nextLevel),
      ]
      const resolvedLevelIndex = levelCandidates.find(
        (levelIndex) => levelIndex !== null && levelIndex >= 0 && levelIndex < levels.length,
      )

      if (resolvedLevelIndex != null) {
        updatePlaybackStatsFromHlsLevel(levels[resolvedLevelIndex] ?? null)
      }
      updatePlaybackStatsFromHlsBandwidthEstimate(player.bandwidthEstimate)
    }

    const listeners: Array<{ event: string; handler: (event: string, data?: unknown) => void }> = []
    const register = (eventName: string | undefined, handler: (event: string, data?: unknown) => void) => {
      if (!eventName) return
      on.call(player, eventName, handler)
      listeners.push({ event: eventName, handler })
    }

    register(events.MANIFEST_PARSED, () => {
      updateCurrentLevelStats()
      bindOptions.onManifestParsed?.()
    })
    register(events.LEVEL_SWITCHED, (_event, data) => {
      updateCurrentLevelStats(data)
    })
    register(events.FRAG_CHANGED, (_event, data) => {
      updateCurrentLevelStats(data)
      refreshPlaybackStatsFromVideo()
    })
    register(events.FRAG_LOADED, (_event, data) => {
      updatePlaybackStatsFromHlsFragment(data)
      updateCurrentLevelStats(data)
    })
    register(events.FRAG_BUFFERED, (_event, data) => {
      updatePlaybackStatsFromHlsFragment(data)
      updateCurrentLevelStats(data)
    })
    register(events.ERROR, (_event, data) => {
      const fatal =
        typeof data === "object" &&
        data !== null &&
        "fatal" in data &&
        (data as { fatal?: unknown }).fatal === true
      if (!fatal) return
      if (options.getHlsInstance() !== player || options.isPlaybackDisposed()) return
      if (options.onRestorePreviousPlayback()) return
      const type = (data as { type?: unknown }).type
      options.onFatalHlsError(typeof type === "string" ? type : "session")
    })

    detachHlsStatsListeners = () => {
      if (!player.off) return
      for (const listener of listeners) {
        player.off(listener.event, listener.handler)
      }
    }
  }

  function stopFpsTracking() {
    options.onFrameStepInterrupt()
    const v = options.videoRef.value
    if (frameCallbackId !== null && v && typeof v.cancelVideoFrameCallback === "function") {
      v.cancelVideoFrameCallback(frameCallbackId)
    }
    frameCallbackId = null
    if (fallbackFpsTimer !== null) {
      clearInterval(fallbackFpsTimer)
      fallbackFpsTimer = null
    }
    fpsSampleWindowStartAt = 0
    fpsSampleFrameCount = 0
    fallbackLastDecodedFrames = 0
    fallbackLastDecodedAt = 0
  }

  function startFpsTracking() {
    stopFpsTracking()
    const v = options.videoRef.value
    if (!v || !options.playbackSrc.value) return

    if (typeof v.requestVideoFrameCallback === "function") {
      const onFrame: VideoFrameRequestCallback = (now, metadata) => {
        const currentVideo = options.videoRef.value
        if (!currentVideo || currentVideo !== v || !options.playbackSrc.value) return
        options.onFrameStepObserve(metadata, !currentVideo.paused && !currentVideo.seeking)
        if (fpsSampleWindowStartAt === 0) {
          fpsSampleWindowStartAt = now
        }
        fpsSampleFrameCount += 1
        const elapsed = now - fpsSampleWindowStartAt
        if (elapsed >= 1000) {
          playbackStats.value = {
            ...playbackStats.value,
            fps: Number((fpsSampleFrameCount / (elapsed / 1000)).toFixed(2)),
          }
          fpsSampleWindowStartAt = now
          fpsSampleFrameCount = 0
        }
        frameCallbackId = currentVideo.requestVideoFrameCallback(onFrame)
      }
      frameCallbackId = v.requestVideoFrameCallback(onFrame)
      return
    }

    if (typeof v.getVideoPlaybackQuality !== "function") return

    fallbackFpsTimer = window.setInterval(() => {
      const currentVideo = options.videoRef.value
      if (!currentVideo || currentVideo !== v || !options.playbackSrc.value) return
      const quality = currentVideo.getVideoPlaybackQuality()
      const now = performance.now()
      const decodedFrames = quality.totalVideoFrames
      options.onFrameStepObserve(
        { mediaTime: currentVideo.currentTime, presentedFrames: decodedFrames },
        !currentVideo.paused && !currentVideo.seeking,
      )
      if (fallbackLastDecodedAt > 0) {
        const elapsed = now - fallbackLastDecodedAt
        const frameDelta = decodedFrames - fallbackLastDecodedFrames
        if (elapsed >= 500 && frameDelta >= 0) {
          playbackStats.value = {
            ...playbackStats.value,
            fps: Number((frameDelta / (elapsed / 1000)).toFixed(2)),
          }
        }
      }
      fallbackLastDecodedFrames = decodedFrames
      fallbackLastDecodedAt = now
    }, 1000)
  }

  const playbackStateLabel = computed(() => {
    if (options.playbackError.value) return "Error"
    if (!options.playbackSrc.value) return "Idle"
    if (
      options.totalDurationSec.value > 0 &&
      options.currentTime.value >= Math.max(0, options.totalDurationSec.value - 0.15)
    ) {
      return "Ended"
    }
    return options.isPlaying.value ? "Playing" : "Paused"
  })

  const pipStatusLabel = computed(() => {
    if (!options.pipSupported.value) return "Unsupported"
    return options.isPipActive.value ? "On" : "Off"
  })

  const volumeStatusLabel = computed(() => {
    if (options.playbackMuted.value) return "Muted"
    return `${Math.round(options.volumePercent.value)}%`
  })

  const currentPlaybackBitrateLabel = computed(() =>
    formatBitrateLabel(
      options.playbackDescriptor.value?.mode === "hls"
        ? playbackStats.value.currentBitrateKbps ??
            playbackStats.value.bandwidthEstimateKbps ??
            playbackStats.value.videoBitrateKbps
        : playbackStats.value.videoBitrateKbps,
    ),
  )

  const bandwidthEstimateLabel = computed(() =>
    formatBitrateLabel(playbackStats.value.bandwidthEstimateKbps),
  )

  const currentTimeRangeLabel = computed(() =>
    `${formatTimecodeLabel(options.displayedCurrentTimeSec.value)} / ${formatTimecodeLabel(options.totalDurationSec.value)}`,
  )

  const resumePositionLabel = computed(() =>
    formatTimecodeLabel(options.playbackDescriptor.value?.resumePositionSec),
  )

  const detailedStatsModeLabel = computed(() => {
    const descriptor = options.playbackDescriptor.value
    const mode = descriptor?.mode
    if (mode === "hls") {
      if (descriptor?.sessionKind === "remux-hls") return "HLS (Remux)"
      if (descriptor?.sessionKind === "transcode-hls") return "HLS (Transcode)"
      return "HLS"
    }
    if (mode === "native") return "Native"
    if (mode === "direct") return "Direct"
    return "N/A"
  })

  const playbackStatsRows = computed(() => {
    const descriptor = options.playbackDescriptor.value
    const rows = [
      { key: "state", label: "State", value: playbackStateLabel.value },
      { key: "mode", label: "Mode", value: detailedStatsModeLabel.value },
      { key: "session-kind", label: "Session", value: formatSessionKindLabel(descriptor?.sessionKind) },
      { key: "file", label: "File", value: options.fileBasename.value || "N/A" },
      { key: "mime", label: "MIME Type", value: descriptor?.mimeType?.trim() || "N/A" },
      { key: "transcode-profile", label: "Transcoder", value: formatTranscodeProfileLabel(descriptor?.transcodeProfile) },
      { key: "encoder-speed", label: "Encoder Speed", value: formatEncoderSpeedLabel(sessionDiagnostics.value.encoderSpeed) },
      { key: "written-window", label: "Written Window", value: formatTimecodeLabel(sessionDiagnostics.value.writtenDurationSec) },
      { key: "last-seek", label: "Last Seek", value: formatSeekKindLabel(sessionDiagnostics.value.lastSeekKind) },
      { key: "reason-code", label: "Reason Code", value: formatReasonLabel(descriptor?.reasonCode) },
      { key: "reason", label: "Reason", value: formatReasonLabel(descriptor?.reasonMessage ?? descriptor?.reason) },
      { key: "source-format", label: "Source Format", value: formatSourceFormatLabel(descriptor) },
      { key: "current", label: "Current / Total", value: currentTimeRangeLabel.value },
      { key: "progress", label: "Progress", value: formatPercentLabel(options.progressPercent.value) },
      { key: "resume", label: "Resume At", value: resumePositionLabel.value },
      { key: "volume", label: "Volume", value: volumeStatusLabel.value },
      { key: "pip", label: "Picture-in-Picture", value: pipStatusLabel.value },
      { key: "direct-play", label: "Direct Play", value: descriptor?.canDirectPlay ? "Yes" : "No" },
      { key: "audio-tracks", label: "Audio Tracks", value: formatCountLabel(descriptor?.audioTracks?.length) },
      { key: "subtitle-tracks", label: "Subtitle Tracks", value: formatCountLabel(descriptor?.subtitleTracks?.length) },
      { key: "audio", label: "Audio Bitrate", value: formatBitrateLabel(playbackStats.value.audioBitrateKbps) },
      {
        key: "video-current",
        label: descriptor?.mode === "hls" ? "Current Bitrate" : "Video Bitrate",
        value: currentPlaybackBitrateLabel.value,
      },
      {
        key: "resolution",
        label: "Resolution",
        value: formatResolutionLabel(playbackStats.value.width, playbackStats.value.height),
      },
      { key: "fps", label: "Frame Rate", value: formatFpsLabel(playbackStats.value.fps) },
    ]

    if (descriptor?.mode === "hls") {
      rows.splice(
        rows.length - 2,
        0,
        {
          key: "video-variant",
          label: "Variant Target",
          value: formatBitrateLabel(playbackStats.value.videoBitrateKbps),
        },
        {
          key: "bandwidth",
          label: "Bandwidth Estimate",
          value: bandwidthEstimateLabel.value,
        },
      )
    }

    return rows
  })

  const playbackStatsGroups = computed(() =>
    webPlaybackInfoGroups(playbackStatsRows.value, infoLocale.value),
  )

  async function exportPlaybackInfo(action: "copy" | "save") {
    if (statsExportBusy.value) return
    statsExportBusy.value = true
    statsExportFeedback.value = ""
    const text = playbackInfoText(statsLabels.value.title, playbackStatsGroups.value)
    try {
      if (action === "copy") {
        await copyTextToClipboard(text)
        statsExportFeedback.value = statsLabels.value.copied
      } else {
        const url = URL.createObjectURL(new Blob([text], { type: "text/plain;charset=utf-8" }))
        const link = document.createElement("a")
        link.href = url
        link.download = "curated-playback-info.txt"
        document.body.append(link)
        try {
          link.click()
        } finally {
          link.remove()
          window.setTimeout(() => URL.revokeObjectURL(url), 1000)
        }
        statsExportFeedback.value = statsLabels.value.saved
      }
    } catch {
      statsExportFeedback.value = statsLabels.value.failed
    } finally {
      statsExportBusy.value = false
    }
  }

  return {
    detailedStatsVisible,
    statsExportBusy,
    statsExportFeedback,
    statsLabels,
    playbackStats,
    sessionDiagnostics,
    playbackStatsGroups,
    toggleDetailedStats,
    closeDetailedStats,
    exportPlaybackInfo,
    stopSessionDiagnosticsPoll,
    invalidateSessionDiagnosticsPoll,
    markHlsSeekKind,
    resetPlaybackStats,
    refreshPlaybackStatsFromVideo,
    detachHlsStats,
    bindHlsStats,
    stopFpsTracking,
    startFpsTracking,
  }
}
