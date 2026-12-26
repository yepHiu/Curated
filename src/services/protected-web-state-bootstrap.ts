import { hydratePlaybackProgress } from "@/lib/playback-progress-storage"
import { hydratePlayedMovies } from "@/lib/played-movies-storage"

interface ProtectedWebStateBootstrapOptions {
  enabled: boolean
  hydratePlaybackProgress: () => Promise<void>
  hydratePlayedMovies: () => Promise<void>
  schedule: (callback: () => void) => void
}

function scheduleWhenBrowserIdle(callback: () => void) {
  const idleCallback = (window as Window & {
    requestIdleCallback?: (idleCallback: () => void) => number
  }).requestIdleCallback

  if (typeof idleCallback === "function") {
    idleCallback(callback)
    return
  }

  window.setTimeout(callback, 0)
}

export function createProtectedWebStateBootstrap(options: ProtectedWebStateBootstrapOptions) {
  let started = false

  return {
    start() {
      if (!options.enabled || started) return
      started = true
      options.schedule(() => {
        void Promise.allSettled([
          options.hydratePlaybackProgress(),
          options.hydratePlayedMovies(),
        ])
      })
    },
    stop() {},
  }
}

export function startProtectedWebStateBootstrap(): () => void {
  const bootstrap = createProtectedWebStateBootstrap({
    enabled: import.meta.env.VITE_USE_WEB_API === "true",
    hydratePlaybackProgress,
    hydratePlayedMovies,
    schedule: scheduleWhenBrowserIdle,
  })
  bootstrap.start()
  return () => bootstrap.stop()
}
