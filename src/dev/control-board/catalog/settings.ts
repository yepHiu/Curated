import type { Examples } from "./types"

const path = { id: "demo", path: "/demo/library", title: "示例资料库" }
const list = {
  paths: [path], storageStatuses: [], storageBindingBusy: null, defaultImportLibraryPathId: path.id,
  defaultImportPathSaving: false, editingLibraryPathId: null, editLibraryTitleDraft: "", editTitleBusy: false,
  editTitleError: "", revealPathBusy: null, scanPathBusy: null,
}
const add = {
  newPath: path.path, newPathTitle: path.title, pickDirectoryBusy: false, directoryHintDisplay: "",
  pathAddError: "", addBusy: false, canSaveNewPath: true,
}
const mediaPaths = {
  ...add, paths: [path], defaultImportLibraryPathId: path.id, addPathDialogOpen: false,
  defaultSaving: false, scanPathBusy: null, dialogContentClass: "",
}
const metadata = { useWebApi: true, providerPingAllBusy: false, providerPingOneName: null }
const idle = { saving: false, error: "" }
const reader = { mode: "page", fit: "contain", direction: "ltr" }
const cache = { ...idle, maxBytes: 1073741824, cleanupBusy: false }
const usage = { days: "7", start: new Date(2026, 0, 1), end: new Date(2026, 0, 7), retentionDays: 30 }
const trend = [3, 5, 2, 8, 6, 9, 4].map((runs, index) => ({
  key: "2026-01-0" + (index + 1), runs, tasks: runs, modelCalls: runs, usageCalls: runs,
  promptTokens: runs * 60, completionTokens: runs * 40, totalTokens: runs * 100,
}))

