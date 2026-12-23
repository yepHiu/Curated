import type { ComputedRef, Ref } from "vue"
import { getCuratedCaptureKeyCode } from "@/lib/curated-frames/settings-storage"
import { shouldIgnoreGlobalPlaybackHotkeysForTarget } from "@/lib/player-shortcuts"

export interface UsePlayerHotkeysOptions {
  foreground: ComputedRef<boolean>
  playbackSrc: Ref<string | null>
  surfaceRef: Ref<HTMLElement | null>
  pipSupported: Ref<boolean>
  seekBackwardStep: ComputedRef<number>
  seekForwardStep: ComputedRef<number>
  hasContextMenu: () => boolean
  closeContextMenu: () => void
  hasPlaylistPanel: () => boolean
  closePlaylistPanel: () => void
  togglePlayPause: () => Promise<void> | void
  seekDelta: (deltaSec: number) => void
  stepFrame: (direction: -1 | 1) => void
  togglePictureInPicture: () => Promise<void> | void
  toggleMute: () => void
  adjustVolume: (delta: number) => void
  beginCuratedPress: () => void
  finishCuratedKeyup: () => void
}

export function usePlayerHotkeys(options: UsePlayerHotkeysOptions) {
  /** 仅前台播放面处理快捷键，后台小窗不接管其它页面的输入。 */
  function onPlaybackKeydown(e: KeyboardEvent) {
    if (!options.foreground.value) return
    if (options.hasContextMenu() && e.key === "Escape") {
      e.preventDefault()
      options.closeContextMenu()
      return
    }
    if (options.hasPlaylistPanel() && e.key === "Escape") {
      e.preventDefault()
      options.closePlaylistPanel()
      return
    }
    if (!options.playbackSrc.value) return
    if (e.ctrlKey || e.metaKey || e.altKey) return
    if (shouldIgnoreGlobalPlaybackHotkeysForTarget(e.target)) return

    switch (e.code) {
      case "Space":
      case "KeyK":
        e.preventDefault()
        void options.togglePlayPause()
        break
      case "ArrowLeft":
      case "KeyJ":
        e.preventDefault()
        options.seekDelta(-options.seekBackwardStep.value)
        break
      case "ArrowRight":
      case "KeyL":
        e.preventDefault()
        options.seekDelta(options.seekForwardStep.value)
        break
      case "KeyD":
        e.preventDefault()
        options.stepFrame(-1)
        break
      case "KeyF":
        e.preventDefault()
        options.stepFrame(1)
        break
      case "KeyP":
        if (options.pipSupported.value && !e.repeat) {
          e.preventDefault()
          void options.togglePictureInPicture()
        }
        break
      case "KeyM":
        e.preventDefault()
        options.toggleMute()
        break
      case "ArrowUp":
        e.preventDefault()
        options.adjustVolume(5)
        break
      case "ArrowDown":
        e.preventDefault()
        options.adjustVolume(-5)
        break
      case "Escape":
        if (
          document.fullscreenElement &&
          options.surfaceRef.value &&
          document.fullscreenElement === options.surfaceRef.value
        ) {
          e.preventDefault()
          void document.exitFullscreen()
        }
        break
      default:
        if (e.code === getCuratedCaptureKeyCode()) {
          e.preventDefault()
          if (!e.repeat) options.beginCuratedPress()
        }
        break
    }
  }

  /** 前台按键抬起完成萃取操作，后台不消费当前页面事件。 */
  function onPlaybackKeyup(e: KeyboardEvent) {
    if (!options.foreground.value) return
    if (e.code !== getCuratedCaptureKeyCode()) return
    if (!options.playbackSrc.value || e.ctrlKey || e.metaKey || e.altKey) return
    if (shouldIgnoreGlobalPlaybackHotkeysForTarget(e.target)) return
    e.preventDefault()
    options.finishCuratedKeyup()
  }

  return {
    onPlaybackKeydown,
    onPlaybackKeyup,
  }
}
