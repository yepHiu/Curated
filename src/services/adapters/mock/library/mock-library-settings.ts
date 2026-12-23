import { computed, ref } from "vue"
import type {
  AIProviderSettingsDTO,
  AIProviderTestResponse,
  BackendLogSettingsDTO,
  ConnectedClientsDTO,
  CuratedFrameExportFormat,
  CuratedFrameExportMode,
  HealthDTO,
  MetadataMovieScrapeMode,
  NativePlayerPreset,
  PatchAIProviderBody,
  PatchBackendLogBody,
  PatchPlayerSettingsBody,
  PingAllProvidersResponse,
  PlayerSettingsDTO,
  ProviderHealthDTO,
  ProxyJavBusPingResponse,
  ProxySettingsDTO,
} from "@/api/types"
import {
  getCuratedFrameExportMode,
  setCuratedFrameExportMode as persistCuratedFrameExportMode,
} from "@/lib/curated-frames/settings-storage"
import type { LibrarySettingsContract } from "@/services/contracts/library/settings-contract"
import { buildMockConnectedClients, mockHttpError } from "./mock-library-seeds"

/** Mock：专项 AI 模型 配置（localStorage 持久化，便于刷新后保留演示配置） */
const AI_PROVIDER_MOCK_STORAGE_KEY = "curated-ai-provider-mock-v1"

function readAIProviderMock(): AIProviderSettingsDTO {
  try {
    const raw = localStorage.getItem(AI_PROVIDER_MOCK_STORAGE_KEY)
    if (raw) {
      const parsed = JSON.parse(raw) as AIProviderSettingsDTO
      return {
        kind: parsed.kind || "openai-compatible",
        baseUrl: typeof parsed.baseUrl === "string" ? parsed.baseUrl : "",
        apiKey: typeof parsed.apiKey === "string" ? parsed.apiKey : "",
        model: typeof parsed.model === "string" ? parsed.model : "",
        contextWindow: parsed.contextWindow,
      }
    }
  } catch {
    // ignore malformed local storage
  }
  return { kind: "openai-compatible", baseUrl: "", model: "" }
}

function persistAIProviderMock(value: AIProviderSettingsDTO) {
  try {
    localStorage.setItem(AI_PROVIDER_MOCK_STORAGE_KEY, JSON.stringify(value))
  } catch {
    // ignore storage failures
  }
}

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