export const settings: Examples = {
  "设置 · General 总览": [
    ["settings.general.overview", "总览 · 资料库与观看时长", "SettingsOverviewSection", 720, 520, {
      dashboardStats: [{ labelKey: "stats.moviesInLibrary", value: 180 }, { labelKey: "stats.curatedFramesCount", value: 42 }],
    }],
    ["settings.general.preferences", "通用 · 语言、外观与启动", "SettingsGeneralSection", 540, 480, {
      locale: "zh-CN", themePreference: "system", launchAtLogin: false, launchAtLoginSaving: false,
      launchAtLoginDisabled: false, launchAtLoginError: "",
    }],
    ["settings.general.hint", "设置项 · 点击提示", "SettingsHint", 340, 140, { text: "仅影响当前设备的显示偏好" }],
    ["settings.general.homepage", "首页 · 推荐调试工具", "SettingsHomepageDevTools", 520, 280],
    ["settings.general.about", "关于 · 构建与版本", "SettingsAboutSection", 540, 480, {
      isViteDev: true, useWebApi: false, viteMode: "development", aboutHealth: null, aboutHealthLoading: false,
      aboutHealthError: "", backendVersionDisplay: "Demo", backendVersionStatus: "default",
    }],
  ],
  "设置 · 影片资料库": [
    ["settings.library.paths", "影片目录 · 路径与默认位置", "SettingsLibraryPathsSection", 640, 345, {
      ...list, ...add, scanFeedbackError: "", storageStatusBusy: false, storageStatusError: "", movieCsvExportBusy: false,
      movieCsvExportError: "", defaultImportPathError: "", removePathDialogOpen: false, removePathPending: null,
      removePathBusy: false, addPathDialogOpen: false, dialogContentClass: "",
    }],
    ["settings.library.list", "目录列表 · 编辑名称", "SettingsLibraryPathList", 510, 165, { ...list, editingLibraryPathId: path.id, editLibraryTitleDraft: path.title }],
    ["settings.library.actions", "影片目录 · 操作菜单", "SettingsLibraryPathActions", 300, 375, { path, canRebind: true, canTransfer: true }],
    ["settings.library.transfer", "迁移影片 · 存储目录", "MovieTransferDialog", 420, 120, { paths: [path] }],
  ],
  "设置 · 目录管理与整理": [
    ["settings.library.add", "添加资料库目录", "SettingsLibraryPathAddDialog", 540, 520, { ...add, open: true, contentClass: "" }],
    ["settings.library.remove", "移除资料库目录", "SettingsLibraryPathRemoveDialog", 480, 330, { open: true, pending: path, busy: false, contentClass: "" }],
    ["settings.library.organize", "整理资料库", "SettingsOrganizeSection", 490, 230, { organizeLibrary: true, organizeLibrarySaving: false, organizeLibraryError: "" }],
    ["settings.library.movies", "影片维护", "SettingsMovieMaintenance", 520, 340, { paths: [path], supported: true }],
    ["settings.library.movie-ai", "影片 · AI 整理", "SettingsMovieAIOrganizationCard", 520, 330],
  ],
  "设置 · 元数据": [
    ["settings.metadata.automation", "自动监控与演员资料抓取", "SettingsMetadataAutomationSection", 490, 300, {
      ...metadata, providerHealthPingAllSummary: "", providerHealthPingError: "", autoLibraryWatch: true, autoLibraryWatchSaving: false,
      autoLibraryWatchError: "", autoActorProfileScrape: false, autoActorProfileScrapeSaving: false, autoActorProfileScrapeError: "",
    }],
    ["settings.metadata.provider", "指定来源与连通性", "SettingsMetadataProviderSelectSection", 460, 220, {
      ...metadata, metadataMovieProvider: "Provider A", metadataMovieSelectOptions: ["Provider A", "Provider B"], metadataMovieSaving: false, currentProviderHealth: null,
    }],
    ["settings.metadata.chain", "来源优先级与拖动排序", "SettingsMetadataProviderChainSection", 510, 400, {
      ...metadata, canPickSpecifiedMetadata: true, providerChainDraft: ["Provider A", "Provider B"], availableProvidersForChain: ["Provider C"],
      selectedProviderToAdd: "Provider C", chainDragFromIndex: null, metadataMovieChainSaving: false, metadataMovieChainError: "", providerHealthByName: {},
    }],
    ["settings.metadata.scrape", "手动触发抓取", "SettingsMetadataTriggerScrapeSection", 430, 200, { busy: false, success: "", error: "" }],
  ],
  "设置 · 漫画与写真": [
    ["settings.media.comics", "漫画库 · 启用与监控", "SettingsComicLibrarySection", 540, 420],
    ["settings.media.photos", "写真库 · 启用与监控", "SettingsPhotoLibrarySection", 540, 420],
    ["settings.media.comic-paths", "漫画目录与导入", "SettingsComicLibraryPathsSection", 540, 290, mediaPaths],
    ["settings.media.photo-paths", "写真目录与导入", "SettingsPhotoLibraryPathsSection", 540, 290, mediaPaths],
    ["settings.media.comic-actions", "漫画目录 · 操作菜单", "SettingsComicLibraryPathActions", 270, 245, { path }],
    ["settings.media.photo-actions", "写真目录 · 操作菜单", "SettingsPhotoLibraryPathActions", 270, 245, { path }],
  ],
  "设置 · 阅读与缓存": [
    ["settings.media.reader", "漫画 · 默认阅读方式", "SettingsComicReaderSection", 490, 400, { ...idle, reader }],
    ["settings.media.viewer", "写真 · 默认浏览方式", "SettingsPhotoViewerSection", 490, 400, { ...idle, viewer: reader }],
    ["settings.media.watch", "自动监控新文件", "SettingsMediaAutoWatchCard", 460, 190, {
      kind: "comic", enabled: true, busy: false, error: "", switchTitle: "自动监控漫画目录", switchDesc: "发现新增文件时自动扫描", syncingText: "同步中",
    }],
    ["settings.media.comic-cache", "漫画缓存与清理", "SettingsComicCacheSection", 480, 290, { ...cache, status: { usedBytes: 4194304, entryCount: 12 } }],
    ["settings.media.photo-cache", "写真缓存上限", "SettingsPhotoCacheSection", 480, 260, cache],
    ["settings.media.book-ai", "书架 · AI 整理", "SettingsBookAIOrganizationCard", 490, 330, { kind: "comic" }],
  ],
  "设置 · 播放与萃取": [
    ["settings.player.playback", "播放偏好", "SettingsPlaybackSection", 540, 470, { autoSaveReady: false }],
    ["settings.player.native", "桌面原生播放开关", "SettingsDesktopPlayback", 420, 160],
    ["settings.player.subtitles", "字幕生成与模型设置", "SettingsSubtitlesSection", 530, 430],
    ["settings.player.capture", "萃取帧 · 保存与导出", "SettingsCuratedSection", 550, 490, {
      captureShortcutLabel: "C", captureFeedbackSoundEnabled: true, curatedSaveMode: "library", directorySupported: true,
      curatedFrameExportFormat: "png", curatedFrameExportMode: "library", curatedExportFormatOptions: [{ value: "png", label: "PNG" }, { value: "jpg", label: "JPEG" }],
      curatedExportFormatSaving: false, curatedExportDirLabel: "/demo/frames", curatedExportPickBusy: false, curatedExportError: "", curatedExportFormatError: "",
    }],
    ["settings.player.shortcut", "萃取帧 · 快捷键录入", "SettingsCuratedShortcutSection", 460, 180],
  ],
  "设置 · 网络与连接": [
    ["settings.network.connections", "服务器切换与管理", "SettingsServerConnectionsSection", 530, 370],
    ["settings.network.add", "添加服务器", "SettingsServerAddDialog", 490, 400],
    ["settings.network.proxy", "服务端代理与连通性测试", "SettingsNetworkSection", 540, 495, {
      useWebApi: true, proxyMode: "manual", proxyScheme: "http", proxyHost: "proxy.example.org", proxyPort: "8080", proxyUsername: "", proxyPassword: "",
      proxyAuthExpanded: false, proxySaving: false, proxyOutboundPingBusy: false, proxyJavbusBusy: false, proxyGoogleBusy: false,
      proxyJavbusStatusMessage: null, proxyGoogleStatusMessage: null, proxyStatusMessage: null,
    }],
    ["settings.network.desktop-proxy", "桌面端代理", "SettingsDesktopProxySection", 490, 320],
    ["settings.network.clients", "已连接客户端", "SettingsConnectedClientsSection", 540, 310, {
      clients: [{ key: "demo", deviceType: "desktop", browser: "Web", os: "Linux", ip: "192.0.2.1", accessKind: "remote", requestCount: 12, lastSeen: "2026-01-01T12:00:00Z" }],
    }],
    ["settings.network.wishlist", "愿望单 · 插件连接", "SettingsWishlistSection", 490, 280],
  ],
  "设置 · AI 与 MCP": [
    ["settings.ai.preferences", "AI 功能与权限", "SettingsAISection", 570, 490, { useWebApi: false }],
    ["settings.ai.models", "模型管理", "SettingsAIModels", 540, 400, { useWebApi: false }],
    ["settings.ai.editor", "模型编辑与测试", "SettingsAIModelEditor", 570, 545, {
      initial: { name: "Demo", baseUrl: "", apiKey: "", model: "demo", contextWindow: 8192 }, canActivate: true, saving: false, useWebApi: false,
    }],
  ],
  "设置 · 用量与 MCP": [
    ["settings.ai.usage", "用量概览", "SettingsAIUsageOverview", 510, 245, { ...usage, summary: { ...trend[3], failed: 1 } }],
    ["settings.ai.trend", "用量趋势 · 七天", "SettingsAIUsageTrend", 510, 230, { ...usage, trend }],
    ["settings.ai.mcp", "MCP 连接与权限", "SettingsMCPSection", 570, 530],
    ["settings.ai.snapshots", "MCP 快照记录", "SettingsMCPSnapshotsPanel", 520, 300, { canManage: true }],
    ["settings.ai.changes", "MCP 变更详情", "SettingsMCPSnapshotChanges", 520, 330, { canManage: true, busy: false, detail: { batch: { title: "示例变更", revertedCount: 0 }, entries: [{ id: "demo", seq: 1, entityType: "movie", entityId: "demo", status: "applied", summary: "示例影片", changes: [] }] } }],
  ],
  "设置 · 维护与更新": [
    ["settings.system.maintenance", "全库扫描与维护", "SettingsMaintenanceSection", 540, 425, { fullScanBusy: false, backupSupported: true, healthSupported: true }],
    ["settings.system.backup", "备份与还原", "SettingsBackupSection", 530, 410, { supported: true }],
    ["settings.system.portable", "便携资料库", "SettingsPortableLibrary", 520, 340, { supported: true }],
  ],
  "设置 · 健康与日志": [
    ["settings.system.health", "资料库健康检查", "SettingsLibraryHealthSection", 520, 380, { supported: true }],
    ["settings.system.recovery", "文件恢复", "LibraryHealthFileRecoveryCard", 510, 275, { supported: true }],
    ["settings.system.review", "抓取结果复核", "LibraryHealthScrapeReviewCard", 510, 275, { supported: true }],
    ["settings.system.logging", "日志记录与级别", "SettingsLoggingSection", 520, 320, { autoSaveReady: false }],
  ],
  "设置 · 版本与更新": [
    ["settings.system.updates", "检查版本更新", "SettingsAppUpdateSection", 510, 330, { backendVersionDisplay: "Demo", backendVersionStatus: "default" }],
    ["settings.system.auto-update", "自动下载更新", "SettingsAutoUpdateCard", 460, 165, { ...idle, enabled: true }],
    ["settings.system.desktop-update", "桌面客户端版本", "SettingsDesktopUpdateSection", 460, 170, { info: { version: "Demo", development: true }, infoError: "", result: null }],
  ],
}
