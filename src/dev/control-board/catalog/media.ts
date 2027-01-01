import { recommendCollages } from "@/lib/user-cover-collage"
import type { Examples } from "./types"

// Self-contained synthetic media, including for blank and offline libraries.
const pages = ["#236882", "#b56838", "#4a4983"].map((color, index) => {
  const imageUrl = "data:image/svg+xml," + encodeURIComponent(
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 480 320"><rect fill="' + color +
    '" width="480" height="320"/><circle cx="' + (120 + index * 100) +
    '" cy="110" r="54" fill="#ffe6a8"/><path d="M0 230L100 160L240 250L380 140L480 220V320H0" fill="#142638"/></svg>')
  return { index, imageUrl, thumbUrl: imageUrl, width: 480, height: 320 }
})
const images = pages.map(page => page.imageUrl)
const files = [1, 2].map(partIndex => ({
  id: "file-" + partIndex, partIndex, fileName: "Demo-" + partIndex + ".mp4", location: "/demo", status: "present" as const, fileSize: 268435456,
}))
const addedAt = "2026-01-01T12:00:00Z"
export const movies = pages.map(({ index, imageUrl }) => ({
  id: "demo-" + index, code: "DEMO-0" + (index + 1), title: ["海上日出", "秋日列车", "群山之夜"][index]!, studio: "Studio",
  actors: ["Lin"], tags: ["自然", "旅行"], userTags: ["风光"], runtimeMinutes: 95, rating: 4.5,
  summary: "沿着海岸寻找日出的最佳角度。", isFavorite: false, addedAt, location: "/demo", resolution: "4K", year: 2026,
  tone: "", coverClass: "bg-muted", posterUrl: imageUrl, coverUrl: imageUrl, files,
}))
const movie = movies[0]!
const tags = [{ name: "旅行", count: 8 }, { name: "自然", count: 3 }]
const filterResult = {
  movies, studioMovies: () => movies, seriesMovies: () => movies,
  selectOptions: () => ({ years: [2026], ratings: [4], resolutions: ["4K"] }),
}
const metadata = { cleanTitle: "海岸", authors: [{ name: "Lin", evidence: "Lin" }] }
const book = {
  id: "mock-comic-1", title: "海岸", tags: ["旅行"], rating: 4, isFavorite: false, pages, metadata, coverUrl: images[0],
  pageCount: pages.length, currentPageIndex: 1, addedAt, updatedAt: addedAt, readStatus: "reading", sourceFileName: "demo.zip", location: "/demo",
}
const reader = { mode: "page", fit: "contain", direction: "ltr" }
export const items = images.slice(0, 2).map((url, index) => ({ url, row: {
  id: "frame-" + index, movieId: movie.id, title: movie.title, code: movie.code, positionSec: 20 + index * 15,
  actors: movie.actors, tags: movie.tags, capturedAt: addedAt, imageBlob: new Blob([decodeURIComponent(url.slice(url.indexOf(",") + 1))], { type: "image/svg+xml" }), width: 480, height: 320,
} }))
const selection = { batchMode: true, selectedIds: ["frame-0"], nearDuplicateIds: ["frame-1"], selectGroupAriaLabel: "选择本组" }
export const wish = {
  id: "demo-wish", code: "DEMO-08", metadata: { ...movie, releaseDate: "2026-01-01", provider: "", homepage: "" },
  status: "pending", enrichmentState: "ready", completed: false, note: "", version: 1, error: "", createdAt: addedAt, updatedAt: addedAt, movieIds: [], assets: [],
}

