# 手机端显示与交互适配方案

日期：2026-12-22\
状态：in-progress（M1 `REQ-0077` 与 M2 `REQ-0078` 已 `verified`，M3 `REQ-0079` 与 M4 `REQ-0080` 均为 `implemented 90%`，待真机验收）\
范围：Web 手机端（iOS Safari / iOS WebKit 浏览器 / Android Chrome / PWA 主屏幕）显示与交互适配

---

## 1. 源码现状诊断（问题根因）

结合当前仓库实现，手机端体验问题集中在以下根因：

| 位置 | 现状 | 对手机端的实际影响 |
| --- | --- | --- |
| [`index.html`](../../index.html#L6) | `<meta name="viewport" content="width=device-width, initial-scale=1.0" />` 缺少 `viewport-fit=cover`；无动态 `theme-color` 及 PWA standalone 元数据 | iOS 刘海屏与底部 Home Indicator 区域无法延伸铺满，浅/深色切换时浏览器栏底色不联动，无法通过主屏幕模式隐藏地址栏 |
| [`src/style.css`](../../src/style.css#L409-L430) | `html`、`body`、`#app` 锁定 `height: 100%; overflow: hidden;`，所有滚动局限在内部容器（`shell-scroll`、`VirtualMovieMasonry` 等）中 | 手机端 Safari / Chrome 仅在文档级滚动时自动收起地址栏，内滚导致浏览器顶底工具栏常驻占高；同时缺乏 `100dvh` 与 `env(safe-area-inset-*)` 适配 |
| [`src/layouts/AppShell.vue`](../../src/layouts/AppShell.vue#L247-L345) 与 [L550-L656](../../src/layouts/AppShell.vue#L550-L656) | 顶栏悬浮、内容从顶栏下方滚过（负 `margin-top`）及顶部渐变蒙层（`linear-gradient`）全部包裹在 `@media (min-width: 1024px)` 内；移动端（`< 1024px`）顶栏退化为静态 `flex-wrap` 占位 | 菜单、搜索、返回、筛选/排序/视图、批量、导入、通知、主题按钮同时挤在顶栏，被迫折成双行（约 120–140px 实心死区），切掉内容延伸感；底部无安全区内容延伸与渐变蒙层 |
| [`src/components/jav-library/DetailPage.vue`](../../src/components/jav-library/DetailPage.vue#L253-L278) | 预览图区采用 `flex-wrap` + `h-40 min-w-[8rem]`，最多展示 18 张 | 在 375–430px 宽度下，16:9 预览图单张约占一整行，整组预览图被拉成超长竖列 |
| [`src/components/jav-library/PreviewImageViewerInner.vue`](../../src/components/jav-library/PreviewImageViewerInner.vue) | 已基于 `embla-carousel-vue` 支持左右滑动切换 | 移动端常驻左右箭头按钮挤占画幅，且缺少双指缩放（pinch-to-zoom）、双击放大与下滑关闭 |
| [`src/components/jav-library/PlayerPage.vue`](../../src/components/jav-library/PlayerPage.vue#L2325-L2339) | `toggleFullscreen()` 仅调用 `surfaceRef.requestFullscreen()`，失败时静默 `catch` | iPhone Safari 不支持普通容器 `requestFullscreen()`，导致手机端全屏按钮点击无效；且播放页尚无触控手势（双击快进/退、拖拽进度、长按倍速） |
| [`src/lib/hls-player.ts`](../../src/lib/hls-player.ts#L65-L79) | `canPlayHlsNatively()` 通过排除 `Chrome|Chromium|Edg|OPR|Brave` 与 `Firefox` 仅放行 Safari 原生 HLS | iOS 上的 Chrome / Firefox / Edge（`CriOS` / `FxiOS` / `EdgiOS`）底层均为 WebKit 且缺少 MSE，可能误判回退到不可用的 `hls.js` |
| [`src/components/jav-library/PlayerPage.vue`](../../src/components/jav-library/PlayerPage.vue#L3296-L3298) | AI 字幕为 DOM 层覆盖在 `<video>` 上方 | 切入 iOS 原生全屏播放器后，自定义 DOM 浮层全部不可见，字幕会随之消失 |
| [`src/components/jav-library/HomeHeroCarousel.vue`](../../src/components/jav-library/HomeHeroCarousel.vue) | 尚未接入触控左右滑动切图 | 手机端首页顶部轮播无法直接滑动切换 |

---

## 2. 需求拆解与分项设计方案

对应本次提出的 7 项需求与最高优先级排序，整理如下：

### 2.1 P0 · 单行悬浮顶栏 + 低频折叠进「更多」+ 顶底渐变蒙层延伸（需求 4、5、6 · 最高优先级）

1. **严格单行，禁止折行**
   - 移动端（`< 1024px`）顶栏统一改为 `flex-nowrap`，高度收敛至约 **52–56px**（叠加 `env(safe-area-inset-top)`），从样式与布局结构上彻底禁止双行折行。
   - 桌面端（`>= 1024px`）现有布局与交互保持不变。

2. **顶栏按钮分级与「更多 `…`」折叠**
   - 常规浏览 / 影片库单行保留 **4–5 个高频槽位**：
     - `[菜单 / 返回]` + `[搜索图标]` + `[筛选（带角标）]` + `[排序]` + `[更多 …]`
   - 以下低频或重桌面操作按页面收进「更多 `…`」菜单或侧栏抽屉：
     - 批量选择、保存视图管理、添加媒体/导入、通知中心、深浅色切换等。
     - 当存在未读 `needs-you` 通知时，在菜单或「更多」图标上展示轻量红点，避免信息丢失。
   - 首页 / 详情页 / 播放页顶栏进一步精简：
     - 详情 / 播放页建议仅保留 `[返回]` + `[标题/编号（单行省略）]` + `[更多 …]`，尽量把画面还给内容。
   - 激活态筛选条件 Chips 不再挤占顶栏第二行：改为紧贴悬浮顶栏下方、可横向滚动的轻薄单行条（左右边缘淡出），或仅以数字角标汇总在筛选按钮上。

3. **顶底透明悬浮与渐变蒙层延伸**
   - 将桌面端「负 `margin-top` 内容穿到顶栏下方 + 顶部 `linear-gradient` 渐变蒙层」的设计放开到移动端，使首页、影片库、详情页、播放页内容都能延伸至视口顶边，不再被实心工具栏生硬切开。
   - 底部区域允许内容延伸至视口底边（含 `env(safe-area-inset-bottom)`），底部叠加 `pointer-events: none` 的柔和渐变蒙层（背景色 → 透明，覆盖安全区与少量呼吸高度）。
   - 滚动容器底部保留 `padding-bottom: calc(<呼吸间距> + env(safe-area-inset-bottom))`，确保最后一行内容与按钮可以完整滚出蒙层与 Home Indicator 区域。

### 2.2 P0 · 浏览器与视口基础适配（需求 2）

- **`index.html` 元信息升级**：
  - `viewport` 增加 `viewport-fit=cover`；
  - 增加动态 `<meta name="theme-color">`，随明暗主题切换实时同步；
  - 增加极简 PWA 元信息（`manifest.webmanifest`、`apple-mobile-web-app-capable`、`apple-mobile-web-app-status-bar-style="black-translucent"`）。
- **高度与安全区规范**：
  - 视口高度改用 `100dvh`（以 `100%` 兜底），统一使用 `env(safe-area-inset-top/bottom/left/right)` 处理刘海屏、灵动岛、Home Indicator 以及横屏左右避让。
  - 按容器补充合理的 `overscroll-behavior`，减少嵌套滚动带来的整页橡皮筋抖动。
- **「内滚动 vs 文档滚动」权衡**：
  - 当前 `VirtualMovieMasonry` 虚拟列表与滚动位置保持依赖内部滚动容器，因此 **P0 先保留容器内滚动 + `100dvh` + `viewport-fit=cover` + PWA 主屏幕零地址栏模式**，避免为了触发 Safari 地址栏自动收起而一次性重构全站滚动架构。
  - 若后续真机体验中仍希望普通 Safari 网页态自动收起地址栏，可再单独评估让首页 / 详情页这类非虚拟滚动页面试点文档级滚动。

### 2.3 P1 · 播放器移动端与 iOS 原生适配（需求 3）

#### iOS / Safari 原生播放器可行性结论

**结论：可行，但建议采用「内联手势播放 + iOS 原生全屏/可选原生控件」双轨互补，而不是完全放弃自定义播放页。**

| 维度 | 切入 iOS 原生播放器 / 全屏可获得 | 原生全屏的限制与代价 |
| --- | --- | --- |
| 体验与系统组件 | 系统原生全屏（`video.webkitEnterFullscreen()`）、系统画中画 PiP、AirPlay、原生进度与横竖屏旋转、省电硬解、锁屏/灵动岛 `MediaSession` 控制 | 自定义 DOM 浮层全部不可见：萃取帧 / GIF 录制、进度条帧标记点、选分部、自定义手势均被系统播放器接管 |
| 字幕 | 若额外提供 WebVTT `<track kind="subtitles">`，AI 字幕可在 iOS 原生全屏内正常渲染 | 现有 DOM 覆盖式字幕在原生全屏下**不可见** |
| HLS 播放链路 | Safari 原生播放 `application/vnd.apple.mpegurl` 稳定性与省电优于 JS 解封装 | Curated 跨窗口 Seek 重建 HLS Session 的行为需在真机 iOS Safari 实测验证 |

#### 推荐实现项

1. **修复 iOS 全屏回退与状态同步**：`toggleFullscreen()` 在容器 `requestFullscreen()` 不可用时回退到 `video.webkitEnterFullscreen()`，并监听 `webkitbeginfullscreen` / `webkitendfullscreen` 同步状态。
2. **修复 iOS 第三方 WebKit 浏览器 HLS 检测**：更新 `canPlayHlsNatively()`，确保 iOS 上的 `CriOS` / `FxiOS` / `EdgiOS`（同样使用 WebKit 且无 MSE）正确走原生 HLS，而非误判回退 `hls.js`。
3. **补齐 WebVTT `<track>` 与 `navigator.mediaSession`**：
   - 将 AI 字幕内容额外以 WebVTT 格式提供（复用既有字幕资产与鉴权），挂载 `<track kind="subtitles">` 以兼容 iOS 原生全屏；
   - 接入 `navigator.mediaSession` 写入片名、演员、封面和上/下一分部动作，联动锁屏与灵动岛。
4. **内联播放手势层**：
   - 单击画面显隐控件；
   - 左 / 右侧双击快退 / 快进（-10s / +10s）；
   - 水平滑动调节进度（显示实时目标时间预览 HUD）；
   - 长按画面临时 2x 倍速播放，松手恢复并给出速度提示；
   - 垂直滑动仅在必要时做防误触处理（说明：Web 页面无法调用系统硬件屏幕亮度接口，不建议强行模拟假亮度遮罩，音量调节也需注意 iOS Safari 对 `video.volume` 的只读限制）。
5. **可选偏好开关**：在移动端播放设置中提供「优先使用系统原生播放器控件」开关，供习惯纯 iOS 原生体验的用户按需启用。

### 2.4 P1 · 手机端预览图横向滑动与灯箱升级（需求 7）

- **详情页预览图区（`DetailPage.vue`）**：
  - 移动端（`< sm` 或 `< md`）从 `flex-wrap` 竖列改为横向滚动条（CSS Scroll Snap 或 Embla 横向滑动），固定适合单屏观感的高度，露出下一张边缘提示可横向滑动，并补充 `1 / N` 计数指示。
  - 桌面端保持现有自适应铺排不变。
- **预览灯箱（`PreviewImageViewerInner.vue`）**：
  - 移动端隐藏常驻左右箭头按钮，释放完整画幅；
  - 保留顶部页码计数与关闭按钮；
  - 补充双指缩放（pinch-to-zoom）、双击放大/还原，以及向下拖拽关闭手势。

### 2.5 P1 · 全站左滑右滑交互适配（需求 1）

- **全局手势冲突红线**：**严禁拦截屏幕最左侧 24–30px 边缘**，把左缘滑动完整留给 iOS Safari / Android 系统边缘返回手势。
- **统一覆盖场景**：
  - 首页 `HomeHeroCarousel`：补齐触控左右滑动切图；
  - 首页横向推荐行：确认惯性滚动与边缘吸附自然顺滑；
  - 详情页预览图条与全屏预览灯箱：左右滑流畅切图；
  - 萃取帧详情弹窗：支持左右滑动切帧；
  - 移动端导航抽屉：支持从抽屉内或屏幕中段左滑关闭；
  - 漫画 / 写真阅读器：核对现有滑动方向与翻页热区一致性，避免冲突。

---

## 3. 建议补充的 6 项高价值移动端议题

1. **PWA「添加到主屏幕」极简支持**：只需补 `manifest.webmanifest`、图标与 iOS meta，即可在添加到主屏幕后彻底隐藏浏览器地址栏与底栏，净增约 **120–150px** 可视空间，与需求 4、5、6 的沉浸延伸感协同最佳。
2. **iOS 原生全屏下的 AI 字幕（WebVTT `<track>`）与 Media Session**：否则切入 iOS 原生播放器后字幕消失、锁屏与灵动岛无作品信息与播控。
3. **窄屏浮层统一改 Bottom Sheet（底部抽屉）& 无 Hover/无右键交互补齐**：筛选器、排序、保存视图、更多菜单、批量操作和卡片右键菜单在手机上改为底部抽屉或长按/轻量「…」触发，单手拇指可达且避免 Popover 溢出视口。
4. **iOS 输入框防自动缩放 & 软键盘避让**：确保移动端输入控件 `font-size >= 16px`（防止 Safari 聚焦时自动放大页面），弹窗高度适配 `visualViewport`，避免软键盘遮挡底部确认/保存按钮。
5. **移动端性能与渲染治理**：`backdrop-filter` 严格限定在顶底悬浮胶囊与抽屉上（绝不挂到列表卡片上，防 iOS Safari 掉帧发烫）；加上 `-webkit-tap-highlight-color: transparent` 与合理的 `touch-action` 减少误滚与点击闪烁；控制预览图加载优先级与懒加载衔接。
6. **横屏手机与平板竖屏差异化断点**：避免将 768px 平板竖屏和 375px 手机混用同一套超紧凑折叠；同时覆盖横屏手机（如 844×390）下顶栏、安全区左右避让及播放器控件不被压扁。

---

## 4. 分阶段实施路线图（M1 ～ M4）

| 阶段 | 核心目标 | 主要交付项 |
| --- | --- | --- |
| **M1（最高优先级）** | 视口底座 + 单行悬浮顶栏 + 顶底渐变延伸 | `viewport-fit=cover`、`100dvh`、动态 `theme-color`、极简 PWA manifest；移动端严格单行顶栏与「更多 `…`」折叠；首页/影片库/详情/播放页顶部与底部渐变蒙层及安全区延伸 |
| **M2** | 预览图与全局滑动交互 | 详情页预览图横向滑动 + `1 / N` 计数；预览灯箱/萃取帧弹窗去左右箭头、支持双击/双指缩放与下滑关闭；首页 Hero 轮播触控滑动与抽屉左滑关闭（避让左缘返回） |
| **M3** | 播放器移动端与 iOS 原生适配 | iOS `webkitEnterFullscreen()` 回退与状态同步；iOS 第三方 WebKit 浏览器 HLS 检测修复；WebVTT `<track>` 字幕出口与 `MediaSession`；内联触控手势层；可选原生播放器控件开关 |
| **M4** | 浮层体验收口与真机验收 | 窄屏 Popover 改 Bottom Sheet；补齐无 Hover/右键入口；输入框 `>= 16px` 与软键盘避让；覆盖 iOS Safari / iOS Chrome / iOS PWA / Android Chrome 竖横屏真机验收矩阵 |

---

## 5. 已拍板的 5 个关键决策（2026-12-22 锁定）

1. **顶栏单行「必留按钮」清单（`< 768px`）**：常规浏览/影片库单行保留 `[菜单/返回] + [搜索] + [筛选(带角标)] + [排序] + [更多 …]`，将批量管理、保存视图、添加媒体/导入、通知中心（含未读红点透出）、深浅色切换折叠进「更多 `…`」；首页保留 `[菜单] + [搜索] + [更多 …]`；详情页保留 `[菜单] + [返回] + [更多 …]`；播放页仅保留 `[返回] + [更多 …]`；强制 `flex-nowrap` 禁止双行。激活筛选 Chips 独立置于顶栏下方单行横向滚动条（无筛选时 0px 隐藏）。
2. **浏览器与视口策略**：补齐 `viewport-fit=cover`、`100dvh`、动态 `theme-color` 及极简 PWA（`public/manifest.webmanifest` + iOS standalone meta）；首阶段维持容器内滚动，确保 `VirtualMovieMasonry` 与滚动记忆稳定。
3. **iOS 播放器策略（M3）**：iPhone 全屏回退 `video.webkitEnterFullscreen()`（配合 WebVTT `<track>` 字幕、系统 PiP、AirPlay 与 `MediaSession`），内联保持触控手势，并补充移动端「优先使用系统原生播放器控件」可选开关。
4. **Bottom Sheet 范围**：纳入整体路线图 **M4**，按 M1 → M2 → M3 → M4 顺序推进。
5. **PRD 台账**：拆分为正式条目 `REQ-0077`（M1）、`REQ-0078`（M2）、`REQ-0079`（M3）、`REQ-0080`（M4）并登记进 [`docs/prd/requirements.csv`](../prd/requirements.csv)。

---

## 6. M1 实施与验收记录（2026-12-22 · `REQ-0077`）

### 已落地改动

- **视口、安全区与 PWA 基础**：[`index.html`](../../index.html) 补充 `viewport-fit=cover`、`manifest.webmanifest`、`apple-touch-icon`、standalone meta 与动态 `theme-color` 首屏同步；新增 [`public/manifest.webmanifest`](../../public/manifest.webmanifest)（复用既有 322×322 与 1024×1024 图标）；[`src/lib/theme-storage.ts`](../../src/lib/theme-storage.ts) 在明暗切换时联动 `meta[name="theme-color"]`（`#f4f6fc` / `#0d0f1a`）；[`src/style.css`](../../src/style.css) 增加 `--safe-area-*`、移动端紧凑顶栏高度变量、`100dvh`、`overscroll-behavior: none` 与 `-webkit-tap-highlight-color: transparent`。
- **移动端单行悬浮顶栏与「更多 `…`」折叠**：新增 [`src/composables/use-mobile-header-overflow.ts`](../../src/composables/use-mobile-header-overflow.ts)（`max-width: 767px`），页面级工具按需注册进「更多」菜单；[`AppShell.vue`](../../src/layouts/AppShell.vue) 在 `< 768px` 强制 `flex-nowrap` 单行、折叠添加媒体 / 通知（未读角标透出至 `…` 图标）/ 主题切换，并在顶栏下方提供独立浮动的 `[data-shell-mobile-chips]` 单行横向筛选条（无筛选时 0px 隐藏）；同步适配 [`ImportMenu.vue`](../../src/components/jav-library/ImportMenu.vue)、[`NotificationCenter.vue`](../../src/components/notification-center/NotificationCenter.vue)、[`LibraryPage.vue`](../../src/components/jav-library/LibraryPage.vue)、[`LibrarySavedViewsControls.vue`](../../src/components/jav-library/LibrarySavedViewsControls.vue)、[`BookLibraryToolbar.vue`](../../src/components/jav-library/books/BookLibraryToolbar.vue)、[`CuratedFrameLibraryToolbar.vue`](../../src/components/jav-library/CuratedFrameLibraryToolbar.vue)、[`CuratedFramesLibrary.vue`](../../src/components/jav-library/CuratedFramesLibrary.vue)、[`ActorsPage.vue`](../../src/components/jav-library/ActorsPage.vue) 与三语语言包（`shell.moreActions`、`shell.themeDark`、`shell.themeLight`）。
- **顶底渐变延伸与播放页移动端优化**：[`AppShell.vue`](../../src/layouts/AppShell.vue) 将悬浮顶栏 + 负 `margin-top` 内容穿透 + 顶部 `linear-gradient` 放开到全端，移除旧的 `< 38rem` 双行 `.books-header` 网格，增加 `pointer-events: none`（控件 `auto`）确保窄屏边缘滚动条可拖拽、空白顶栏可穿透滚动，并在移动端底部增加 `::after` 柔和渐变蒙层与安全区 `padding-bottom`；[`PlayerPage.vue`](../../src/components/jav-library/PlayerPage.vue) 与 [`PlayerGlassHeader.vue`](../../src/components/jav-library/PlayerGlassHeader.vue) 在手机端改为全出血视频、顶底暗色渐变及仅保留 `[返回] + [更多 …]` 的精简悬浮顶栏。

### 验证结果

- `python3 scripts/prd/prd_lint.py docs/prd/requirements.csv`：`OK`。
- `pnpm build`（含 `vue-tsc -b` 与打包体积预算）：通过。
- Vitest（9 个测试文件、69 项用例，涵盖新增的 `use-mobile-header-overflow.test.ts`、`theme-storage.test.ts` 及 `AppShell.test.ts` / 各工具栏 / `locales.test.ts`）：**69/69 通过**。
  - 环境备注：本机 `node_modules/.pnpm/node_modules/@vue/*` 存在指向 `.workspace/nas-qa-*` 的旧符号链接，直接跑 `vitest` 会提示找不到 `@vue/compiler-dom`；未改动 `pnpm-lock.yaml`，通过 `NODE_PATH="$(pwd)/node_modules/.pnpm/vue@3.5.42_typescript@5.9.3/node_modules"` 运行验证。
- Playwright E2E（真实 Chromium）：
  - `tests/e2e/mobile-adaptation.spec.ts`：**12/12 通过**（覆盖 430 / 390 / 375 / 320px 下 `/`, `/library`, `/fc2`, `/actors`, `/curated-frames`, `/detail/mkb-100`, `/player/mkb-100` 严格单行、无水平溢出、触控区 ≥ 44px、动态 `theme-color`、顶底渐变延伸、桌面端不受影响）。
  - `tests/e2e/book-library-toolbar.spec.ts`：**5/5 通过**；`tests/e2e/library-spotlight.spec.ts`：**15/15 通过**；`tests/e2e/page-layout.spec.ts`：**24/24 通过**；`tests/e2e/surface-materials.spec.ts`：**6/6 通过**；`tests/e2e/runtime-bootstrap.spec.ts -g "375px library controls"`：**1/1 通过**（合计 **63/63 通过**）。
  - 既有无关项备注：`runtime-bootstrap.spec.ts:389` 在当前主线已因 REQ-0072/REQ-0074 新增请求 `GET /api/metadata/scrape-batches?limit=20` 和 `GET /api/maintenance/file-recovery/candidates` 未在旧用例中 mock 而失败，未在本轮越界修改。
- **待人工实机复核**：iOS Safari / iOS PWA 主屏幕 / Android Chrome 真机刘海与 Home Indicator 实测效果。

---

## 7. M2 实施与验收记录（2026-12-23 · `REQ-0078`）

### 已落地改动

- **统一触控手势工具**：新增 [`src/lib/touch-gestures.ts`](../../src/lib/touch-gestures.ts)，内置左侧 **28px** 系统边缘返回避让（`EDGE_BACK_GUARD_PX` / `isInEdgeBackZone`）、四方向滑动与快速轻扫判定（`resolveSwipeDirection`）、双指缩放与平移边界钳制。
- **详情页移动端横向预览图**：[`DetailPage.vue`](../../src/components/jav-library/DetailPage.vue) 在 `< sm` 切换为 `overflow-x-auto snap-x snap-mandatory` 横向滑动条，单张宽图上限 `max-w-[82vw]` 露出下一张边缘提示可滑动，标题栏右侧新增 `1 / N` 计数；桌面端保持原有自适应换行铺排。
- **全屏预览灯箱手势升级**：[`PreviewImageViewer.vue`](../../src/components/jav-library/PreviewImageViewer.vue) 在手机端改为全出血 `100dvh` 无边框视口；[`PreviewImageViewerInner.vue`](../../src/components/jav-library/PreviewImageViewerInner.vue) 在 `< sm` 隐藏左右箭头按钮、补齐顶底安全区留白，新增**双击放大/还原（`1.00` ↔ `2.25`）、双指捏合缩放（`1x–4x`）、放大态单指拖拽平移、未放大态向下拖拽关闭**，并与 Embla 左右切图互斥（`watchDrag`），切图自动重置缩放。
- **全局左滑右滑交互**：
  - [`HomeHeroCarousel.vue`](../../src/components/jav-library/HomeHeroCarousel.vue)：接入跟手水平拖拽与左右滑动切图，自动暂停/恢复轮播，避让左缘 28px 系统返回手势并防止滑动后误触点击。
  - [`AppShell.vue`](../../src/layouts/AppShell.vue)：移动端导航抽屉支持抽屉内左滑跟手关闭（位移 ≥ 72px 或快速左滑）；不在主页面左缘绑定打开手势，避免冲突系统返回。
  - [`CuratedFrameDetailDialog.vue`](../../src/components/jav-library/CuratedFrameDetailDialog.vue)：在 `< sm` 隐藏浮在画面两侧的左右箭头按钮，释放滑动切帧画幅。

### 验证结果

- `python3 scripts/prd/prd_lint.py docs/prd/requirements.csv`：`OK`。
- `pnpm build`（含 `vue-tsc -b` 与打包体积预算）：通过（1.00s）。
- Vitest（6 个测试文件、46 项用例：`touch-gestures.test.ts`、`DetailPage.test.ts`、`HomeHeroCarousel.test.ts`、`PreviewImageViewerInner.test.ts`、`CuratedFrameDetailDialog.test.ts`、`AppShell.test.ts`）：**46/46 通过**（沿用 `NODE_PATH="$(pwd)/node_modules/.pnpm/vue@3.5.42_typescript@5.9.3/node_modules"`）。
- Playwright E2E（真实 Chromium）：
  - `tests/e2e/mobile-adaptation.spec.ts`：**16/16 通过**（新增 M2 4 项：详情页横向预览图与 `1 / N` 计数及桌面换行回退、全出血灯箱隐藏左右箭头与关闭、Hero 轮播左滑切图与左缘 28px 避让、导航抽屉左滑关闭）。
  - `tests/e2e/surface-materials.spec.ts`：**6/6 通过**；`tests/e2e/page-layout.spec.ts`：**24/24 通过**（首轮 `task-307` 捕获的 `DetailPage.vue` `<CardContent ref>` 问题已修复并复跑通过）。
- **待人工实机复核**：真机双指捏合缩放阻尼感、iOS Safari 边缘返回手势与横滑互斥体感。

---

## 8. M3 实施与验收记录（2026-12-23 · `REQ-0079`）

### 已落地改动

- **iOS / iPadOS 全系 WebKit 原生 HLS 检测修复**：[`src/lib/hls-player.ts`](../../src/lib/hls-player.ts) 正确放行 iOS Safari、`CriOS`、`FxiOS`、`EdgiOS` 及桌面 UA 模式 iPadOS（`maxTouchPoints > 1`）走原生 HLS；macOS Chrome 与 Windows Chrome 仍被排除。
- **iOS 原生全屏回退与状态同步**：[`PlayerPage.vue`](../../src/components/jav-library/PlayerPage.vue) 在 `toggleFullscreen()` 中当容器 `requestFullscreen()` 不可用或抛错时回退 `video.webkitEnterFullscreen()`，并监听 `webkitbeginfullscreen` / `webkitendfullscreen` 同步全屏态。
- **WebVTT `<track>` 原生字幕输出**：新增 [`src/lib/subtitle-vtt.ts`](../../src/lib/subtitle-vtt.ts)（支持 `zh-CN` / `ja` / `bilingual` 合并及偏移），[`use-player-subtitles.ts`](../../src/composables/use-player-subtitles.ts) 动态生成并回收 Blob `vttUrl`；在 iOS 原生全屏或启用系统原生控件时自动挂载 `<track kind="subtitles" default>` 并隐藏 DOM 覆盖字幕避免重影。
- **MediaSession 锁屏/灵动岛联动**：新增 [`src/composables/use-player-media-session.ts`](../../src/composables/use-player-media-session.ts) 并接入 `PlayerPage.vue`，同步片名、演员、片商、封面、播放状态、进度与播控/切集动作。
- **内联触控手势与可选系统原生控件开关**：
  - 新增 [`src/lib/player-touch-gestures.ts`](../../src/lib/player-touch-gestures.ts) 与 [`src/lib/mobile-playback-prefs.ts`](../../src/lib/mobile-playback-prefs.ts)；
  - [`PlayerPage.vue`](../../src/components/jav-library/PlayerPage.vue) 新增仅面向触控的单击显隐控件、左/右侧双击 ±10s、中心双击播放/暂停、水平拖拽进度预览 HUD、长按 380ms 临时 2× 倍速（带 `lastTouchHandledAt` 隔离桌面鼠标单击与左缘 28px 系统返回区）；
  - [`PlayerPlaybackSettingsMenu.vue`](../../src/components/jav-library/PlayerPlaybackSettingsMenu.vue) 在手机/平板视口（`< 1024px`）新增「系统原生播放器控件」开关，开启后启用 `<video controls>` 并在右上角提供一键「切回 Curated 控件」胶囊。同步补充三语词条。

### 验证结果

- `python3 scripts/prd/prd_lint.py docs/prd/requirements.csv`：`OK`。
- `pnpm build`（含 `vue-tsc -b` 与打包体积预算）：通过。
- Vitest（12 个测试文件、66 项用例，使用 `NODE_OPTIONS=--no-experimental-webstorage` 及 `NODE_PATH="$(pwd)/node_modules/.pnpm/vue@3.5.42_typescript@5.9.3/node_modules"`）：**66/66 通过**（覆盖 `hls-player`、`subtitle-vtt`、`player-touch-gestures`、`mobile-playback-prefs`、`use-player-media-session`、`use-player-subtitles`、`PlayerPlaybackSettingsMenu`、4 个 `PlayerPage.*` 回归及 `locales.test.ts`）。
- Playwright E2E（真实 Chromium）：`tests/e2e/mobile-adaptation.spec.ts` **18/18 通过**（含 M3 原生控件偏好开关与一键切回）。
- **待真机 iPhone Safari / iOS PWA 复核**：`webkitEnterFullscreen()` 原生全屏转场、原生全屏内 WebVTT 字幕显示、AirPlay、灵动岛 `MediaSession` 与真实 HLS 跨窗口 Seek。

## 9. M4 实施与验收记录（2026-12-25 · `REQ-0080`）

### 已落地改动

- 影片、漫画、写真、萃取帧及演员浏览页的筛选、排序和更多菜单按需从底部打开。影片筛选中的标签、演员、厂牌以及书签操作在抽屉内切换层级。批量工具栏保留计数和清除选择，多项操作收进「⋯」。回收站和历史的短操作栏仍可直接点击。
- 影片库、漫画、写真和萃取帧图库的卡片提供 44 × 44 CSS px 的「⋯」入口，批量选择时隐藏。影片触控菜单补充播放与收藏，编辑、刷新、删除、还原及导出沿用原有权限和确认流程。桌面保留右键菜单。
- 移动端文字输入字号至少 16px。应用根节点跟踪 visualViewport 的高度与顶部偏移，弹窗和抽屉跟随键盘调整。编辑长表单时，底部操作区保持可见，焦点字段在重排后滚入可视范围。搜索框保留顶部对齐。
- 宽度小于 768px 或宽度不超过 1023px、且高度不超过 512px 的触控设备使用紧凑顶栏。768px 竖屏平板保留完整顶栏。手机横屏时播放器标题避开返回键，控制栏让出左右和底部安全区。

### 验证范围

- [移动端浮层测试](../../tests/e2e/mobile-overlays.spec.ts) 覆盖 320px、375px、844 × 390 和 768 × 1024，检查筛选、排序、书签、批量确认、四类卡片入口、键盘升降、可视区域平移和播放器安全区。Chromium 和 Playwright WebKit 各通过 10 项。WebKit 临时会话无法向 IndexedDB 写入 Blob，萃取帧菜单用例只写入合成元数据，Chromium 使用空白测试帧。
- 全量 Chromium 回归通过 102 项，Vitest 通过 343 个文件的 1,919 项测试，ESLint、类型检查、PRD 校验和 HTML 同步检查通过。另外在 Chromium 和 WebKit 中复核了中、英、日筛选控件以及桌面右键菜单。
- 构建通过。相同锁文件和 Web API 模式下，首屏 JS 压缩体积由约 259.19 kB 增至 259.91 kB。相对仓库人工基线的两条体积提醒在本次修改前已存在。
- 真实设备验收仍待完成。iOS Safari、iOS Chrome、主屏幕 PWA 和 Android Chrome 均需在竖屏及横屏下复核系统输入法弹出与收起、菜单滚动、系统返回手势、刘海与底部手势区域。浏览器自动化通过模拟可视区域变化检查布局，无法验证系统键盘动画与真实触感。
