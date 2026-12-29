import { onScopeDispose, ref } from "vue"
import type { DesktopInfo, DesktopUpdateInstallState, DesktopUpdateResult } from "../../electron/desktop-contract"

/** 管理设置页当前清单与主进程进度，卸载页面后取消订阅。 */
export function useDesktopUpdate() {
  const bridge = window.javLibrary
  const available = !!bridge?.getDesktopInfo
  const canInAppInstall = !!(bridge?.downloadDesktopUpdate && bridge?.installDesktopUpdate)
  const info = ref<DesktopInfo | null>(null)
  const result = ref<DesktopUpdateResult | null>(null)
  const installState = ref<DesktopUpdateInstallState>({ phase: "idle" })
  const loading = ref(false)
  const infoError = ref(false)

  const unsubscribeProgress = bridge?.onDesktopUpdateProgress?.((state) => {
    // 新清单检查期间允许接收主进程同步的状态。
    if (!loading.value && state.version && state.version !== result.value?.latestVersion) return
    installState.value = state
  })
  onScopeDispose(() => {
    // 防止重复打开设置页后累积监听器。
    unsubscribeProgress?.()
  })

  /** 获取本机版本和发行类型。 */
  async function load() {
    if (!bridge?.getDesktopInfo) return
    infoError.value = false
    try {
      info.value = await bridge.getDesktopInfo()
      result.value = info.value.development ? { status: "development" } : info.value.distribution === "legacy" ? { status: "bundled" } : null
    } catch {
      infoError.value = true
    }
  }

  /** 等待主进程决定旧安装包能否复用。 */
  async function check() {
    if (loading.value || !bridge?.checkDesktopUpdate) return
    loading.value = true
    try {
      if (!info.value) await load()
      result.value = await bridge.checkDesktopUpdate()
    } catch {
      installState.value = { phase: "idle" }
      result.value = { status: "error" }
    } finally {
      loading.value = false
    }
  }

  /** 下载和启动共用清单检查，忽略旧请求迟到的回包。 */
  async function runUpdate(action: "download" | "install") {
    const target = result.value
    const command = action === "download" ? bridge?.downloadDesktopUpdate : bridge?.installDesktopUpdate
    if (!command || loading.value || target?.status !== "update-available") return
    const phase = installState.value.phase
    if (action === "install" ? phase !== "ready" : phase !== "idle" && phase !== "error") return
    installState.value = { phase: action === "install" ? "launching" : "downloading", version: target.latestVersion }
    try {
      const state = await command()
      if (target === result.value && (!state.version || state.version === target.latestVersion)) installState.value = state
    } catch (error) {
      if (target !== result.value) return
      installState.value = {
        phase: "error",
        version: target.latestVersion,
        error: error instanceof Error ? error.message : "Update failed",
      }
    }
  }

  return {
    available,
    canInAppInstall,
    info,
    infoError,
    result,
    installState,
    loading,
    load,
    check,
    // 仅下载当前清单中的 Desktop 组件。
    downloadUpdate: () => runUpdate("download"),
    // 启动时主进程会再次校验缓存。
    installUpdate: () => runUpdate("install"),
  }
}
