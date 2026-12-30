import { movies } from "./media"
import { connection } from "./workspace"

// Install before evaluating any product imports. Each preview document has its
// own module graph, storage, and disposable desktop stand-ins.
function memoryStorage(): Storage {
  const items = new Map<string, string>()
  return {
    get length() { return items.size },
    key: index => [...items.keys()][index] ?? null,
    getItem: key => items.get(key) ?? null,
    setItem(key, value) { items.set(key, String(value)) },
    removeItem(key) { items.delete(key) },
    clear() { items.clear() },
  }
}

export async function isolatePreview(desktop: boolean, locale: string) {
  const { IDBFactory } = await import("fake-indexeddb")
  const state = { status: "paused", fileId: "file-1", positionSec: 80, durationSec: 240, volume: 65, speed: 1 }
  const player = {
    subscribe: () => () => {}, frameMarkers: async () => [], capturePreferences: async () => undefined,
    snapshot: async () => ({ movie: movies[0], queue: movies.map(movie => movie.id), revision: 1, sessionId: "demo",
      locale: locale === "zh-CN" ? locale : locale === "en" ? "en-US" : "ja-JP", state: { ...state } }),
    command: async (_id: string, input: { action: string }) => {
      if (input.action === "toggle") state.status = state.status === "paused" ? "playing" : "paused"
    },
    prepareCapture: async () => { throw new Error("演示窗口无视频源") },
    copyDiagnostics: async () => "cancelled", saveDiagnostics: async () => "cancelled",
  }
  const proxy = { proxyMode: "system", proxyUrl: "", active: "system" }
  const server = { id: "demo", name: "Demo", url: "https://demo.example.org" }
  const bridge = {
    playback: {
      capabilities: async () => ({ available: true, preferences: { preferNative: true } }),
      setPreferences: async (prefs: object) => ({ available: true, preferences: prefs }),
    },
    getDesktopProxyStatus: async () => proxy,
    saveDesktopProxy: async (value: object) => ({ ...proxy, ...value }),
    getServerConnections: async () => ({ currentServerUrl: server.url, servers: [server] }),
    openServerConnections: async () => {}, addServer: async () => {},
  }
  // Production splits the pinyin search data into a hashed static asset.
  const loadAsset = window.fetch.bind(window)
  function previewFetch(input: RequestInfo | URL, init?: RequestInit) {
    const request = new Request(input, init)
    const url = new URL(request.url)
    if (request.method === "GET" && url.origin === location.origin && /^\/assets\/pinyin-dictionaries-[\w-]+\.json$/.test(url.pathname)) {
      return loadAsset(request)
    }
    return Promise.reject(new Error("预览不连接业务服务"))
  }
  Object.defineProperties(window, {
    localStorage: { value: memoryStorage() }, sessionStorage: { value: memoryStorage() },
    indexedDB: { value: new IDBFactory() }, javLibrary: { value: desktop ? bridge : undefined },
    curatedConnection: { value: desktop ? connection : undefined }, curatedPlayer: { value: desktop ? player : undefined }, open: { value: () => null },
    fetch: { value: previewFetch },
    XMLHttpRequest: { value: undefined }, EventSource: { value: undefined },
  })
  Object.defineProperty(navigator, "mediaSession", { value: undefined })
  if (Object.getOwnPropertyDescriptor(navigator, "clipboard")?.configurable !== false) {
    Object.defineProperty(navigator, "clipboard", { value: { writeText: async () => {} } })
  }
  document.addEventListener("click", event => {
    if (event.target instanceof Element && event.target.closest("a, input[type=file]")) event.preventDefault()
  }, true)
}
