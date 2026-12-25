import type { ComputedRef } from "vue"
import type {
  AIProviderSettingsDTO,
  AIProviderTestResponse,
  BackendLogSettingsDTO,
  ConnectedClientsDTO,
  CuratedFrameExportFormat,
  CuratedFrameExportMode,
  HealthDTO,
  MetadataMovieScrapeMode,
  PatchAIProviderBody,
  PatchBackendLogBody,
  PatchPlayerSettingsBody,
  PingAllProvidersResponse,
  PlayerSettingsDTO,
  ProviderHealthDTO,
  ProxyJavBusPingRequestBody,
  ProxyJavBusPingResponse,
  ProxySettingsDTO,
} from "@/api/types"

export interface LibrarySettingsContract {
  backupDirectory: ComputedRef<string>
  refreshSettings(): Promise<void>
  /** 与后端 GET/PATCH /api/settings 同步；mock 为本地状态 */
  organizeLibrary: ComputedRef<boolean>
  setOrganizeLibrary(value: boolean): Promise<void>
  /** 库目录监听触发的自动扫描/刮削；mock 为本地状态 */
  autoLibraryWatch: ComputedRef<boolean>
  setAutoLibraryWatch(value: boolean): Promise<void>
  autoActorProfileScrape: ComputedRef<boolean>
  setAutoActorProfileScrape(value: boolean): Promise<void>
  autoDownloadUpdates: ComputedRef<boolean>
  setAutoDownloadUpdates(value: boolean): Promise<void>
  launchAtLogin: ComputedRef<boolean>
  launchAtLoginSupported: ComputedRef<boolean>
  setLaunchAtLogin(value: boolean): Promise<void>
  /** 是否允许局域网设备访问本机 HTTP 服务 */
  browserPluginEnabled: ComputedRef<boolean>
  setBrowserPluginEnabled(value: boolean): Promise<void>
  refreshBrowserPluginEnabled(): Promise<void>
  discoveryEnabled: ComputedRef<boolean>
  setDiscoveryEnabled(value: boolean): Promise<void>
  lanEnabled: ComputedRef<boolean>
  /** 当前进程是否已经绑定非 loopback 地址 */
  lanListening: ComputedRef<boolean>
  /** 可供局域网打开的 http://私网IPv4:端口 候选 */
  lanAccessUrls: ComputedRef<readonly string[]>
  /** 保存局域网访问偏好；改绑需完全退出后重新打开 */
  setLANEnabled(value: boolean): Promise<void>
  curatedFrameExportFormat: ComputedRef<CuratedFrameExportFormat>
  setCuratedFrameExportFormat(format: CuratedFrameExportFormat): Promise<void>
  curatedFrameExportMode: ComputedRef<CuratedFrameExportMode>
  setCuratedFrameExportMode(mode: CuratedFrameExportMode): Promise<void>
  /** 影片刮削源：空为自动；mock 下列表常为空，仅支持自动 */
  metadataMovieProvider: ComputedRef<string>
  metadataMovieProviders: ComputedRef<readonly string[]>
  /** 有序的 Provider 列表；空数组表示自动（全源） */
  metadataMovieProviderChain: ComputedRef<readonly string[]>
  /** 后端当前生效的刮削策略（切换模式时可保留链列表供再次启用） */
  metadataMovieScrapeMode: ComputedRef<MetadataMovieScrapeMode>
  setMetadataMovieProvider(name: string): Promise<void>
  /** 设置有序的 Provider 列表；空数组表示自动（全源） */
  setMetadataMovieProviderChain(chain: string[]): Promise<void>
  /** 仅切换 auto | specified | chain，不删除已保存的 provider / chain 配置 */
  setMetadataMovieScrapeMode(mode: MetadataMovieScrapeMode): Promise<void>
  /** HTTP 代理配置 */
  proxy: ComputedRef<ProxySettingsDTO>
  setProxy(config: ProxySettingsDTO): Promise<void>
  /** 专项 AI 模型 配置（Web：library-config.cfg；Mock：localStorage） */
  aiProvider: ComputedRef<AIProviderSettingsDTO>
  setAIProvider(patch: PatchAIProviderBody): Promise<void>
  listAIModels(draft: Pick<AIProviderSettingsDTO, "baseUrl" | "apiKey">): Promise<import("@/api/types").AIModelsResponse>
  /** Test a draft without saving it. */
  testAIProvider(provider?: AIProviderSettingsDTO): Promise<AIProviderTestResponse>
  /** 播放器 / HLS / 原生播放器偏好 */
  playerSettings: ComputedRef<PlayerSettingsDTO>
  patchPlayerSettings(patch: PatchPlayerSettingsBody): Promise<void>
  /** 后端日志目录与级别（Web：library-config.cfg；Mock：内存） */
  backendLog: ComputedRef<BackendLogSettingsDTO>
  patchBackendLog(patch: PatchBackendLogBody): Promise<void>
  revealLogDirectory(): Promise<void>
  listConnectedClients(): Promise<ConnectedClientsDTO>
  health(): Promise<HealthDTO>
  setBackupDirectory(directory: string): Promise<void>
  pingProxyJavbus(body?: ProxyJavBusPingRequestBody): Promise<ProxyJavBusPingResponse>
  pingProxyGoogle(body?: ProxyJavBusPingRequestBody): Promise<ProxyJavBusPingResponse>
  pingProvider(name: string): Promise<ProviderHealthDTO>
  pingAllProviders(): Promise<PingAllProvidersResponse>
}
