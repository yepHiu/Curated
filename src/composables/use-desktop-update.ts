import { onScopeDispose, ref } from "vue"
import type { DesktopInfo, DesktopUpdateInstallState, DesktopUpdateResult } from "../../electron/desktop-contract"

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
    installState.value = state
  })
  onScopeDispose(() => {
    unsubscribeProgress?.()
  })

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

  async function check() {
    if (loading.value || !bridge?.checkDesktopUpdate) return
    loading.value = true
    try {
      if (!info.value) await load()
      result.value = await bridge.checkDesktopUpdate()
    } catch {
      result.value = { status: "error" }
    } finally {
      loading.value = false
    }
  }

  async function downloadUpdate() {
    if (!bridge?.downloadDesktopUpdate) return
    if (installState.value.phase === "downloading" || installState.value.phase === "verifying") return
    installState.value = { phase: "downloading", version: result.value?.latestVersion, percent: 0 }
    try {
      installState.value = await bridge.downloadDesktopUpdate()
    } catch (error) {
      installState.value = {
        phase: "error",
        version: result.value?.latestVersion,
        error: error instanceof Error ? error.message : "Download failed",
      }
    }
  }

  async function installUpdate() {
    if (!bridge?.installDesktopUpdate) return
    if (installState.value.phase !== "ready" && installState.value.phase !== "launching") return
    try {
      installState.value = await bridge.installDesktopUpdate()
    } catch (error) {
      installState.value = {
        phase: "error",
        version: result.value?.latestVersion,
        error: error instanceof Error ? error.message : "Install failed",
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
    downloadUpdate,
    installUpdate,
  }
}
