import { computed, type ComputedRef, type Ref } from "vue"
import { moviePlaybackAbsoluteUrl } from "@/api/playback-url"
import { pushAppToast } from "@/composables/use-app-toast"
import type { Movie } from "@/domain/movie/types"
import {
  buildNativePlayerLaunchUrl,
  looksLikeBrowserProtocolLaunchTarget,
  normalizeNativePlayerPresetForBrowserLaunch,
  resolveNativePlayerBrowserTemplate,
} from "@/lib/native-player-launch"
import type { LibraryService } from "@/services/contracts/library-service"

export interface UsePlayerNativeLaunchOptions {
  libraryService: Pick<LibraryService, "playerSettings">
  t: (key: string, params?: Record<string, unknown>) => string
  movie: ComputedRef<Movie>
  selectedFileId: ComputedRef<string | undefined>
  playbackSrc: Ref<string | null>
  currentTime: Ref<number>
  formatClientError: (err: unknown, fallback: string) => string
  onAfterLaunchRequested: () => Promise<void> | void
}

export function usePlayerNativeLaunch(options: UsePlayerNativeLaunchOptions) {
  const nativePlayerPreset = computed(() =>
    normalizeNativePlayerPresetForBrowserLaunch(
      options.libraryService.playerSettings.value.nativePlayerPreset,
      options.libraryService.playerSettings.value.nativePlayerCommand,
    ),
  )

  const nativePlayerLabel = computed(() => {
    switch (nativePlayerPreset.value) {
      case "potplayer":
        return "PotPlayer"
      case "mpv":
        return "MPV"
      case "custom":
      default:
        return options.t("player.externalPlayer")
    }
  })

  /** 协议播放携带当前文件 URL、路径及时间。 */
  async function openNativePlayer() {
    if (!options.playbackSrc.value) return
    if (options.libraryService.playerSettings.value.nativePlayerEnabled === false) {
      pushAppToast(options.t("player.nativeLaunchDisabled", { player: nativePlayerLabel.value }), {
        variant: "warning",
        durationMs: 4200,
      })
      return
    }
    const template = resolveNativePlayerBrowserTemplate(nativePlayerPreset.value)
    if (!template.trim()) {
      pushAppToast(options.t("player.nativeLaunchTemplateMissing", { player: nativePlayerLabel.value }), {
        variant: "warning",
        durationMs: 5200,
      })
      return
    }

    const movie = options.movie.value
    const fileId = options.selectedFileId.value
    const launchTarget = buildNativePlayerLaunchUrl(template, {
      url: moviePlaybackAbsoluteUrl(movie.id, fileId),
      path: movie.files?.find((file) => file.id === fileId)?.location ?? movie.location,
      movieId: movie.id,
      code: movie.code,
      startSec: options.currentTime.value,
      startMs: Math.round(options.currentTime.value * 1000),
    })

    if (!looksLikeBrowserProtocolLaunchTarget(launchTarget)) {
      pushAppToast(options.t("player.nativeLaunchTargetInvalid", { player: nativePlayerLabel.value }), {
        variant: "destructive",
        durationMs: 5200,
      })
      return
    }

    let pageHidden = false
    const onVisibilityChange = () => {
      if (document.visibilityState === "hidden") {
        pageHidden = true
      }
    }

    try {
      document.addEventListener("visibilitychange", onVisibilityChange)
      const anchor = document.createElement("a")
      anchor.href = launchTarget
      anchor.rel = "noopener"
      anchor.style.display = "none"
      document.body.appendChild(anchor)
      anchor.click()
      anchor.remove()
      void options.onAfterLaunchRequested()
      pushAppToast(options.t("player.nativeLaunchRequested", { player: nativePlayerLabel.value }), {
        variant: "success",
        durationMs: 3200,
      })
      window.setTimeout(() => {
        if (!pageHidden && document.visibilityState === "visible") {
          pushAppToast(options.t("player.nativeLaunchStillHere", { player: nativePlayerLabel.value }), {
            variant: "warning",
            durationMs: 5600,
          })
        }
      }, 1400)
    } catch (err) {
      pushAppToast(
        options.formatClientError(err, options.t("player.nativeLaunchFailed", { player: nativePlayerLabel.value })),
        {
          variant: "destructive",
        },
      )
    } finally {
      window.setTimeout(() => {
        document.removeEventListener("visibilitychange", onVisibilityChange)
      }, 2200)
    }
  }

  return {
    nativePlayerPreset,
    nativePlayerLabel,
    openNativePlayer,
  }
}
