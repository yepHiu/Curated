import BusinessSample from "../samples/BusinessSample.vue"
import BusinessFrame from "../samples/BusinessFrame.vue"
import type { ControlSpecimen, SpecimenStateId } from "../types"

interface Example {
  id: string
  title: string
  kind: string
  source: string
  width: number
  height?: number
  states?: SpecimenStateId[]
  desktop?: boolean
}

const groups: Record<string, Example[]> = {
  "浏览与筛选": [
    { id: "library.filter.chips", title: "筛选栏 · 已选条件", kind: "chips", source: "LibraryFilterChips", width: 390 },
    { id: "library.batch.toggle", title: "批量管理 · 图标按钮", kind: "batch", source: "LibraryBatchToggle", width: 200, states: ["default", "disabled"] },
    { id: "actor.card.compact", title: "演员卡片 · 紧凑", kind: "actor", source: "ActorLibraryCard", width: 260, states: ["default", "selected"] },
  ],
  "影片、愿望单与萃取帧": [
    { id: "biz.movie-card", title: "影片卡片 · 海报与收藏", kind: "movie", source: "MovieCard", width: 240, states: ["default", "selected"] },
    { id: "wishlist.card.pending", title: "愿望单 · 未完成", kind: "wish", source: "wishlist/WishlistCard", width: 230, states: ["default", "selected"] },
    { id: "frames.library.empty", title: "萃取帧 · 筛选为空", kind: "frames", source: "CuratedFrameEmptyState", width: 360, states: ["empty"] },
    { id: "movie.detail.rating", title: "影片评分 · 半星", kind: "rating", source: "MovieRatingStars", width: 220, states: ["default", "disabled"] },
    { id: "movie.detail.release", title: "影片详情 · 发行状态", kind: "release", source: "MovieReleaseBadge", width: 216, states: ["default", "empty"] },
  ],
  "漫画、写真与播放": [
    { id: "book.card.tags", title: "书架卡片 · 评分与标签", kind: "tags", source: "books/BookCardTagRow", width: 300, states: ["default", "empty"] },
    { id: "book.detail.rating", title: "书籍详情 · 个人评分", kind: "book-rating", source: "books/BookRatingCard", width: 380, states: ["default", "disabled"] },
    { id: "book.reader.chrome", title: "阅读器 · 拼页与翻页", kind: "reader", source: "books/BookReaderChrome", width: 450, height: 220 },
    { id: "desktop.player.control-bar", title: "Web 与独立播放器 · 控制栏", kind: "player", source: "PlayerControlPanel", width: 560, height: 165 },
    { id: "desktop.player.clip", title: "独立播放器 · 片段录制", kind: "clip", source: "NativeClipCaptureFeedback", width: 460, height: 138, desktop: true },
  ],
  "任务与设置": [
    { id: "biz.scan-progress-dock.running", title: "扫描进度 · 进行中", kind: "scan", source: "ScanProgressDockView", width: 390, height: 300 },
    { id: "settings.metadata.mode", title: "元数据 · 来源模式", kind: "metadata", source: "settings/SettingsMetadataModeSection", width: 450, height: 300 },
    { id: "settings.scope.mixed", title: "设置 · 生效范围", kind: "scope", source: "settings/SettingsScopeBadge", width: 210 },
    { id: "tasks.processing.row", title: "任务行 · 可展开", kind: "item", source: "TaskProcessingItem", width: 360, states: ["default", "error"] },
    { id: "tasks.detail.pages", title: "任务详情 · 分页", kind: "pages", source: "TaskItemsPagination", width: 315, states: ["default", "disabled"] },
    { id: "tasks.flow.stage", title: "任务阶段 · 进度节点", kind: "stage", source: "TaskStageNode", width: 260 },
    { id: "tasks.status.badge", title: "任务状态 · 标签", kind: "status", source: "TaskStatusBadge", width: 460 },
  ],
  "批量操作": [
    { id: "library.batch.actions", title: "全选与退出", kind: "actions", source: "LibraryBatchActions", width: 320, states: ["default", "disabled"] },
    { id: "agent.selection.copy", title: "复制给 Agent", kind: "copy", source: "AgentSelectionButton", width: 208, states: ["default", "disabled"] },
    { id: "agent.selection.toolbar", title: "批量选择 · 底部工具栏", kind: "toolbar", source: "ReferenceBatchActionBar", width: 480, height: 130 },
  ],
  "详情与导入": [
    { id: "movie.detail.expandable", title: "长简介 · 展开与收起", kind: "expand", source: "ExpandableText", width: 340 },
    { id: "library.import.target", title: "导入 · 目标目录", kind: "target", source: "ImportTargetPath", width: 310, states: ["default", "empty"] },
    { id: "movie.card.add-tag", title: "卡片 · 添加标签提示", kind: "hint", source: "CardAddTagHint", width: 200 },
    { id: "frames.card.preview", title: "萃取帧 · 单帧卡片", kind: "frame", source: "CuratedFrameCard", width: 310, states: ["default", "selected"] },
    { id: "frames.group.toggle", title: "萃取帧 · 分组选取", kind: "group", source: "CuratedFrameGroupToggle", width: 190, states: ["default", "selected"] },
  ],
  "书架": [
    { id: "comic.card.default", title: "漫画 · 阅读进度", kind: "comic", source: "comics/ComicCard", width: 236, states: ["default", "selected"] },
    { id: "photo.card.default", title: "写真 · 浏览进度", kind: "photo", source: "photos/PhotoCard", width: 236, states: ["default", "selected"] },
    { id: "book.detail.facts", title: "书籍详情 · 页数与入库时间", kind: "facts", source: "books/BookDetailFacts", width: 295 },
    { id: "book.card.empty", title: "书架 · 无筛选结果", kind: "empty", source: "MediaEmptyState", width: 290 },
  ],
  "确认弹窗": [
    { id: "frames.delete-dialog.confirm", title: "萃取帧 · 删除确认", kind: "delete-frame", source: "CuratedFrameDeleteConfirmDialog", width: 470, height: 350 },
    { id: "movie.metadata.refresh", title: "影片 · 刷新元数据确认", kind: "refresh", source: "MovieMetadataRefreshConfirmDialog", width: 470, height: 350 },
  ],
  "播放器与统计": [
    { id: "player.timeline.hover", title: "进度条 · 悬停位置", kind: "hover", source: "PlayerProgressHoverIndicator", width: 315 },
    { id: "player.timeline.markers", title: "进度条 · 萃取帧标记", kind: "markers", source: "PlayerProgressFrameMarkers", width: 360 },
    { id: "player.header.default", title: "播放页 · 玻璃标题栏", kind: "heading", source: "PlayerGlassHeader", width: 360 },
    { id: "settings.watch.heatmap", title: "统计 · 观看时长热力图", kind: "heatmap", source: "settings/SettingsWatchTimeHeatmap", width: 730, height: 420 },
  ],
  "Desktop 连接页": [
    { id: "desktop.connection.row", title: "连接页 · 已保存服务器", kind: "connection", source: "desktop-connection/ConnectionRow", width: 460, desktop: true, states: ["default", "selected", "disabled"] },
    { id: "desktop.connection.proxy", title: "连接页 · 手动代理", kind: "proxy", source: "desktop-connection/DesktopProxyFields", width: 440, height: 260, desktop: true },
  ],
}

export const BUSINESS_SPECIMENS = Object.entries(groups).flatMap(([group, examples]) => examples.map((example): ControlSpecimen => {
  const { id, title, kind, source, width, height, desktop } = example
  const symbolName = source.split("/").at(-1)!
  const folder = source.startsWith("desktop-") ? "src/" : "src/components/jav-library/"
  const sourceFile = folder + source + ".vue"
  return {
    id, title, group, symbolName, sourceFile, section: "business", status: "active",
    subtitle: symbolName, variantLabel: title, implementationKind: "component", reuseScope: "local-exception",
    reuseNote: group, platform: desktop ? "desktop" : "all", specCompliance: "pending-review",
    platformNote: desktop ? "在 Desktop 连接页或原生播放窗口复核。演示未连接本机服务。" : undefined,
    verificationStatus: desktop ? "pending-env" : "verified",
    states: example.states ?? ["default"], stageMinWidth: width, stageMinHeight: height,
    isOverlay: Boolean(height), component: height ? BusinessFrame : BusinessSample,
    props: { kind }, usedIn: [sourceFile],
  }
}))
