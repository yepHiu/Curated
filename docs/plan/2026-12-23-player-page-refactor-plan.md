# PlayerPage.vue 拆分重构方案

**日期**：2026-12-23  
**分支**：`refactor/tech-debt-t0`（见总计划 [T0 技术债治理总计划](2026-12-23-tech-debt-t0-governance-plan.md)）  
**目标文件**：`src/components/jav-library/PlayerPage.vue`  
**背景**：合并移动端适配（触控手势、WebKit 原生全屏、Media Session）后，`PlayerPage.vue` 已膨胀至 **3,927 行**，其中 `<script setup>` 占 **3,359 行（85.5%）**，属于典型的 God Component。

---

## 一、现状量化（基线 `cf216bda`）

| 维度 | 数值 |
|------|------|
| 总行数 | 3,927 |
| `<script setup lang="ts">` | 3,359 行（L1–L3360） |
| `<template>` | 527 行（L3362–L3888） |
| `<style scoped>` | 38 行（L3890–L3927） |
| `ref()` / `shallowRef()` / `reactive()` | 51 个 |
| `computed()` | 54 个 |
| `watch()` | 15 个 |
| 顶层 `let` 状态/定时器/序列号 | 51 个 |
| 函数（`function` / `async function`） | 130 个 |

### 核心问题

1. **职责极度混杂**：播放内核、HLS 恢复、进度条/时钟对账、萃取帧与短片段导出、播放统计与诊断轮询、快捷键、移动端触控手势与 WebKit 全屏、播放列表导航、外部原生播放器拉起、宿主暴露接口全部塞在一个文件里。
2. **共享可变状态过多**：51 个顶层 `let`（如 `playbackLoadSeq`、`sourceAttachSeq`、`hlsWindowWaitGeneration`、`clipPollGeneration`、`sessionDiagnosticsPollGen`、13 个 `touch*` 内部状态等）跨多个功能域读写，极易产生隐式耦合和竞态。
3. **已有 `lib/` 和 `composables/`，但编排层全堆回组件**：仓库里其实已经抽了不少纯函数（`player-hls-seek.ts`、`player-playback-clock.ts`、`player-playback-stats.ts`、`player-shortcuts.ts`、`use-player-clip-capture.ts` 等），但它们的状态胶水和生命周期监听全部又写回了 `PlayerPage.vue`。
4. **结构乱序**：`onMounted` / `onBeforeUnmount` / `onUnmounted` 在 L1425–L1452，而它们依赖或相关的 `onTimeUpdate`、`seekToAbsolutePlaybackTime`、`bindHlsStats`、`startFpsTracking`、`stopHostedPlayback` 却散布在文件后半段（L1535–L3091）。

---

## 二、职责拆解地图

按现有行号归类，`<script setup>` 主要包含 7 大块：