export function createMockLibrarySettings(): LibrarySettingsContract {
  const organizeLibraryMock = ref(false)
  const backupDirectoryMock = ref("")
  const autoLibraryWatchMock = ref(true)
  const autoActorProfileScrapeMock = ref(false)
  const autoDownloadUpdatesMock = ref(false)
  const launchAtLoginMock = ref(false)
  const launchAtLoginSupportedMock = ref(false)
  const discoveryEnabledMock = ref(true)
  const lanEnabledMock = ref(false)
  const lanListeningMock = ref(false)
  const lanAccessUrlsMock = ref<string[]>([])
  const curatedFrameExportFormatMock = ref<CuratedFrameExportFormat>("jpg")
  const curatedFrameExportModeMock = ref<CuratedFrameExportMode>(getCuratedFrameExportMode())
  const metadataMovieProviderMock = ref("")
  /** Mock 无引擎枚举，列表为空＝仅自动模式 */
  const metadataMovieProvidersMock = ref<string[]>([])
  /** Mock：有序的 Provider 列表 */
  const metadataMovieProviderChainMock = ref<string[]>([])
  const metadataMovieScrapeModeMock = ref<MetadataMovieScrapeMode>("auto")
  /** Mock：HTTP 代理配置 */
  const proxyMock = ref<ProxySettingsDTO>({ enabled: false })
  const aiProviderMock = ref<AIProviderSettingsDTO>(readAIProviderMock())
  const playerSettingsMock = ref<PlayerSettingsDTO>({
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
  const backendLogMock = ref<BackendLogSettingsDTO>({ logDir: "", logLevel: "info" })

  return {
    backupDirectory: computed(() => backupDirectoryMock.value),
    organizeLibrary: computed(() => organizeLibraryMock.value),
    autoLibraryWatch: computed(() => autoLibraryWatchMock.value),
    autoActorProfileScrape: computed(() => autoActorProfileScrapeMock.value),
    autoDownloadUpdates: computed(() => autoDownloadUpdatesMock.value),
    launchAtLogin: computed(() => launchAtLoginMock.value),
    launchAtLoginSupported: computed(() => launchAtLoginSupportedMock.value),
    browserPluginEnabled: computed(() => false),
    async refreshBrowserPluginEnabled() {},
    async setBrowserPluginEnabled() { throw new Error("Web API required") },
    discoveryEnabled: computed(() => discoveryEnabledMock.value),
    async setDiscoveryEnabled(value: boolean) { discoveryEnabledMock.value = value },
    lanEnabled: computed(() => lanEnabledMock.value),
    lanListening: computed(() => lanListeningMock.value),
    lanAccessUrls: computed(() => lanAccessUrlsMock.value),
    curatedFrameExportFormat: computed(() => curatedFrameExportFormatMock.value),
    curatedFrameExportMode: computed(() => curatedFrameExportModeMock.value),
    metadataMovieProvider: computed(() => metadataMovieProviderMock.value),
    metadataMovieProviders: computed(() => metadataMovieProvidersMock.value),
    metadataMovieProviderChain: computed(() => metadataMovieProviderChainMock.value),
    metadataMovieScrapeMode: computed(() => metadataMovieScrapeModeMock.value),
    proxy: computed(() => proxyMock.value),
    aiProvider: computed(() => aiProviderMock.value),
    playerSettings: computed(() => playerSettingsMock.value),
    backendLog: computed(() => backendLogMock.value),

    async refreshSettings() {
      // Mock: paths are in-memory only; no remote settings.
    },

    async setProxy(config: ProxySettingsDTO) {
      proxyMock.value = { ...config }
    },

    async setAIProvider(patch: PatchAIProviderBody) {
      const prev = aiProviderMock.value
      const next: AIProviderSettingsDTO = {
        ...prev,
        ...(patch.baseUrl !== undefined ? { baseUrl: patch.baseUrl } : {}),
        ...(patch.apiKey !== undefined ? { apiKey: patch.apiKey } : {}),
        ...(patch.model !== undefined ? { model: patch.model } : {}),
        ...(patch.contextWindow !== undefined ? { contextWindow: patch.contextWindow } : {}),
      }
      aiProviderMock.value = next
      persistAIProviderMock(next)
    },

    async testAIProvider(provider?: AIProviderSettingsDTO): Promise<AIProviderTestResponse> {
      const target = provider ?? aiProviderMock.value
      if (!target.baseUrl.trim() || !target.model.trim()) {
        return { ok: false, latencyMs: 0, message: "mock: baseUrl and model are required" }
      }
      await new Promise((resolve) => setTimeout(resolve, 200))
      return { ok: true, latencyMs: 42 }
    },

    async patchPlayerSettings(patch: PatchPlayerSettingsBody) {
      const prev = playerSettingsMock.value
      playerSettingsMock.value = {
        hardwareDecode:
          patch.hardwareDecode !== undefined ? patch.hardwareDecode : prev.hardwareDecode,
        hardwareEncoder:
          patch.hardwareEncoder !== undefined ? patch.hardwareEncoder : prev.hardwareEncoder,
        nativePlayerPreset:
          patch.nativePlayerPreset !== undefined
            ? patch.nativePlayerPreset
            : prev.nativePlayerPreset,
        nativePlayerEnabled:
          patch.nativePlayerEnabled !== undefined
            ? patch.nativePlayerEnabled
            : prev.nativePlayerEnabled,
        nativePlayerCommand:
          patch.nativePlayerCommand !== undefined
            ? patch.nativePlayerCommand.trim()
            : prev.nativePlayerCommand,
        streamPushEnabled:
          patch.streamPushEnabled !== undefined
            ? patch.streamPushEnabled
            : prev.streamPushEnabled,
        forceStreamPush:
          patch.forceStreamPush !== undefined ? patch.forceStreamPush : prev.forceStreamPush,
        ffmpegCommand:
          patch.ffmpegCommand !== undefined
            ? (patch.ffmpegCommand.trim() || "ffmpeg")
            : prev.ffmpegCommand,
        preferNativePlayer:
          patch.preferNativePlayer !== undefined
            ? patch.preferNativePlayer
            : prev.preferNativePlayer,
        seekForwardStepSec:
          patch.seekForwardStepSec !== undefined
            ? Math.max(1, patch.seekForwardStepSec)
            : prev.seekForwardStepSec,
        seekBackwardStepSec:
          patch.seekBackwardStepSec !== undefined
            ? Math.max(1, patch.seekBackwardStepSec)
            : prev.seekBackwardStepSec,
      }
      if (!playerSettingsMock.value.streamPushEnabled) {
        playerSettingsMock.value = {
          ...playerSettingsMock.value,
          forceStreamPush: false,
        }
      }
      playerSettingsMock.value = {
        ...playerSettingsMock.value,
        nativePlayerPreset: normalizeNativePlayerPreset(
          playerSettingsMock.value.nativePlayerPreset,
          playerSettingsMock.value.nativePlayerCommand,
        ),
        nativePlayerCommand:
          (playerSettingsMock.value.nativePlayerCommand ??
            defaultNativePlayerCommand(playerSettingsMock.value.nativePlayerPreset)).trim() ||
          defaultNativePlayerCommand(playerSettingsMock.value.nativePlayerPreset),
      }
    },

    async revealLogDirectory() {
      throw mockHttpError(501, "MOCK_REVEAL_NOT_SUPPORTED")
    },

    async patchBackendLog(patch: PatchBackendLogBody) {
      const prev = backendLogMock.value
      backendLogMock.value = {
        logDir: patch.logDir !== undefined ? patch.logDir : prev.logDir,
        logFilePrefix:
          patch.logFilePrefix !== undefined ? patch.logFilePrefix : prev.logFilePrefix,
        logMaxAgeDays:
          patch.logMaxAgeDays !== undefined ? patch.logMaxAgeDays : prev.logMaxAgeDays,
        logLevel: patch.logLevel !== undefined ? patch.logLevel : prev.logLevel,
      }
    },

    async health(): Promise<HealthDTO> {
      return {
        name: "curated-mock",
        version: "mock",
        channel: "dev",
        transport: "mock",
        databasePath: "mock",
      }
    },

    async listConnectedClients(): Promise<ConnectedClientsDTO> {
      return buildMockConnectedClients()
    },

    async pingProxyJavbus(): Promise<ProxyJavBusPingResponse> {
      return { ok: true, latencyMs: 0, httpStatus: 200, message: "mock" }
    },

    async pingProxyGoogle(): Promise<ProxyJavBusPingResponse> {
      return { ok: true, latencyMs: 0, httpStatus: 200, message: "mock" }
    },

    async pingProvider(name: string): Promise<ProviderHealthDTO> {
      return {
        name: name.trim(),
        status: "ok",
        latencyMs: 0,
        message: "mock",
      }
    },

    async pingAllProviders(): Promise<PingAllProvidersResponse> {
      return {
        providers: [],
        total: 0,
        ok: 0,
        fail: 0,
      }
    },

    async setOrganizeLibrary(value: boolean) {
      organizeLibraryMock.value = value
    },

    async setBackupDirectory(directory: string) {
      backupDirectoryMock.value = directory.trim()
    },

    async setAutoLibraryWatch(value: boolean) {
      autoLibraryWatchMock.value = value
    },

    async setAutoActorProfileScrape(value: boolean) {
      autoActorProfileScrapeMock.value = value
    },

    async setAutoDownloadUpdates(value: boolean) {
      autoDownloadUpdatesMock.value = value
    },

    async setLaunchAtLogin(value: boolean) {
      launchAtLoginMock.value = value
    },

    /** Mock 没有真实 HTTP 监听，只保留开关状态且永不报告已在局域网监听。 */
    async setLANEnabled(value: boolean) {
      lanEnabledMock.value = value
      lanListeningMock.value = false
    },

    async setCuratedFrameExportFormat(format: CuratedFrameExportFormat) {
      curatedFrameExportFormatMock.value = format
    },

    async setCuratedFrameExportMode(mode: CuratedFrameExportMode) {
      curatedFrameExportModeMock.value = mode
      persistCuratedFrameExportMode(mode)
    },

    async setMetadataMovieProvider(name: string) {
      const trimmed = name.trim()
      if (trimmed !== "" && metadataMovieProvidersMock.value.length === 0) {
        throw mockHttpError(
          400,
          "MOCK_METADATA_PROVIDER_UNAVAILABLE",
          "Mock mode has no provider list; use Web API to pick a source.",
        )
      }
      if (
        trimmed !== "" &&
        !metadataMovieProvidersMock.value.some((p) => p.toLowerCase() === trimmed.toLowerCase())
      ) {
        throw mockHttpError(400, "COMMON_BAD_REQUEST", "Unknown metadata provider in mock.")
      }
      metadataMovieProviderMock.value = trimmed
      metadataMovieScrapeModeMock.value = trimmed === "" ? "auto" : "specified"
    },

    async setMetadataMovieProviderChain(chain: string[]) {
      const filtered = chain.map((p) => p.trim()).filter(Boolean)
      // In mock mode, we accept any non-empty strings since there's no real provider list
      metadataMovieProviderChainMock.value = filtered
      if (filtered.length === 0) {
        metadataMovieScrapeModeMock.value = "auto"
        metadataMovieProviderMock.value = ""
      } else {
        metadataMovieScrapeModeMock.value = "chain"
        metadataMovieProviderMock.value = ""
      }
    },

    async setMetadataMovieScrapeMode(mode: MetadataMovieScrapeMode) {
      metadataMovieScrapeModeMock.value = mode
    },
  }
}
