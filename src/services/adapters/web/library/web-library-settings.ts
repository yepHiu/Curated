import { computed, ref } from "vue"
import type {
  AIProviderSettingsDTO,
  AIProviderTestResponse,
  BackendLogSettingsDTO,
  CuratedFrameExportFormat,
  CuratedFrameExportMode,
  MetadataMovieScrapeMode,
  NativePlayerPreset,
  PatchAIProviderBody,
  PatchBackendLogBody,
  PatchPlayerSettingsBody,
  PlayerSettingsDTO,
  ProxySettingsDTO,
  SettingsDTO,
} from "@/api/types"
import { api } from "@/api/endpoints"
import { applyAIGovernance } from "@/lib/ai-permissions"
import { normalizeHardwareEncoderPreference } from "@/lib/playback-settings-normalize"
import type { LibrarySettingsContract } from "@/services/contracts/library/settings-contract"
import { mapLibraryPathsFromSettings, type WebLibraryState } from "./web-library-state"

function normalizeNativePlayerPreset(
  preset: PlayerSettingsDTO["nativePlayerPreset"],
  command?: string,
): NativePlayerPreset {
  switch (preset) {
    case "mpv":
    case "potplayer":
    case "custom":
      return preset
  }
  const cmd = (command ?? "").trim().toLowerCase()
  if (cmd.includes("potplayer")) return "potplayer"
  if (cmd.includes("mpv")) return "mpv"
  return "custom"
}

function defaultNativePlayerCommand(preset: PlayerSettingsDTO["nativePlayerPreset"]): string {
  const normalized = normalizeNativePlayerPreset(preset)
  if (normalized === "potplayer") return "PotPlayerMini64.exe"
  if (normalized === "mpv") return "mpv"
  return ""
}

function resolveMetadataMovieScrapeMode(
  s: Pick<SettingsDTO, "metadataMovieScrapeMode" | "metadataMovieProvider" | "metadataMovieProviderChain">,
): MetadataMovieScrapeMode {
  const raw = s.metadataMovieScrapeMode?.trim().toLowerCase()
  if (raw === "auto" || raw === "specified" || raw === "chain") {
    return raw
  }
  const chain = Array.isArray(s.metadataMovieProviderChain) ? s.metadataMovieProviderChain : []
  if (chain.length > 0) return "chain"
  return (s.metadataMovieProvider ?? "").trim() === "" ? "auto" : "specified"
}

