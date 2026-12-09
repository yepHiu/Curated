<p align="center">

  <img src="icon/curated-wordmark.png" alt="Curated" width="520" />
</p>

Internal code explorer: run `pnpm code:atlas` and open `http://127.0.0.1:8795`. See [Code Atlas](docs/guide.md#code-atlas--代码地形图) for live scans, offline exports, and build commands.

在影片详情页可生成 AI 字幕，或选择「仅重新翻译」沿用已有日语 SRT 的时间轴。可选用户配置的 AI、Qwen Flash 或 Qwen Plus 翻译，成品保存到影片旁的 `sub/`。[字幕使用说明](docs/guide.md#ai-subtitle-recognition-and-translation)

<p align="center">
  English | <a href="README.zh-CN.md">简体中文</a> | <a href="README.ja-JP.md">日本語</a>
</p>

<p align="center">
  <a href="https://img.shields.io/badge/Vue-3-42b883?style=flat-square&logo=vuedotjs&logoColor=white"><img alt="Vue 3" src="https://img.shields.io/badge/Vue-3-42b883?style=flat-square&logo=vuedotjs&logoColor=white"></a>
  <a href="https://img.shields.io/badge/TypeScript-5.x-3178c6?style=flat-square&logo=typescript&logoColor=white"><img alt="TypeScript 5.x" src="https://img.shields.io/badge/TypeScript-5.x-3178c6?style=flat-square&logo=typescript&logoColor=white"></a>
  <a href="https://img.shields.io/badge/Vite-8.x-646cff?style=flat-square&logo=vite&logoColor=white"><img alt="Vite 8.x" src="https://img.shields.io/badge/Vite-8.x-646cff?style=flat-square&logo=vite&logoColor=white"></a>
  <a href="https://img.shields.io/badge/Go-1.25+-00add8?style=flat-square&logo=go&logoColor=white"><img alt="Go 1.25+" src="https://img.shields.io/badge/Go-1.25+-00add8?style=flat-square&logo=go&logoColor=white"></a>
  <a href="https://img.shields.io/badge/SQLite-modernc-003b57?style=flat-square&logo=sqlite&logoColor=white"><img alt="SQLite modernc" src="https://img.shields.io/badge/SQLite-modernc-003b57?style=flat-square&logo=sqlite&logoColor=white"></a>
  <a href="https://img.shields.io/badge/Tailwind_CSS-v4-06b6d4?style=flat-square&logo=tailwindcss&logoColor=white"><img alt="Tailwind CSS v4" src="https://img.shields.io/badge/Tailwind_CSS-v4-06b6d4?style=flat-square&logo=tailwindcss&logoColor=white"></a>
  <a href="https://img.shields.io/badge/shadcn--vue-ui-111111?style=flat-square"><img alt="shadcn-vue" src="https://img.shields.io/badge/shadcn--vue-ui-111111?style=flat-square"></a>
  <a href="https://img.shields.io/badge/Windows-tray_ready-0078d4?style=flat-square&logo=windows&logoColor=white"><img alt="Windows tray ready" src="https://img.shields.io/badge/Windows-tray_ready-0078d4?style=flat-square&logo=windows&logoColor=white"></a>
</p>

# Curated

影片单片／批量「AI 整理」支持二次确认和标签／标题翻译／简介翻译多选，进度与记录统一在任务中心查看。见 [使用说明](docs/guide.md#movie-ai-organization-confirmation)。需更新 Server 与前端。

漫画与写真支持 [AI 资料整理](docs/guide.md#book-ai-metadata)：从标题识别作者、社团、模特或摄影师，翻译主标题；从详情「更多」、卡片右键或批量管理选中后提交后台任务，在任务中心详情中核对并批量应用，关闭页面或重启后仍可确认。已确认的作者、模特等名称支持点击标签检索同名作品。AI 写入默认额度为每分钟 10,000 次，可在设置中调整。需更新 Server 与前端。

漫画与写真移除存储目录后，对应作品退出列表；文件与用户资料保留，重新添加并扫描可恢复。见 [目录移除说明](docs/guide.md#book-storage-directory-removal)。

任务中心已接入 AI 字幕和 AI 整理：侧栏统一查看进度、历史与任务详情，字幕发起后复用同一套详情弹窗；失败字幕可选择重试未完成部分或在原任务上从头执行整个任务，任务编号保持不变，重试后退出“需处理”。使用真实任务需更新 Server 和前端；见 [任务中心使用说明](docs/guide.md#task-center)。

New macOS packages bundle the native MPV engine and dependencies; users need no MPV or Homebrew installation. New Mac profiles default to native playback (Apple Silicon, macOS 15+). Apple signing/notarization remains pending; see the [setup and delivery boundaries](docs/guide.md#macos-native-playback).

For daily Desktop testing, build once with `pnpm desktop:test:build`, then run `pnpm desktop:test`. Electron serves the compiled test pages without a Vite process; see the [test-run guide](docs/guide.md#desktop-test-runs-with-prebuilt-pages).

The Windows native-player branch now connects existing playback entries to a Desktop-managed mpv window with shared Curated controls, current login, file progress and sidebar control. Static frame capture uses the camera button or the configured shortcut (default C), saves to the Server frame library and provides preview/retry feedback. Long presses or the GIF button capture up to six media seconds; Server generates the GIF and attaches it to the same library frame, with progress/cancel/retry feedback. Playback information (Info / D) includes video/audio, drops, hardware decoding, real transfer/cache metrics and copy/save actions. It is opt-in in local Desktop settings. See the [integration guide](docs/guide.md#windows-desktop-native-playback-integration) and [implementation record](docs/plan/2026-10-05-windows-native-player-prototype.md). A user-supplied MP4 completed a five-minute comparison per engine with zero observed native drops and substantial Chromium direct drops; the Windows production pipeline now requires the pinned native engine, licenses, complete corresponding sources as a separate same-Release download, and installed-player checks. The development QA engine remains separate. See the implementation record for installer/publication status and broader playback limits.

Movies and FC2 have separate browsing entries with shared storage and tags, and a combined Watch History. Multiple files under one catalog code use one poster, a part selector and independent resume progress; see [FC2 and multipart movies](docs/guide.md#fc2-and-multipart-movies).

FC2 metadata uses dedicated Javten, official FC2, PPVDataBank and JavDB adapters with bounded field enrichment; see [FC2 metadata sources](docs/guide.md#fc2-metadata-sources) for source selection, access errors and Server upgrade requirements.

Browse by subject with [AI user-tag organization](docs/guide.md#ai-user-tags-and-homepage-topics): explicit background tasks with resumable preparation progress, concise labels in your interface language, and NFO tags kept read-only.

AI tag organization shows organized, unorganized and changed-source counts, skips problem movies for later review, defaults to unorganized movies, and supports updates, one movie, selected movies or explicit full reorganization. It reuses existing labels and corrects common vocabulary conflicts. See [AI user tags](docs/guide.md#ai-user-tags-and-homepage-topics).

AI organization history supports deleting finished, failed, paused or cancelled records from the record menu; applied tags and movie coverage stay intact.

AI prompt text is maintained as [independent TXT resources](docs/guide.md#ai-prompt-txt-resources) embedded in the Server.
Agent requests keep stable rules/history before current page data, send action source data once, and log provider-reported cache counts; see [prompt caching](docs/guide.md#agent-prompt-caching).
Agent chat can follow up on displayed cards, change its lookup when results repeat, and show a selection before preparing a write for confirmation. [Agent chat guide](docs/guide.md#agent-chat-follow-ups)

Server uses a dark icon background; Desktop uses soft off-white (`#F5F6F8`), with the same central artwork. See [brand guidelines](docs/reference/curated-brand-guidelines.md) and [asset preview](icon/brand/index.html).

Desktop can add servers through an in-page Settings dialog, and manage or switch saved connections from Settings or the tray. See [Desktop server connections](docs/guide.md#desktop-server-connections).

Curated is a local-first media library: Vue 3 frontend, Go + SQLite backend, and an Electron desktop shell. The product name is **Curated**. The repository folder and npm package may still use **`jav-shadcn`**.

Desktop’s connection page includes local proxy and login-startup settings; see [the device settings guide](docs/guide.md).

Manual GitHub Actions builds provide Windows x64 component installers and an Apple Silicon macOS Desktop installer as test artifacts; see [packaging instructions](docs/guide.md).

This README is the short public entry. For setup details, configuration, packaging, and links into the rest of `docs/`, see **[docs/guide.md](docs/guide.md)**. The HTTP API reference is **[API.md](API.md)**.

Native picture-in-picture keeps playing while you browse Curated, with return, pause and stop controls in the sidebar playback card. See [picture-in-picture playback](docs/guide.md#picture-in-picture-across-pages).

## Download

Windows installer improvements are prepared for Server 1.7.4 / Desktop 0.2.2: a dedicated destination page, explicit upgrade confirmation and conditional application shutdown. See the [installation flow](docs/guide.md#windows-installation-flow); these source versions are not a publication announcement.

Full/Server 1.7.3 and Desktop 0.2.1 add Chinese Windows setup and automatic shutdown before upgrading; Full removes registered old all-in-one installations after a verified backup. The release passed Windows/Mac CD checks; see the [migration guide](docs/guide.md#migrating-an-old-all-in-one-installation) for supported layouts and Windows acceptance.

Releases use **Curated YYYYMMDD** (then **-2**, **-3** on the same day). One Release contains updated Server and/or Desktop packages, with independent component versions and update checks. See [release operations](docs/guide.md#8-release-and-packaging).

- **Windows installers:** `Curated-Server-Setup-<version>-windows-x64.exe` and `Curated-Desktop-Setup-<version>-windows-x64.exe`; independent ZIPs are also available.
- **Apple Silicon Desktop:** `Curated-Desktop-<version>-macos-arm64.dmg` / `.zip`.

No new Full packages are built. After the first dated batch is published, Latest follows dated batches. Old all-in-one users migrate once through [Full 1.7.3](https://github.com/yepHiu/Curated/releases/tag/full-v1.7.3); existing Server users receive a bridge to the new update feed.

## Highlights

- Optional comic and photo library **Beta**, disabled by default under Settings → Libraries → Comic library / Photo library. Enable each library to reveal its configuration; see [Beta guidance](docs/guide.md#comic-and-photo-library-beta).
- Local-first Vue 3 SPA, Go HTTP API, SQLite, and a Windows-oriented Electron tray shell.
- macOS desktop uses an integrated titlebar with native window controls.
- Dual-mode development: real Web API or Mock UI behind the same service layer.
- Library browsing, scraping, import, playback, curated frames, actor identities, recommendations, and personal insights. FC2 detail pages can turn selected frames into a [cover collage](docs/guide.md#user-cover-from-curated-frames).
- Search duplicate actors, choose the retained identity and preview the merged profile; see [actor merging](docs/guide.md#merging-duplicate-actors).
- A wishlist with named source-page links, on-demand watch-site availability checks, background metadata enrichment, persistent posters, library matching and browser-plugin intake/status sync controlled by a switch in Settings → Network & devices, with no token required; added entries show green in the updated plugin; see [wishlist setup](docs/guide.md#wishlist).
- Capture previews with retry/undo, source-file frames and GIF/MP4/WebM clips; see [capture guidance](docs/guide.md#curated-capture-and-inspection).
- Independent HLS sessions, explicit resume targets, and bounded playback recovery; see [playback guidance](docs/guide.md#playback-recovery).
- External MCP clients can connect on the Server computer or over the LAN. Enabling MCP allows snapshot-backed writes by default. See [MCP connection setup](docs/guide.md#mcp-over-lan).
- Optional PIN App Lock, verified backups, path migration, and Library Health repairs.
- A docked Agent panel with automatic context compaction, persistent conversation summaries and record-backed movie answers; AI settings offer configurable model context windows with capacity presets, optional tool-call limits (unlimited by default), explicit write confirmation, measured token usage, timing and audit records; see the [handbook](docs/guide.md#ai-settings-and-governance).
- GitHub Releases update checks with in-app installer download; packaged builds ship FFmpeg and a local `hls.js` runtime.

## Quick start

Requirements: Node.js current LTS (Vite 8), **pnpm**, Go `1.25.4+`.

```bash
cd backend && go run ./cmd/curated
```

```bash
pnpm install
pnpm dev
```

- Backend default: `http://127.0.0.1:8080` (loopback), health name `curated-dev`.
- Frontend default: `http://localhost:5173`.
- Copy `.env.example` to `.env`. `VITE_USE_WEB_API=true` uses the real API; set it to `false` for Mock. Restart `pnpm dev` after edits.
- Desktop shell: `pnpm dev:electron`.
- Dev backend binary: `pnpm backend:build:dev` → `backend/runtime/curated-dev.exe` on Windows, `backend/runtime/curated-dev` elsewhere. Do not name that binary `curated.exe`.

Backups support file-picker selection and guided offline recovery; backup scope, path migration, configuration keys, and release packaging are documented in [docs/guide.md](docs/guide.md). CD builds independent Windows Server / Desktop packages and Apple Silicon Mac Desktop, with version-tag releases and manual draft runs; see [release operations](docs/guide.md#8-release-and-packaging).

## Documentation

| Document | What it is |
| --- | --- |
| [docs/guide.md](docs/guide.md) | Detailed handbook and documentation index |
| [project-overview-dashboard.html](project-overview-dashboard.html) | Visual snapshot of project delivery, active requirements, Git, and worktrees |
| [API.md](API.md) | Public HTTP API reference |
| [docs/features/2026-05-03-feature-inventory.md](docs/features/2026-05-03-feature-inventory.md) | Shipped vs target feature catalog |
| [docs/README.md](docs/README.md) | How `docs/` subfolders are used |

## Repository layout

```text
src/        Vue SPA
backend/    Go module curated-backend (`cmd/curated`)
electron/   Desktop shell MVP
config/     Library-level runtime config (stays at repo root)
docs/       Handbook, reference, product, ops, plan, PRD
icon/       Brand source assets (wordmark / appicon / mark)
```

Source, tests, required assets, and all documentation/prototypes remain in Git; local artifacts follow the [repository tracking policy](docs/guide.md#repository-tracking-policy).

Build size monitoring allows normal growth, warns on unusual increases, and blocks only severe oversize; see [build reports and limits](docs/guide.md#build-size-monitoring).

## Notes

- Comic/photo browsing uses adaptive, lazy page previews with full-book page navigation; photos have bounded cached thumbnails, editable tags, and library batch management. See [the guide](docs/guide.md#漫画与写真浏览2026-09-11).

- Add media combines movie, comic and photo import in one dialog. Comic/photo Tabs appear only with their independent Beta switches enabled in the corresponding library settings; see [the guide](docs/guide.md#添加媒体2026-09-11).

- Current phase is web-first with a minimal Electron shell. Windows mpv playback uses a narrow implemented bridge; broader native capabilities remain later work.
- `docs/film-scanner/` is reference material, not the production module tree.
- Remote storage directories are read-only; configure them on the Server computer. Uploads use the Server destination. See [directory access](docs/guide.md#remote-storage-directory-access).
- Remote settings retain device preferences; Server-wide administration requires the Server computer. See [settings access](docs/guide.md#remote-settings-access).
- Server logs use a fixed default directory; local Desktop can open it. See [logging settings](docs/guide.md#server-logging).
- Remote Desktop connections expose only Desktop updates; Server installer actions require a confirmed local connection. Desktop installation currently uses manual downloads. See [update behavior](docs/guide.md#update-target-and-remote-connections).
- About shows independent Server and Desktop versions. Current numbers, the macOS libmpv bundle, and the implemented Server/Desktop split are in [component versions](docs/reference/component-versions.md). Do not copy version numbers from older notes.

## Models that helped build this project

When a later large language model takes over work in this repository, add its name to the list below.

- Composer 2.5
- DeepSeek V4
- GPT 5.5
- GPT 5.6 Terra sol
- Grok 4.6

Server identity and LAN discovery, Desktop device settings, upgrade compatibility and release packaging: [guide](docs/guide.md).

AI 字幕任务支持侧栏进度与恢复弹窗，成品按历史记录展示；操作见 [使用手册](docs/guide.md)。

- Android 媒体加载：首批摘要接口与派生缩略图源码已实现，使用与兼容边界见 [操作指南](docs/guide.md#android-媒体加载优化2026-11-23-第一批源码) 和 [实施进度](docs/plan/2026-11-23-android-media-loading-performance.md)。

Android 播放启动优化：片源能力协商、恢复与大 MP4 索引无损封装已接入源码；两端构建及真机验收边界见[性能计划](docs/plan/2026-11-23-android-media-loading-performance.md)。

Server 支持系统代理、手动配置与不使用代理三种模式，作用于刮削、AI 和更新检查。见[配置说明与平台支持](docs/guide.md#server-outbound-proxy-modes)。

## License

Copyright (c) 2026 yepHiu and Curated contributors. Curated is licensed under the [GNU General Public License v3.0](LICENSE) (`GPL-3.0-only`). Third-party components retain their respective licenses.

Server chat and AI organization for movies, comics and photo books share one on-demand OpenCode process per Server instance. [Source setup and model configuration](docs/guide.md#opencode-server-chat).
