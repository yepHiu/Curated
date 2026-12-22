import { computed, ref, type Ref } from "vue"
import { getPlayerAudioPrefs, savePlayerAudioPrefs } from "@/lib/player-volume-storage"

export interface UsePlayerVolumeOptions {
  videoRef: Ref<HTMLVideoElement | null>
  onVolumeFeedback: (percent: number) => void
}

export function usePlayerVolume(options: UsePlayerVolumeOptions) {
  const initialAudio = getPlayerAudioPrefs()
  const volume = ref([initialAudio.volumePercent])
  const playbackMuted = ref(initialAudio.muted)

  const volumePercent = computed(() => volume.value[0] ?? 0)
  const volumeSliderDisplay = computed(() => (playbackMuted.value ? [0] : volume.value))
  const volumePercentLabel = computed(() => (playbackMuted.value ? 0 : volumePercent.value))
  const volumeIconIsMuted = computed(() => volumePercent.value <= 0 || playbackMuted.value)

  function applyAudioToVideo(video: HTMLVideoElement) {
    const pct = volume.value[0] ?? 100
    video.volume = pct / 100
    video.muted = playbackMuted.value
  }

  function onVolumeSlider(vols?: number[]) {
    if (!vols?.length) return
    const pct = Math.max(0, Math.min(100, Math.round(vols[0] ?? 100)))
    // 静音时滑块展示为 0，忽略同步产生的 [0]，避免把底层音量清零
    if (playbackMuted.value && pct === 0) {
      return
    }
    volume.value = [pct]
    if (pct === 0) {
      playbackMuted.value = false
    }
    const v = options.videoRef.value
    if (v) {
      v.volume = pct / 100
      if (v.volume > 0) {
        v.muted = false
        playbackMuted.value = false
      } else {
        v.muted = false
      }
    }
    savePlayerAudioPrefs({
      volumePercent: pct,
      muted: playbackMuted.value,
    })
  }

  function toggleMute() {
    const v = options.videoRef.value
    if (!v) return
    v.muted = !v.muted
    playbackMuted.value = v.muted
    savePlayerAudioPrefs({
      volumePercent: volume.value[0] ?? 100,
      muted: playbackMuted.value,
    })
  }

  function adjustVolume(delta: number) {
    const v = options.videoRef.value
    if (!v) return
    const cur = volume.value[0] ?? 100
    const next = Math.max(0, Math.min(100, Math.round(cur + delta)))
    onVolumeSlider([next])
    options.onVolumeFeedback(next)
  }

  return {
    volume,
    playbackMuted,
    volumePercent,
    volumeSliderDisplay,
    volumePercentLabel,
    volumeIconIsMuted,
    applyAudioToVideo,
    onVolumeSlider,
    toggleMute,
    adjustVolume,
  }
}