export function createWebLibrarySettings(
  state: WebLibraryState,
  deps: {
    refreshLibraryPathStorageStatusesFromApi: () => Promise<void>
    refreshCuratedFramesCountFromApi: () => Promise<void>
  },
) {
  /** 与后端 config.Default() / library-config.cfg 默认一致，避免首屏在 GET 完成前误显示为关 */
  const organizeLibraryState = ref(true)
  /** 与后端默认一致：关，避免误触新库「首次扫描」扩展逻辑 */
  const autoLibraryWatchState = ref(true)
  const autoActorProfileScrapeState = ref(false)
  const autoDownloadUpdatesState = ref(false)
  const launchAtLoginState = ref(false)
  const launchAtLoginSupportedState = ref(false)
  const browserPluginEnabledState = ref(false)
  const discoveryEnabledState = ref(true)
  const lanEnabledState = ref(false)
  const lanListeningState = ref(false)
  const lanAccessUrlsState = ref<string[]>([])
  const curatedFrameExportFormatState = ref<CuratedFrameExportFormat>("jpg")
  const curatedFrameExportModeState = ref<CuratedFrameExportMode>("raw")
  const metadataMovieProviderState = ref("")
  const metadataMovieProvidersState = ref<string[]>([])
  const metadataMovieProviderChainState = ref<string[]>([])
  const metadataMovieScrapeModeState = ref<MetadataMovieScrapeMode>("auto")
  const proxyState = ref<ProxySettingsDTO>({ enabled: false })
  const aiProviderState = ref<AIProviderSettingsDTO>({ kind: "openai-compatible", baseUrl: "", model: "" })
  const playerSettingsState = ref<PlayerSettingsDTO>({
    hardwareDecode: true,
    hardwareEncoder: "auto",
    nativePlayerPreset: "custom",
    nativePlayerEnabled: false,
    nativePlayerCommand: "",
    streamPushEnabled: true,
    forceStreamPush: false,
    ffmpegCommand: "ffmpeg",
    preferNativePlayer: false,
    seekForwardStepSec: 10,
    seekBackwardStepSec: 10,
  })
  const backendLogState = ref<BackendLogSettingsDTO>({
    logDir: "",
    logLevel: "info",
  })

  /** 忽略过期的 PATCH 响应，避免快速连点时状态被旧请求写乱 */
  let aiProviderSaveSeq = 0
  let organizeLibrarySaveSeq = 0
  let autoLibraryWatchSaveSeq = 0
  let autoActorProfileScrapeSaveSeq = 0
  let autoDownloadUpdatesSaveSeq = 0
  let launchAtLoginSaveSeq = 0
  let lanEnabledSaveSeq = 0
  let curatedFrameExportFormatSaveSeq = 0
  let curatedFrameExportModeSaveSeq = 0
  let backupDirectorySaveSeq = 0
  let metadataMovieProviderSaveSeq = 0
  let metadataMovieProviderChainSaveSeq = 0
  let metadataMovieScrapeModeSaveSeq = 0
  let proxySaveSeq = 0
  let playerSettingsSaveSeq = 0
  let backendLogSaveSeq = 0

  function applyMetadataMovieSettingsFromDTO(next: SettingsDTO) {
    metadataMovieProviderState.value = next.metadataMovieProvider?.trim() ?? ""
    metadataMovieProvidersState.value = Array.isArray(next.metadataMovieProviders)
      ? [...next.metadataMovieProviders]
      : []
    metadataMovieProviderChainState.value = Array.isArray(next.metadataMovieProviderChain)
      ? [...next.metadataMovieProviderChain]
      : []
    metadataMovieScrapeModeState.value = resolveMetadataMovieScrapeMode(next)
  }

  function applyPlayerSettingsFromDTO(next: SettingsDTO) {
    const player = next.player
    const streamPushEnabled = player?.streamPushEnabled !== false
    const forceStreamPush =
      streamPushEnabled && Boolean(player?.forceStreamPush)
    playerSettingsState.value = {
      encoderStatus: player?.encoderStatus,
      hardwareDecode: player?.hardwareDecode !== false,
      hardwareEncoder: normalizeHardwareEncoderPreference(player?.hardwareEncoder),
      nativePlayerPreset: normalizeNativePlayerPreset(
        player?.nativePlayerPreset,
        player?.nativePlayerCommand,
      ),
      nativePlayerEnabled: Boolean(player?.nativePlayerEnabled),
      nativePlayerCommand:
        (player?.nativePlayerCommand ?? defaultNativePlayerCommand(player?.nativePlayerPreset)).trim() ||
        defaultNativePlayerCommand(player?.nativePlayerPreset),
      streamPushEnabled,
      forceStreamPush,
      ffmpegCommand: (player?.ffmpegCommand ?? "ffmpeg").trim() || "ffmpeg",
      preferNativePlayer: Boolean(player?.preferNativePlayer),
      seekForwardStepSec: Math.max(1, Number(player?.seekForwardStepSec ?? 10)),
      seekBackwardStepSec: Math.max(1, Number(player?.seekBackwardStepSec ?? 10)),
    }
  }

  async function refreshLibraryPathsFromApi() {
    try {
      const settings = await api.getSettings()
      state.libraryPathsState.value = mapLibraryPathsFromSettings(settings.libraryPaths)
      state.defaultImportLibraryPathIdState.value = settings.defaultImportLibraryPathId?.trim() ?? ""
      state.backupDirectoryState.value = settings.backupDirectory?.trim() ?? ""
      organizeLibraryState.value = Boolean(settings.organizeLibrary)
      autoLibraryWatchState.value = settings.autoLibraryWatch !== false
      autoActorProfileScrapeState.value = Boolean(settings.autoActorProfileScrape)
      autoDownloadUpdatesState.value = Boolean(settings.autoDownloadUpdates)
      launchAtLoginState.value = Boolean(settings.launchAtLogin)
      launchAtLoginSupportedState.value = Boolean(settings.launchAtLoginSupported)
      browserPluginEnabledState.value = Boolean(settings.browserPluginEnabled)
      discoveryEnabledState.value = settings.discoveryEnabled !== false
      lanEnabledState.value = Boolean(settings.lanEnabled)
      lanListeningState.value = Boolean(settings.lanListening)
      lanAccessUrlsState.value = Array.isArray(settings.lanAccessUrls) ? [...settings.lanAccessUrls] : []
      curatedFrameExportFormatState.value = settings.curatedFrameExportFormat ?? "jpg"
      curatedFrameExportModeState.value = settings.curatedFrameExportMode ?? "raw"
      applyPlayerSettingsFromDTO(settings)
      applyMetadataMovieSettingsFromDTO(settings)
      proxyState.value = settings.proxy ?? { enabled: false }
      aiProviderState.value = settings.aiProvider ?? { kind: "openai-compatible", baseUrl: "", model: "" }
      if (settings.aiGovernance) applyAIGovernance(settings.aiGovernance)
      backendLogState.value = settings.backendLog ?? {
        logDir: "",
        logLevel: "info",
      }
    } catch (err) {
      console.error("[web-library-service] failed to load settings", err)
    }
  }

  const contract: LibrarySettingsContract = {
    backupDirectory: computed(() => state.backupDirectoryState.value),
    organizeLibrary: computed(() => organizeLibraryState.value),
    autoLibraryWatch: computed(() => autoLibraryWatchState.value),
    autoActorProfileScrape: computed(() => autoActorProfileScrapeState.value),
    autoDownloadUpdates: computed(() => autoDownloadUpdatesState.value),
    launchAtLogin: computed(() => launchAtLoginState.value),
    launchAtLoginSupported: computed(() => launchAtLoginSupportedState.value),
    browserPluginEnabled: computed(() => browserPluginEnabledState.value),
    /** 愿望单直达时读取已保存的联动状态。 */
    async refreshBrowserPluginEnabled() {
      const settings = await api.getSettings()
      browserPluginEnabledState.value = Boolean(settings.browserPluginEnabled)
    },
    /** 保存插件联动开关，成功后同步界面。 */
    async setBrowserPluginEnabled(value: boolean) {
      const next = await api.patchSettings({ browserPluginEnabled: value })
      browserPluginEnabledState.value = Boolean(next.browserPluginEnabled)
    },
    discoveryEnabled: computed(() => discoveryEnabledState.value),
    async setDiscoveryEnabled(value: boolean) {
      const next = await api.patchSettings({ discoveryEnabled: value })
      discoveryEnabledState.value = next.discoveryEnabled !== false
    },
    lanEnabled: computed(() => lanEnabledState.value),
    lanListening: computed(() => lanListeningState.value),
    lanAccessUrls: computed(() => lanAccessUrlsState.value),
    curatedFrameExportFormat: computed(() => curatedFrameExportFormatState.value),
    curatedFrameExportMode: computed(() => curatedFrameExportModeState.value),
    metadataMovieProvider: computed(() => metadataMovieProviderState.value),
    metadataMovieProviders: computed(() => metadataMovieProvidersState.value),
    metadataMovieProviderChain: computed(() => metadataMovieProviderChainState.value),
    metadataMovieScrapeMode: computed(() => metadataMovieScrapeModeState.value),
    proxy: computed(() => proxyState.value),
    aiProvider: computed(() => aiProviderState.value),
    playerSettings: computed(() => playerSettingsState.value),
    backendLog: computed(() => backendLogState.value),

    async refreshSettings() {
      await Promise.all([
        refreshLibraryPathsFromApi(),
        deps.refreshLibraryPathStorageStatusesFromApi(),
        deps.refreshCuratedFramesCountFromApi(),
      ])
    },

    async setBackupDirectory(directory: string): Promise<void> {
      const target = directory.trim()
      const seq = ++backupDirectorySaveSeq
      const next = await api.patchSettings({ backupDirectory: target })
      if (seq === backupDirectorySaveSeq) {
        state.backupDirectoryState.value = next.backupDirectory?.trim() ?? ""
      }
    },

    async setProxy(config: ProxySettingsDTO) {
      const seq = ++proxySaveSeq
      proxyState.value = { ...config }
      try {
        const next = await api.patchSettings({ proxy: config })
        if (seq === proxySaveSeq) {
          proxyState.value = next.proxy ?? { enabled: false }
        }
      } catch (err) {
        if (seq === proxySaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // ignore
          }
        }
        throw err
      }
    },

    async setAIProvider(patch: PatchAIProviderBody) {
      const seq = ++aiProviderSaveSeq
      const prev = aiProviderState.value
      aiProviderState.value = {
        ...prev,
        ...(patch.baseUrl !== undefined ? { baseUrl: patch.baseUrl } : {}),
        ...(patch.apiKey !== undefined ? { apiKey: patch.apiKey } : {}),
        ...(patch.model !== undefined ? { model: patch.model } : {}),
        ...(patch.contextWindow !== undefined ? { contextWindow: patch.contextWindow } : {}),
      }
      try {
        const next = await api.patchSettings({ aiProvider: patch })
        if (seq === aiProviderSaveSeq) {
          aiProviderState.value =
            next.aiProvider ?? { kind: "openai-compatible", baseUrl: "", model: "" }
        }
      } catch (err) {
        if (seq === aiProviderSaveSeq) {
          aiProviderState.value = prev
        }
        throw err
      }
    },

    async testAIProvider(provider?: AIProviderSettingsDTO): Promise<AIProviderTestResponse> {
      return api.testAIProvider(provider ? { provider } : {})
    },

    async patchPlayerSettings(patch: PatchPlayerSettingsBody) {
      const seq = ++playerSettingsSaveSeq
      const prev = playerSettingsState.value
      const merged: PlayerSettingsDTO = {
        hardwareDecode:
          patch.hardwareDecode !== undefined ? patch.hardwareDecode : prev.hardwareDecode,
        hardwareEncoder:
          patch.hardwareEncoder !== undefined ? patch.hardwareEncoder : prev.hardwareEncoder,
        nativePlayerPreset:
          patch.nativePlayerPreset !== undefined ? patch.nativePlayerPreset : prev.nativePlayerPreset,
        nativePlayerEnabled:
          patch.nativePlayerEnabled !== undefined
            ? patch.nativePlayerEnabled
            : prev.nativePlayerEnabled,
        nativePlayerCommand:
          patch.nativePlayerCommand !== undefined
            ? patch.nativePlayerCommand
            : prev.nativePlayerCommand,
        streamPushEnabled:
          patch.streamPushEnabled !== undefined
            ? patch.streamPushEnabled
            : prev.streamPushEnabled,
        forceStreamPush:
          patch.forceStreamPush !== undefined ? patch.forceStreamPush : prev.forceStreamPush,
        ffmpegCommand:
          patch.ffmpegCommand !== undefined ? patch.ffmpegCommand : prev.ffmpegCommand,
        preferNativePlayer:
          patch.preferNativePlayer !== undefined
            ? patch.preferNativePlayer
            : prev.preferNativePlayer,
        seekForwardStepSec:
          patch.seekForwardStepSec !== undefined
            ? patch.seekForwardStepSec
            : prev.seekForwardStepSec,
        seekBackwardStepSec:
          patch.seekBackwardStepSec !== undefined
            ? patch.seekBackwardStepSec
            : prev.seekBackwardStepSec,
      }
      // Never set forceStreamPush true from streamPushEnabled; only clear force when push is off.
      if (!merged.streamPushEnabled) {
        merged.forceStreamPush = false
      }
      playerSettingsState.value = {
        ...merged,
        encoderStatus: prev.encoderStatus,
        hardwareEncoder: normalizeHardwareEncoderPreference(merged.hardwareEncoder),
        nativePlayerPreset: normalizeNativePlayerPreset(
          merged.nativePlayerPreset,
          merged.nativePlayerCommand,
        ),
        nativePlayerCommand:
          (merged.nativePlayerCommand ?? defaultNativePlayerCommand(merged.nativePlayerPreset)).trim() ||
          defaultNativePlayerCommand(merged.nativePlayerPreset),
        ffmpegCommand: (merged.ffmpegCommand ?? "ffmpeg").trim() || "ffmpeg",
        seekForwardStepSec: Math.max(1, Number(merged.seekForwardStepSec ?? 10)),
        seekBackwardStepSec: Math.max(1, Number(merged.seekBackwardStepSec ?? 10)),
      }
      try {
        const next = await api.patchSettings({ player: patch })
        if (seq === playerSettingsSaveSeq) {
          applyPlayerSettingsFromDTO(next)
        }
      } catch (err) {
        if (seq === playerSettingsSaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // ignore
          }
        }
        throw err
      }
    },

    async setOrganizeLibrary(value: boolean) {
      const seq = ++organizeLibrarySaveSeq
      organizeLibraryState.value = value
      try {
        const next = await api.patchSettings({ organizeLibrary: value })
        if (seq === organizeLibrarySaveSeq) {
          organizeLibraryState.value = next.organizeLibrary
        }
      } catch (err) {
        if (seq === organizeLibrarySaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // 拉取失败时保留当前 UI 值，由上层错误提示处理
          }
        }
        throw err
      }
    },

    async setAutoLibraryWatch(value: boolean) {
      const seq = ++autoLibraryWatchSaveSeq
      autoLibraryWatchState.value = value
      try {
        const next = await api.patchSettings({ autoLibraryWatch: value })
        if (seq === autoLibraryWatchSaveSeq) {
          autoLibraryWatchState.value = next.autoLibraryWatch !== false
        }
      } catch (err) {
        if (seq === autoLibraryWatchSaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // 拉取失败时保留当前 UI 值，由上层错误提示处理
          }
        }
        throw err
      }
    },

    async setAutoActorProfileScrape(value: boolean) {
      const seq = ++autoActorProfileScrapeSaveSeq
      autoActorProfileScrapeState.value = value
      try {
        const next = await api.patchSettings({ autoActorProfileScrape: value })
        if (seq === autoActorProfileScrapeSaveSeq) {
          autoActorProfileScrapeState.value = Boolean(next.autoActorProfileScrape)
        }
      } catch (err) {
        if (seq === autoActorProfileScrapeSaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // ignore
          }
        }
        throw err
      }
    },

    async setAutoDownloadUpdates(value: boolean) {
      const seq = ++autoDownloadUpdatesSaveSeq
      autoDownloadUpdatesState.value = value
      try {
        const next = await api.patchSettings({ autoDownloadUpdates: value })
        if (seq === autoDownloadUpdatesSaveSeq) {
          autoDownloadUpdatesState.value = Boolean(next.autoDownloadUpdates)
        }
      } catch (err) {
        if (seq === autoDownloadUpdatesSaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // ignore
          }
        }
        throw err
      }
    },

    async setLaunchAtLogin(value: boolean) {
      const seq = ++launchAtLoginSaveSeq
      launchAtLoginState.value = value
      try {
        const next = await api.patchSettings({ launchAtLogin: value })
        if (seq === launchAtLoginSaveSeq) {
          launchAtLoginState.value = Boolean(next.launchAtLogin)
          launchAtLoginSupportedState.value = Boolean(next.launchAtLoginSupported)
        }
      } catch (err) {
        if (seq === launchAtLoginSaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // ignore
          }
        }
        throw err
      }
    },

    /** 保存局域网访问偏好；改绑 HTTP 监听需完全退出后重新打开。 */
    async setLANEnabled(value: boolean) {
      const seq = ++lanEnabledSaveSeq
      lanEnabledState.value = value
      try {
        const next = await api.patchSettings({ lanEnabled: value })
        if (seq === lanEnabledSaveSeq) {
          lanEnabledState.value = Boolean(next.lanEnabled)
          lanListeningState.value = Boolean(next.lanListening)
          lanAccessUrlsState.value = Array.isArray(next.lanAccessUrls) ? [...next.lanAccessUrls] : []
        }
      } catch (err) {
        if (seq === lanEnabledSaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // ignore
          }
        }
        throw err
      }
    },

    async setCuratedFrameExportFormat(format: CuratedFrameExportFormat) {
      const seq = ++curatedFrameExportFormatSaveSeq
      curatedFrameExportFormatState.value = format
      try {
        const next = await api.patchSettings({ curatedFrameExportFormat: format })
        if (seq === curatedFrameExportFormatSaveSeq) {
          curatedFrameExportFormatState.value = next.curatedFrameExportFormat ?? "jpg"
        }
      } catch (err) {
        if (seq === curatedFrameExportFormatSaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // ignore
          }
        }
        throw err
      }
    },

    async setCuratedFrameExportMode(mode: CuratedFrameExportMode) {
      const seq = ++curatedFrameExportModeSaveSeq
      curatedFrameExportModeState.value = mode
      try {
        const next = await api.patchSettings({ curatedFrameExportMode: mode })
        if (seq === curatedFrameExportModeSaveSeq) {
          curatedFrameExportModeState.value = next.curatedFrameExportMode ?? "raw"
        }
      } catch (err) {
        if (seq === curatedFrameExportModeSaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // ignore
          }
          throw err
        }
      }
    },

    async setMetadataMovieProvider(name: string) {
      const trimmed = name.trim()
      const seq = ++metadataMovieProviderSaveSeq
      metadataMovieProviderState.value = trimmed
      try {
        const next = await api.patchSettings({ metadataMovieProvider: trimmed })
        if (seq === metadataMovieProviderSaveSeq) {
          applyMetadataMovieSettingsFromDTO(next)
        }
      } catch (err) {
        if (seq === metadataMovieProviderSaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // ignore
          }
        }
        throw err
      }
    },

    async setMetadataMovieProviderChain(chain: string[]) {
      const filtered = chain.map((p) => p.trim()).filter(Boolean)
      const seq = ++metadataMovieProviderChainSaveSeq
      metadataMovieProviderChainState.value = filtered
      try {
        const next = await api.patchSettings({ metadataMovieProviderChain: filtered })
        if (seq === metadataMovieProviderChainSaveSeq) {
          applyMetadataMovieSettingsFromDTO(next)
        }
      } catch (err) {
        if (seq === metadataMovieProviderChainSaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // ignore
          }
        }
        throw err
      }
    },

    async setMetadataMovieScrapeMode(mode: MetadataMovieScrapeMode) {
      const seq = ++metadataMovieScrapeModeSaveSeq
      metadataMovieScrapeModeState.value = mode
      try {
        const next = await api.patchSettings({ metadataMovieScrapeMode: mode })
        if (seq === metadataMovieScrapeModeSaveSeq) {
          applyMetadataMovieSettingsFromDTO(next)
        }
      } catch (err) {
        if (seq === metadataMovieScrapeModeSaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // ignore
          }
        }
        throw err
      }
    },

    revealLogDirectory: () => api.revealLogDirectory(),

    async patchBackendLog(patch: PatchBackendLogBody) {
      const seq = ++backendLogSaveSeq
      const prev = backendLogState.value
      const merged: BackendLogSettingsDTO = {
        logDir: patch.logDir !== undefined ? patch.logDir : prev.logDir,
        logFilePrefix:
          patch.logFilePrefix !== undefined ? patch.logFilePrefix : prev.logFilePrefix,
        logMaxAgeDays:
          patch.logMaxAgeDays !== undefined ? patch.logMaxAgeDays : prev.logMaxAgeDays,
        logLevel: patch.logLevel !== undefined ? patch.logLevel : prev.logLevel,
      }
      backendLogState.value = { ...merged }
      try {
        // 不传 logFilePrefix：由后端/logging 默认前缀（curated），避免设置页覆盖手写 cfg
        const next = await api.patchSettings({
          backendLog: {
            logMaxAgeDays: merged.logMaxAgeDays ?? 0,
            logLevel: (merged.logLevel ?? "info").trim() || "info",
          },
        })
        if (seq === backendLogSaveSeq) {
          backendLogState.value = next.backendLog ?? merged
        }
      } catch (err) {
        if (seq === backendLogSaveSeq) {
          try {
            await refreshLibraryPathsFromApi()
          } catch {
            // ignore
          }
        }
        throw err
      }
    },

    async health() {
      return await api.health()
    },

    async listConnectedClients() {
      return await api.listConnectedClients()
    },

    async pingProxyJavbus(body) {
      return await api.pingProxyJavbus(body)
    },

    async pingProxyGoogle(body) {
      return await api.pingProxyGoogle(body)
    },

    async pingProvider(name: string) {
      return await api.pingProvider(name)
    },

    async pingAllProviders() {
      return await api.pingAllProviders()
    },
  }

  return { contract, refreshLibraryPathsFromApi }
}