| 职责域 | 主要位置 | 典型符号 |
|--------|----------|----------|
| 播放核心与 HLS 生命周期（resolve / attach / recover / fallback / switch / seek） | L334–L367, L977–L1358, L1784–L1940, L2128–L2207, L2706–L2868 | `loadPlayback`, `syncVideoSource`, `recoverHlsPlayback`, `fallbackHlsToDirect`, `switchPlaybackMode`, `seekToAbsolutePlaybackTime`, `resumeHlsAfterWindowExhaustion` |
| 进度条、时间轴与权威时钟对账 | L805–L881, L1444–L1783 | `reconcileDisplayedPlaybackClock`, `onTimeUpdate`, `onLoadedMetadata`, `onProgressSliderInput`, `onProgressSliderCommit`, `syncBufferedRangeFromVideo` |
| 萃取帧标记、截图队列与短片段导出（GIF/MP4/WebM） | L462–L750, L2297–L2324 | `loadCuratedFrameMarkers`, `beginCuratedPress`, `submitClipExport`, `pollClipExportTask`, `extractSourceFrame`, `cancelClipExport` |
| 播放统计、FPS 采样与会话诊断轮询 | L286–L316, L882–L944, L1961–L2000, L2507–L2705, L2907–L3070 | `refreshSessionDiagnostics`, `bindHlsStats`, `startFpsTracking`, `exportPlaybackInfo`, `playbackStatsRows` |
| 键盘快捷键与交互控制 | L2208–L2296, L2001–L2127, L2325–L2340 | `onPlaybackKeydown`, `onPlaybackKeyup`, `seekDelta`, `stepFrame`, `onVolumeSlider`, `toggleMute`, `toggleFullscreen` |
| 播放列表导航与多文件切换 | L190–L252, L359–L363 | `openPlaylistMovie`, `openPlaylistPrevious`, `openPlaylistNext`, `openMoviePart` |
| 移动端触控手势与 WebKit 全屏适配 | L470–L670 | `onVideoStageTouchStart/Move/End/Cancel`, `showTouchTapSeekHud`, `isTouchScrubbing`, `isTouchBoosting`, `onWebKitBeginFullscreen/EndFullscreen` |
| 外部原生播放器拉起与宿主桥接 | L420–L460, L2667–L2758, L3333–L3353 | `openNativePlayer`, `publishActivePlaybackSession`, `stopHostedPlayback`, `seekHostedPlayback`, `exitHostedPictureInPicture` |

---

## 三、分阶段拆分计划（低风险渐进式）

原则：**每次只抽 1 个独立 composable，不改行为，不改模板结构，每步跑完现有 `PlayerPage.*.test.ts` 验证。**

现有测试安全网：
- `src/components/jav-library/PlayerPage.frame-markers.test.ts`
- `src/components/jav-library/PlayerPage.i18n.test.ts`
- `src/components/jav-library/PlayerPage.loading.test.ts`
- `src/components/jav-library/PlayerPage.progress-hover.test.ts`

### Phase 1：无痛剥离外围独立域（预计净减 ~1,160 行）

1. **`usePlayerTouchGestures`**（`src/composables/use-player-touch-gestures.ts`，~180 行）
   - 收纳：移动端触控双击快进/退、滑动 scrub、长按倍速状态、`touch*` 内部 `let`、`onVideoStageTouchStart/Move/End/Cancel`、`wasRecentlyHandledByTouch`、`cleanupTouchGestures`。
2. **`usePlayerStatsDiagnostics`**（`src/composables/use-player-stats-diagnostics.ts`，~430 行）
   - 收纳：`playbackStats`、`sessionDiagnostics`、FPS `requestVideoFrameCallback`/fallback 采样、`bindHlsStats`、`refreshSessionDiagnostics` 轮询、`playbackStatsRows`、`playbackStatsGroups`、`exportPlaybackInfo`。
   - 依赖最小，只读取 `videoRef`、`playbackDescriptor`、`currentTime`、`hlsInstance`、`locale`、`t`。
3. **`usePlayerCuratedCapture`**（`src/composables/use-player-curated-capture.ts`，~350 行）
   - 收纳：`frameMarkers` 加载与追加、`beginCuratedPress`/`cancelCuratedPress`/`retryCapture`/`viewCapture`、`extractSourceFrame`、`submitClipExport`/`pollClipExportTask`/`cancelClipExport`、以及相关定时器与预览 URL 释放。
   - 对外只暴露状态和动作回调。
4. **`usePlayerNativeLaunch`**（`src/composables/use-player-native-launch.ts`，~120 行）
   - 收纳：`nativePlayerPreset`、`nativePlayerLabel`、`openNativePlayer` 及其错误提示。

### Phase 2：拆解交互与时间同步（预计净减 ~530 行）

5. **`usePlayerVolume`**（`src/composables/use-player-volume.ts`，~80 行）
   - 收纳：`volume`、`playbackMuted`、`volumeSliderDisplay`、`onVolumeSlider`、`toggleMute`、`adjustVolume` 及持久化。
