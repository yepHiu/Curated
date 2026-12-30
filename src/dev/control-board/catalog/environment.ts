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

export function isolatePreview(desktop: boolean) {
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
  Object.defineProperties(window, {
    localStorage: { value: memoryStorage() }, sessionStorage: { value: memoryStorage() },
    indexedDB: { value: undefined }, javLibrary: { value: desktop ? bridge : undefined },
    curatedConnection: { value: undefined }, open: { value: () => null },
    fetch: { value: async () => { throw new Error("预览不连接业务服务") } },
    XMLHttpRequest: { value: undefined }, EventSource: { value: undefined },
  })
  Object.defineProperty(navigator, "clipboard", { value: { writeText: async () => {} } })
  document.addEventListener("click", event => {
    if (event.target instanceof Element && event.target.closest("a, input[type=file]")) event.preventDefault()
  }, true)
}
