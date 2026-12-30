import type { Examples } from "./types"
import { movies } from "./media"

const movie = movies[0]!
const server = { name: "Demo", serverId: "demo", url: "https://demo.example.org" }
const proxy = { proxyMode: "system", proxyUrl: "", launchAtLogin: false, loginSupported: true, restartRequired: false }
export const connection = {
  readSettings: async () => proxy, saveSettings: async (value: object) => ({ ...proxy, ...value }),
  readDebugInfo: async () => ({ version: "Demo", buildStamp: "2026-01-01", platform: "darwin", arch: "arm64", savedCount: 1, proxyMode: "system" }),
  probeDebugServer: async () => ({ ...server, version: "Demo", legacy: false, latencyMs: 16 }),
  openDebugDevTools: async () => {}, checkUpdate: async () => "Demo", discover: async () => [],
  list: async () => ({ connections: [server], lastUrl: server.url, desktopVersion: "Demo", development: true }),
  connect: async () => ({ ok: true }), cancel: async () => {}, forget: async () => {},
}

export const workspace: Examples = {
  "全局导航与侧栏": [
    ["shell.fault", "应用异常与重新加载", "AppFaultState", 570, 330],
    ["shell.layout", "主界面 · 顶栏与导航", "AppShell", 1050, 580],
    ["shell.mobile", "窄屏 · 菜单与搜索", "AppShell", 375, 485],
  ],
  "侧栏与任务入口": [
    ["shell.sidebar", "侧栏 · 完整导航", "AppSidebar", 295, 705],
    ["shell.sidebar.compact", "侧栏 · 紧凑导航", "AppSidebar", 125, 705, { compact: true }],
    ["shell.playback", "侧栏 · 继续播放", "SidebarPlaybackEntry", 280, 155],
    ["shell.subtitle", "侧栏 · 字幕进度", "SidebarSubtitleEntry", 305, 165],
    ["shell.organize", "侧栏 · 整理进度", "SidebarTagOrganizationEntry", 295, 155],
    ["shell.tasks", "侧栏 · 任务中心", "SidebarTaskEntry", 285, 110],
    ["home.history-list", "播放历史 · 分组与管理", "HistoryView", 725, 425],
  ],
  "播放器 · 控制与信息": [
    ["player.web", "Web 播放页 · 无片源", "PlayerPage", 820, 490, { movie, foreground: false }],
    ["desktop.player.window", "桌面播放器 · 暂停与控制栏", "DesktopPlayer", 1040, 525],
    ["player.action", "播放按钮与快捷提示", "PlayerButton", 220, 130, { tooltip: "播放", ariaLabel: "播放", size: "icon" }],
    ["player.parts", "影片分部选择", "MoviePartSelect", 395, 205, { files: movie.files, modelValue: "file-1" }],
    ["player.settings", "播放设置 · 倍速与模式", "PlayerPlaybackSettingsMenu", 335, 510, { playbackRate: 1, playbackMode: "direct", canSwitchToDirect: true }],
    ["player.native-settings", "原生播放设置 · 倍速", "PlayerPlaybackSettingsMenu", 315, 365, { playbackRate: 1.5, native: true }],
  ],
  "播放器 · 信息与列表": [
    ["player.info", "Web 播放信息", "PlaybackInfoPanel", 550, 290, {
      labels: { title: "播放信息", copy: "复制", save: "保存", close: "关闭", history: "历史" }, busy: false, feedback: "",
      groups: [{ title: "视频", rows: [{ label: "分辨率", value: "1920 × 1080" }, { label: "编码", value: "H.264" }] }],
    }],
    ["desktop.player.info", "原生播放信息", "NativePlaybackInfo", 545, 510, { lang: "zh-CN", busy: false, feedback: "" }],
    ["player.playlist.card", "播放列表 · 正在播放", "PlayerPlaylistCard", 380, 210, { movie, current: true }],
    ["player.playlist.panel", "播放列表与自动连播", "PlayerPlaylistPanel", 485, 485, { movies, currentMovieId: movie.id, autoAdvance: true, hiddenBeforeCount: 0, hiddenAfterCount: 0, totalCount: 3, currentIndex: 0 }],
    ["player.playlist.tab", "展开播放列表", "PlayerPlaylistRevealTab", 185, 190, { visible: true }],
  ],
  "字幕 · 显示与生成": [
    ["player.subtitle.menu", "字幕语言、字号与时间偏移", "PlayerSubtitleMenu", 405, 570, { available: ["zh-CN", "ja"], modelValue: { mode: "bilingual", size: 28, position: 10, offset: 0, background: true } }],
    ["player.subtitle.model", "字幕翻译模型", "SubtitleModelSelect", 390, 250, { modelValue: "qwen-flash" }],
    ["player.subtitle.job", "创建字幕任务", "SubtitleJobDialog", 615, 510, { movie, open: true }],
  ],
  "任务中心与通知": [
    ["tasks.list", "任务中心 · 过滤与任务列表", "TaskCenterView", 840, 490],
    ["tasks.detail.page", "任务详情 · 返回任务中心", "TaskDetailView", 790, 490],
    ["tasks.detail.dialog", "任务详情 · 字幕处理进度", "TaskDetailDialog", 835, 535, { taskKey: "subtitle:demo", open: true }],
    ["tasks.kind.subtitle", "字幕任务图标", "TaskKindIcon", 130, 100, { kind: "subtitle", class: "size-10" }],
    ["tasks.kind.organize", "整理任务图标", "TaskKindIcon", 130, 100, { kind: "organize", class: "size-10" }],
    ["tasks.notifications", "消息中心 · 未读与历史", "NotificationCenter", 525, 465],
  ],
  "整理与引用": [
    ["agent.selection.recent", "最近的 Agent 引用", "AgentSelectionDialog", 575, 465],
    ["tasks.organize.confirm", "影片整理 · 字段选择与确认", "AIOrganizationConfirmDialog", 610, 520],
    ["tasks.organize.history", "影片整理 · 历史与重试", "TagOrganizationDialog", 735, 530],
    ["book.organize.confirm", "书籍整理 · 确认所选作品", "BookOrganizationConfirmDialog", 565, 445, { kind: "comic" }],
    ["book.organize.history", "书籍整理 · 进度与记录", "BookOrganizationDialog", 670, 515, { kind: "comic" }],
    ["book.organize.results", "书籍整理 · 处理结果", "BookOrganizationResults", 535, 265, { canWrite: false, job: {
      id: "demo", kind: "comic", locale: "zh-CN", status: "completed", stage: "done", total: 2, processed: 2, applied: 2, pendingReview: 0, failed: 0,
    } }],
  ],
  "桌面端 · 服务器与设备": [
    ["desktop.connection.page", "服务器连接与发现", "ConnectionPage", 635, 550],
    ["desktop.connection.settings", "当前设备设置", "DesktopSettingsDialog", 505, 455, { api: connection, open: true }],
    ["desktop.connection.debug", "连接调试与检查", "DesktopDebugDialog", 590, 540, { api: connection, initialAddress: server.url, open: true }],
    ["desktop.connection.reload", "桌面右键菜单 · 重新加载", "DesktopReloadMenu", 285, 145, { label: "重新加载" }],
  ],
  "设置 · 导航": [
    ["settings.general.navigation", "设置导航与概览布局", "SettingsPage", 920, 555],
  ],
}