6. **`usePlayerProgressClock`**（`src/composables/use-player-progress-clock.ts`，~320 行）
   - 收纳：时钟同步循环（`reconcileDisplayedPlaybackClock`）、乐观 seek 状态、`bufferedUntilSec`、`progressSliderValue`、hover ratio、commit 后 blur 恢复逻辑。
7. **`usePlayerHotkeys`**（`src/composables/use-player-hotkeys.ts`，~120 行）
   - 收纳：`onPlaybackKeydown`、`onPlaybackKeyup` 绑定与卸载；接收语义动作回调对象（play/pause、seek、stepFrame、volume、fullscreen、capture 等）。

### Phase 3：收敛核心播放会话状态机（预计净减 ~1,350 行）

8. **`usePlayerPlaybackSession`**（`src/composables/use-player-playback-session.ts`，核心）
   - 收纳：`playbackSrc`、`playbackDescriptor`、`playbackError`、`playbackLoadSeq`、`AbortController`、`loadPlayback`、`syncVideoSource`、HLS 实例与恢复策略（`recoverHlsPlayback` / `fallbackHlsToDirect` / `switchPlaybackMode` / `resumeHlsAfterWindowExhaustion`）、`seekToAbsolutePlaybackTime`、会话释放队列 `playbackSessionCleanupIds`、以及 `playbackRollback`。
   - 这是耦合最重、风险最高的一块，放在前两阶段完成、组件体积已经明显缩小后再拆。

---

## 四、目标形态

完成后，`PlayerPage.vue` 仅保留：
- props / emits / `defineExpose`
- 各 composable 的组装与生命周期挂接（约 250–350 行 `<script setup>`）
- `<template>`（~450 行）与 `<style scoped>`（~40 行）

整体控制在 **~750–850 行**左右，可读性和后续维护成本显著下降。

---

## 五、验证方式

每完成一个 composable 抽取后执行：

```bash
pnpm vitest run src/components/jav-library/PlayerPage.frame-markers.test.ts src/components/jav-library/PlayerPage.i18n.test.ts src/components/jav-library/PlayerPage.loading.test.ts src/components/jav-library/PlayerPage.progress-hover.test.ts
```

全部 Phase 完成后再补跑 `vue-tsc` 类型检查和相关 player 单测。

---

## 六、执行结果（2026-12-23 已完成）

`PlayerPage.vue` 从 **3,927 行** 降至 **1,470 行**（净减 **2,457 行 / -62.6%**；`<template>` 与 `<style scoped>` 保持不变，全部 8 个新 composable 均为零行为变更纯重构）：

| 文件 | 行数 | 提交 |
|------|------|------|
| `src/composables/use-player-touch-gestures.ts` | 222 | `7397a8e9` |
| `src/composables/use-player-stats-diagnostics.ts` | 549 | `65d0295a` |
| `src/composables/use-player-curated-capture.ts` | 502 | `3675d34b` |
| `src/composables/use-player-volume.ts` | 84 | `286873a1` |
| `src/composables/use-player-native-launch.ts` | 130 | `286873a1` |
| `src/composables/use-player-progress-clock.ts` | 350 | `6325962f` |
| `src/composables/use-player-hotkeys.ts` | 119 | `6325962f` |
| `src/composables/use-player-playback-session.ts` | 1,377 | `8d8d752c` |

**验证结果**：
- 11 套 Vitest 播放器相关测试 **64 / 64 通过**（含 `PlayerPage.{frame-markers,i18n,loading,progress-hover}.test.ts`、`PlayerPlaybackSettingsMenu.test.ts`、`PlayerView.test.ts`、`use-player-{clip-capture,media-session,subtitles}.test.ts`、`player-touch-gestures.test.ts`、`hls-player.test.ts`）。
- `pnpm typecheck`（`vue-tsc -b`）：0 错误。
- `pnpm exec eslint src/components/jav-library/PlayerPage.vue src/composables/use-player-*.ts`：0 错误、0 警告。
