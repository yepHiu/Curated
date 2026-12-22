import { onBeforeUnmount, watch, type Ref } from "vue"

export interface PlayerMediaSessionOptions {
  active: Ref<boolean>
  title: Ref<string>
  artist: Ref<string>
  album: Ref<string>
  artworkUrl: Ref<string>
  isPlaying: Ref<boolean>
  currentTime: Ref<number>
  duration: Ref<number>
  playbackRate: Ref<number>
  canPrevious?: Ref<boolean>
  canNext?: Ref<boolean>
  onPlay: () => void
  onPause: () => void
  onSeekDelta: (deltaSec: number) => void
  onSeekTo: (targetSec: number) => void
  onPrevious?: () => void
  onNext?: () => void
}

const SESSION_ACTIONS: MediaSessionAction[] = [
  "play",
  "pause",
  "seekbackward",
  "seekforward",
  "seekto",
  "previoustrack",
  "nexttrack",
]

function setHandlerSafe(
  session: MediaSession,
  action: MediaSessionAction,
  handler: MediaSessionActionHandler | null,
) {
  try {
    session.setActionHandler(action, handler)
  } catch {
    /* unsupported action on this browser */
  }
}

export function usePlayerMediaSession(options: PlayerMediaSessionOptions): void {
  function getSession(): MediaSession | undefined {
    if (typeof navigator === "undefined") return undefined
    return navigator.mediaSession
  }

  function clearHandlers() {
    const session = getSession()
    if (!session) return
    for (const action of SESSION_ACTIONS) {
      setHandlerSafe(session, action, null)
    }
    try {
      session.playbackState = "none"
    } catch {
      /* ignore */
    }
  }

  watch(
    [options.active, options.title, options.artist, options.album, options.artworkUrl],
    ([active, title, artist, album, artworkUrl]) => {
      const session = getSession()
      if (!session || !active || typeof MediaMetadata === "undefined") return
      try {
        session.metadata = new MediaMetadata({
          title: title || "Curated",
          artist,
          album,
          artwork: artworkUrl ? [{ src: artworkUrl }] : [],
        })
      } catch {
        /* ignore metadata assignment failures */
      }
    },
    { immediate: true },
  )

  watch(
    [options.active, options.isPlaying],
    ([active, isPlaying]) => {
      const session = getSession()
      if (!session) return
      try {
        session.playbackState = active ? (isPlaying ? "playing" : "paused") : "none"
      } catch {
        /* ignore */
      }
    },
    { immediate: true },
  )

  watch(
    [options.active, options.currentTime, options.duration, options.playbackRate],
    ([active, position, duration, playbackRate]) => {
      const session = getSession()
      if (!session || !active || typeof session.setPositionState !== "function") return
      if (!Number.isFinite(duration) || duration <= 0) return
      const safeRate = Number.isFinite(playbackRate) && playbackRate > 0 ? playbackRate : 1
      const safePos = Number.isFinite(position) ? Math.min(duration, Math.max(0, position)) : 0
      try {
        session.setPositionState({ duration, position: safePos, playbackRate: safeRate })
      } catch {
        /* ignore invalid state transition */
      }
    },
  )

  watch(
    [
      options.active,
      () => options.canPrevious?.value ?? false,
      () => options.canNext?.value ?? false,
    ],
    ([active, canPrev, canNext]) => {
      const session = getSession()
      if (!session) return
      if (!active) {
        clearHandlers()
        return
      }
      setHandlerSafe(session, "play", () => options.onPlay())
      setHandlerSafe(session, "pause", () => options.onPause())
      setHandlerSafe(session, "seekbackward", (details) => {
        options.onSeekDelta(-(details?.seekOffset ?? 10))
      })
      setHandlerSafe(session, "seekforward", (details) => {
        options.onSeekDelta(details?.seekOffset ?? 10)
      })
      setHandlerSafe(session, "seekto", (details) => {
        if (typeof details?.seekTime === "number" && Number.isFinite(details.seekTime)) {
          options.onSeekTo(details.seekTime)
        }
      })
      setHandlerSafe(session, "previoustrack", canPrev && options.onPrevious ? () => options.onPrevious!() : null)
      setHandlerSafe(session, "nexttrack", canNext && options.onNext ? () => options.onNext!() : null)
    },
    { immediate: true },
  )

  onBeforeUnmount(clearHandlers)
}