export const media: Examples = {
  "首页 · 推荐与浏览": [
    ["home.portal", "首页 · 每日推荐与反馈", "HomepagePortal", 905, 555, {
      model: { heroMovies: movies, recentMovies: movies, continueWatching: [], recommendations: movies.map(movie => ({ movie })) },
      recommendationFeedback: [{ id: "demo", sourceMovieId: movie.id }],
    }],
    ["home.hero", "首页 · 焦点轮播", "HomeHeroCarousel", 840, 420, { movies, autoplayMs: 60000 }],
    ["home.continue", "继续观看 · 横向列表", "HomeContinueRow", 720, 375, { entries: movies.map(movie => ({ movie })) }],
    ["home.recommendation", "推荐卡片 · 撤销反馈", "HomeRecommendationCard", 245, 425, { entry: { movie }, feedback: [{ id: "demo", sourceMovieId: movie.id }] }],
    ["home.topics", "主题推荐与查看全部", "HomeTopicSection", 680, 430],
    ["home.empty", "首页 · 新建资料库", "HomepageEmptyState", 550, 425],
    ["home.skeleton", "首页 · 加载占位", "HomepagePortalSkeleton", 720, 400],
  ],
  "首页 · 历史与统计": [
    ["home.insights", "个人统计 · 时间范围与趋势", "PersonalInsightsPage", 850, 530],
    ["home.captures", "统计 · 萃取洞察", "CaptureInsightsPanel", 720, 425, { range: "30d", timezone: "UTC" }],
    ["home.history", "播放历史 · 进度卡片", "PlaybackHistoryCard", 390, 260, { movie, entry: { movieId: movie.id, positionSec: 75, durationSec: 180, playedAt: addedAt } }],
  ],
  "资料库 · 搜索与视图": [
    ["library.trash", "回收站 · 影片与文件切换", "LibraryView", 820, 420],
    ["library.browse", "资料库 · 瀑布流与批选", "LibraryPage", 830, 490, { mode: "library", visibleMovies: movies, filterResult, batchMode: true }],
    ["library.spotlight", "全库搜索", "LibrarySpotlight", 640, 420],
    ["library.saved-views", "保存的视图与高级筛选", "LibrarySavedViewsControls", 810, 440, { filterResult }],
    ["library.saved-create", "创建视图表单", "SavedViewCreateForm", 395, 255, { modelValue: "风景收藏", busy: false }],
  ],
  "资料库 · 筛选与批选": [
    ["library.facets", "多选筛选面板", "LibraryFacetPickerPanel", 340, 320, {
      title: "标签", searchLabel: "搜索标签", emptyLabel: "没有匹配的标签", selected: ["旅行"], groups: [{ id: "demo", rows: tags }], testId: "demo",
    }],
    ["library.tags", "标签来源与用户标签", "LibraryTagFilterControl", 385, 425, { metadataTags: tags, userTags: [{ name: "风光", count: 5 }], selectedTags: ["旅行"] }],
    ["library.batch.toolbar", "批量操作 · 清除选择", "BatchActionToolbar", 365, 115, { label: "批量操作", selection: "已选 3 项", clearLabel: "清空", disabled: false }],
    ["library.batch.movies", "影片批量操作栏", "LibraryBatchActionBar", 920, 200, { mode: "library", selectedCount: 3, useWebApi: true, scrapeProgress: null, scrapeBusy: false, operationBusy: false }],
    ["media.batch.books", "书架批量操作栏", "MediaBatchActionBar", 745, 180, { kind: "photos", canOrganize: true, selectedCount: 2, totalCount: 8, operationBusy: false }],
    ["library.more", "卡片 · 更多操作", "CardMoreButton", 225, 100, { title: "更多操作" }],
    ["library.still", "图片 · 原始比例", "MediaStill", 305, 220, { src: images[0], alt: movie.title, layout: "intrinsic" }],
    ["library.not-found", "找不到内容与返回操作", "NotFoundState", 470, 280, { title: "找不到影片", description: "资料库中已没有此影片。", backLabel: "返回资料库" }],
  ],
  "资料库 · 导入": [
    ["library.import.menu", "选择导入类型", "ImportMenu", 420, 350],
    ["library.import.movie", "导入影片", "MovieImportDialog", 600, 530, { open: true }],
    ["library.import.comic", "导入漫画", "ComicImportDialog", 600, 530, { open: true }],
    ["library.import.photo", "导入写真", "PhotoImportPanel", 500, 430, { active: true }],
    ["media.import.progress", "文件上传进度", "MediaImportPanel", 480, 470, {
      kind: "comic", path: "/demo", files: [{ name: "Demo.zip", size: 10240 }], skipped: 0, busy: true,
      progress: { loaded: 5120, total: 10240, percent: 50 }, error: "", canSubmit: false,
    }],
  ],
  "影片 · 详情与编辑": [
    ["movie.grid", "影片网格", "MovieGrid", 720, 415, { movies }],
    ["movie.menu", "影片卡片操作菜单", "MovieLibraryContextMenu", 325, 465, { movie, x: 18, y: 18 }],
    ["movie.detail.page", "影片详情 · 画廊与相关推荐", "DetailPage", 920, 580, { movie: { ...movie, previewImages: images }, relatedMovies: movies.slice(1) }],
    ["movie.detail.panel", "影片信息与操作", "DetailPanel", 765, 530, { movie }],
  ],
  "影片 · 标签、评论与文件": [
    ["detail.userTag", "详情 · 可筛选和移除的个人标签", "DetailUserTag", 240, 110, { tag: "自然", filterLabel: "按自然筛选", removable: true }],
    ["movie.detail.tags", "详情 · 添加用户标签", "DetailTagAddControl", 330, 195, { tags: movie.tags, saveErrorMessage: "" }],
    ["movie.detail.comments", "影片短评", "MovieCommentSection", 500, 330, { movieId: movie.id }],
    ["movie.detail.files", "影片分片与文件管理", "MovieFilesPanel", 575, 375, { movie }],
    ["movie.edit", "编辑影片信息", "MovieEditDialog", 650, 590, { open: true, movie, patchMovieDisplay: async () => movie }],
    ["movie.sources", "元数据来源", "MovieProvenanceDialog", 655, 510, { movie, open: true }],
  ],
  "影片 · 封面与预览": [
    ["movie.cover", "自定义封面", "UserCoverDialog", 660, 485, { movie, open: true }],
    ["movie.collage", "封面拼图与布局选择", "UserCoverCollagePreview", 460, 340, {
      index: 0, layouts: recommendCollages(items.map(item => ({ id: item.row.id, aspect: 1.5 })), 480, 320),
      sources: Object.fromEntries(items.map(item => [item.row.id, item.url])), label: "封面拼图", disabled: false,
    }],
    ["movie.preview", "预览图 · 切换与缩放", "PreviewImageViewer", 640, 470, { open: true, images, movieCode: movie.code }],
  ],
  "演员 · 档案与合并": [
    ["actor.profile", "演员档案与操作", "ActorProfileCard", 420, 385, { actorName: "Mina Kaze" }],
    ["actor.curation", "个人标签与变更历史", "ActorCurationDialog", 520, 360, { subject: { name: "Mina Kaze" } }],
    ["actor.photos", "演员关联写真", "ActorPhotos", 520, 335, { actorId: "Mina Kaze" }],
    ["actor.list", "演员列表、筛选与排序", "ActorsPage", 810, 460],
    ["actor.detail", "演员详情与作品", "ActorDetailPage", 720, 470, { actorName: "Lin" }],
    ["actor.picker", "搜索合并目标", "ActorMergePicker", 510, 375, { sourceName: "Lin" }],
  ],
  "演员 · 合并": [
    ["actor.merge", "合并演员 · 选择目标", "ActorMergeDialog", 660, 540, { open: true, sourceName: "Lin" }],
    ["actor.merge-fields", "合并演员 · 字段冲突", "ActorMergeProfileFields", 500, 240, {
      preview: { source: { name: "Lin" }, target: { name: "Lynn" }, profileFields: [{ field: "birthday", sourceValue: "1990-05-01", targetValue: "1990-05-02", conflict: true }] },
      decisions: { birthday: "source" }, avatars: {}, disabled: false,
    }],
  ],
  "愿望单 · 状态与操作": [
    ["wishlist.grid", "愿望单 · 网格选择", "WishlistGrid", 530, 450, { items: [wish], scrollPreserveKey: "demo" }],
    ["wishlist.playback", "愿望单 · 播放来源检查", "WishlistPlaybackCard", 490, 220, { itemId: wish.id }],
    ["wishlist.plugin", "愿望单 · 插件连接状态", "WishlistPluginStatus", 420, 170],
    ["wishlist.list", "愿望单 · 状态筛选与排序", "WishlistView", 790, 445],
    ["wishlist.detail", "愿望单 · 详情与备注", "WishlistDetailView", 760, 480],
  ],
  "萃取帧 · 浏览与批量操作": [
    ["frames.section", "详情页 · 萃取帧区块", "CuratedFramesSection", 480, 215, { movieId: movie.id }],
    ["frames.library", "萃取帧库 · 视图与筛选", "CuratedFramesLibrary", 860, 425],
    ["frames.toolbar", "时间线、演员与影片切换", "CuratedFrameLibraryToolbar", 735, 150, { batchMode: false, showSelectVisible: true, selectVisibleDisabled: false }],
    ["frames.tags", "萃取帧标签筛选", "CuratedFrameTagFilterBar", 425, 200, { summary: "2 帧", facets: tags, selectedTags: ["旅行"] }],
    ["frames.timeline", "时间线 · 近似帧提示", "CuratedFrameTimelineTab", 560, 295, { ...selection, items }],
  ],
  "萃取帧 · 分组选择": [
    ["frames.actors", "按演员分组", "CuratedFrameActorsTab", 560, 345, { ...selection, actorGroups: [["Lin", items]] }],
    ["frames.movies", "按影片分组", "CuratedFrameMoviesTab", 560, 345, { ...selection, movieGroups: [{ movieKey: movie.id, heading: movie.title, sub: movie.code, items }] }],
    ["frames.batch", "萃取帧批量导出与删除", "CuratedFramesBatchActionBar", 650, 165, { selectedCount: 2, exportBusy: false, deleteBusy: false, useWebApi: true, exportError: "" }],
  ],
  "萃取帧 · 详情与导出": [
    ["frames.menu", "萃取帧操作菜单", "CuratedFrameContextMenu", 325, 310, { frame: items[0]!.row, x: 18, y: 18, useWebApi: true }],
    ["frames.viewer", "萃取帧 · 图片适配", "FrameImageViewer", 435, 305, { src: images[0], alt: movie.title }],
    ["frames.detail", "萃取帧详情与标签编辑", "CuratedFrameDetailDialog", 815, 570, { entries: items.map(item => ({ item, sectionActor: null })) }],
    ["frames.receipt", "保存成功回执", "CaptureReceipt", 420, 135, { job: { preview: images[0], movie, positionSec: 40, committed: true, phase: "saved" }, pending: 0 }],
  ],
  "书架 · 漫画与写真详情": [
    ["comic.library", "漫画库 · 网格与批选", "ComicLibraryPage", 730, 440, { comics: [book], activeSort: "addedAt" }],
    ["photo.library", "写真库 · 网格与批选", "PhotoLibraryPage", 730, 440, { photos: [book], activeSort: "addedAt" }],
    ["book.toolbar", "书架 · 筛选与排序", "BookLibraryToolbar", 710, 175, { kind: "comics", count: 12, sort: "addedAt", tag: "旅行", tagOptions: tags }],
    ["book.menu", "书架卡片操作菜单", "BookCardContextMenu", 300, 255, { bookId: book.id, kind: "comic", title: book.title, canOrganize: true }],
    ["book.metadata", "书名与创作者", "BookMetadataFacts", 340, 170, { metadata, browseable: true }],
    ["book.comments", "书架短评", "BookCommentSection", 470, 310, { kind: "comics", entityId: book.id }],
    ["book.info", "媒体信息与书名编辑", "BookMediaInfoDialog", 590, 530, { kind: "comics", book, entityId: book.id, open: true }],
  ],
  "漫画与写真 · 编辑与删除": [
    ["comic.detail", "漫画详情", "ComicDetailPanel", 660, 475, { comic: book }],
    ["comic.edit", "编辑漫画", "ComicEditDialog", 555, 495, { comic: book, open: true, patchComic: async () => book }],
    ["comic.delete", "删除漫画确认", "ComicDeleteConfirmDialog", 455, 335, { open: true }],
    ["photo.detail", "写真详情", "PhotoDetailPanel", 660, 475, { photo: book }],
    ["photo.model", "写真 · 模特卡片", "PhotoModelCard", 360, 245, { name: "Lin" }],
  ],
  "书架 · 预览与阅读": [
    ["book.pages", "页面预览网格与分批浏览", "BookPagePreviewGrid", 630, 320, { bookId: book.id, kind: "comics", pages, total: 3 }],
    ["book.tile", "单页预览与页码", "BookPreviewTile", 290, 235, { label: "第 1 页", pageNumber: 1, retryLabel: "重试", src: images[0] }],
    ["book.reader.settings", "阅读模式、方向与适配", "BookReaderSettingsMenu", 320, 445, { ...reader, kind: "comics" }],
    ["book.stitch", "选择相邻拼页", "BookStitchPicker", 660, 445, { kind: "comics", pages, index: 1, count: 3, rtl: false }],
  ],
  "阅读器与浏览器": [
    ["comic.reader", "漫画 · 单页阅读", "ComicReader", 720, 480, { comic: book, readerDefaults: reader }],
    ["photo.viewer", "写真 · 连续滚动", "PhotoViewer", 720, 480, { photo: book, viewerDefaults: { ...reader, mode: "scroll" } }],
  ],
}
