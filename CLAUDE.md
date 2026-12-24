# CLAUDE.md

## Metadata preview · 2026-12-22

Development only. With `metadata_lab,no_scraper` and no `release` tag, setting `CURATED_CATALOG_DIR` registers `GET /api/metadata-lab` (HTML), `GET /api/metadata-lab/ui.js` and same-origin form `POST /api/metadata-lab` for probe, search, details and episode. Direct local management and the PIN lock apply. No database writes by the preview, no Desktop or library-config changes. [Setup](docs/guide.md#metadata-lab)

Current Server and Desktop versions, and whether macOS libmpv is bundled, are only in [docs/reference/component-versions.md](docs/reference/component-versions.md). Dated sections below are snapshots. Do not copy their version numbers forward.

## Agent chat execution — 2026-12-07

`POST /api/ai/chat` delegates tool sequencing to Server-managed OpenCode 2.4.5, with `agent-opencode-v5`. Chats and AI organization share one process per Server instance. Each chat can resume its native session. The authenticated model and MCP callbacks resolve to the active turn by native session ID. Native step and retry events drive `answer_progress`. The engine loads the library contract from OpenCode workspace instructions generated from the embedded TXT. The host keeps the configured provider credentials, chat gateway, tool evidence and human confirmations. Follow-ups can re-read a displayed card by position and see whether a previous write was confirmed. Completed retries and pagination update the terminal outcome. A textual tool envelope ends with `provider_tool_protocol`. Unverified movie prose ends with `answer_rejected`. [Agent chat guide](docs/guide.md#agent-chat-follow-ups)

## User cover from curated frames — 2026-12-01

Migration `0072_movie_user_covers.sql` stores one optional user cover per movie, separate from scraped cover and thumb files. Detail uses the full frame or baked composition through the existing cover URL. Library wall cards use an independently arranged or manually cropped 2:3 JPEG through the existing thumb URL. Metadata refresh updates scraped assets only. Delete restores scraped delivery. Sources are curated frames from any file of that movie. `POST .../user-cover/preview` bakes 2–8 frames. Optional `wallItems` lays out the same selection on an 800×1200 card with center-cropped tiles on both canvases. The preview token lasts 15 minutes in process memory. The API is not FC2-specific. The detail action is currently shown only for FC2. No library-config key. See `docs/plan/2026-12-01-fc2-user-cover-from-frames.md`.

## Internal Code Atlas — 2026-10-18

`scripts/analysis/` contains the Vue/Vite/shadcn-vue + Node internal analyzer. `pnpm code:atlas` starts loopback port 8795; scan work runs in a Worker, retains last successful results, and coalesces concurrent refreshes. Tool-only APIs: GET `/api/atlas/status`, GET `/api/atlas/snapshot`, POST `/api/atlas/scan` (same origin and `X-Code-Atlas: 1`), GET `/api/atlas/export`. These are not Go product APIs; no database or library-config changes. Build/preview/export/check commands and scope are in guide “Code Atlas”.

## macOS native playback — 2026-10-09

Mac 正式包内置固定版本 libmpv、arm64 dylib 依赖闭包、对应源码/资源、配方/SBOM 与许可；用户无需安装 MPV、Homebrew 或设置环境变量。新 Mac 安装（未保存播放偏好）默认使用原生播放器，已保存选择保留。正式包仅加载 app 内引擎，忽略开发覆盖变量；开发态仍允许 Homebrew/绝对 CURATED_NATIVE_LIBMPV。

维护者先运行 `python3 scripts/release/prepare_macos_native.py`，再设置绝对 `CURATED_NATIVE_MAC_BUNDLE` 后打包。缺资料、SHA 不符、非 arm64、外部 dylib/rpath 或最低系统不符时构建失败。当前目标 Apple Silicon + macOS 15；准备脚本是 ad-hoc 签名，没有 Apple 公证步骤。是否已有公开安装包以 GitHub Release 为准。安装后的合成媒体测试禁止读取 /opt/homebrew 和 /usr/local。无新增公共 HTTP API 或 library-config 字段；引擎与版本见 `docs/reference/component-versions.md`。

Cocoa Render API + private Unix IPC reuse existing authenticated Session/proxy/progress/capture APIs. Build requires Xcode CLI and Node headers. GPU advanced control supports hardware frame capture. Native faults may affect Desktop main process.

## Agent prompt cache reuse — 2026-10-07

Chat uses stable base rules/history before current page system context and the latest user input. Actions send source data once in user messages; TXT assets remain embedded. Versions: agent-system-v8 / agent-actions-v2. Measured DeepSeek cache hit/miss counts produce `AI prompt cache usage` Info logs; unknown is distinct from zero. No new API, library configuration or database migration; cache statistics are not added to existing report columns. Rebuild/restart Server; real hit-rate and cost gains remain unmeasured. See guide “Agent prompt caching” and docs/plan/2026-10-07-agent-prompt-cache-optimization.md.

## FC2 metadata — 2026-10-06

FC2 uses context-aware adapters in `internal/scraper/fc2` for Javten (`fc2hub`), official FC2, PPVDataBank and JavDB. Automatic queries use two concurrent sources within 45 seconds and enrich missing fields in that priority order. Explicit single providers and compatible custom chains keep their scope. Source selection/health includes PPVDataBank and JavDB; JavDB currently supports FC2 only because SDK v1.3.2 has no registered JavDB provider. Images preserve their original provider/Referer; wishlist and Agent FC2 searches reuse the adapters. Access failures retain HTTP status/challenge errors and use a five-minute automatic cooldown; official missing products are distinct. Ordinary provider chains continue after detail failure. No new API, config key or database migration. FC2 sample metadata and cover were verified read-only using the current Server proxy; source changes require a new Server build/restart or upgrade. See guide “FC2 metadata sources” and docs/plan/2026-10-06-fc2-metadata-reliability.md.

## Desktop test runs — 2026-10-06

`pnpm desktop:test:build` builds Web API pages into `.workspace/desktop-test-ui` and the Electron shell once. `pnpm desktop:test` reuses those artifacts and `.workspace/desktop-native-test-profile`, connecting to the running development Server at `127.0.0.1:8080`. Electron itself serves pages on `127.0.0.1:5183` and streams same-origin `/api`; no separate Vite/compiler/watcher runs. `CURATED_ELECTRON_FRONTEND_DIR` explicitly enables local, unpackaged test mode; packaged/remote connections keep their page source. No public API or library-config key was added. See guide “Desktop test runs with prebuilt pages”.

## FC2 / multipart API — 2026-10-04

`GET /api/library/movies?mode=fc2` selects FC2; ordinary explicit modes exclude it, empty mode is shared full-library data. List fileCount and detail files expose same-code video files. Playback/stream/session/native-play/frame/clips and progress PUT accept query fileId; descriptors, progress and captures return source identity. Capture metadata carries fileId; clip frame attachments enforce it. Migration 0064 preserves original file identity and adds per-file progress. Storage/tag resources stay shared. Source is locally verified, not published. See API.md “FC2 and movie file selection” and guide “FC2 and multipart movies”; compliance remains paused.

## Release batches — 2026-10-01 (current)

This supersedes older release policies below. New source supports one **Curated YYYYMMDD** Release, with **-2**, **-3**, etc. for later Beijing-date batches, containing Server, Desktop or both. `pnpm release:prepare` inspects each module against its published source; `--write` prepares independent versions, immutable batch metadata and Notes for review. No change means no release. `release:version:show` shows both source versions. CD consumes the batch and never creates Full; old all-in-one CLI/publication triggers are disabled. Shared/unknown delivery inputs conservatively affect both modules and need scope review. Same-source retries reuse versions and batch identity.

About & Updates remains per-component: Desktop uses desktop.json; new Server uses server-v2.json. The first Server-containing batch uses a legacy-compatible server-v tag but a dated title, and publishes both Server feeds; old server.json remains pinned to this bridge thereafter. New date-tagged Server releases require the bridge. Both components can share the bridge Release. Latest selects the greatest dated batch, with historical Full fallback until the first batch. No new HTTP API or library-config setting. Implementation is local until explicitly pushed/published; real Windows/Mac package gates remain in CD. Current operations: docs/guide.md §8; design/history: docs/plan/2026-03-31-production-packaging-and-config-strategy.md.

## Windows installer flow — 2026-09-29

Source now targets Server **1.7.4** and Desktop **0.2.2** because both independent Windows installers changed. These are prepared versions, not a publication claim; no new Full. Setup shows existing/target versions, a dedicated destination page, an overwrite/reinstall summary, then a conditional running-application page before file replacement. Fresh installs allow an empty custom local directory; upgrades retain the registered location and reject relocation. Downgrades and unsafe/program-local-data folders are blocked. Read-only probing never stops an app; explicit confirmation requests scoped graceful shutdown with retry/manual exit/recheck. Silent shutdown requires `/CLOSECURATED=1`; interactive in-app updates do not bypass the wizard. The finish page offers launch; stopped upgrades default unchecked. First Server launch opens management, upgrades start quietly. No HTTP API or library configuration changes. Local fixture installer tests and Go checks cover these branches; production CD remains required. See `docs/guide.md` (Windows installation flow) and the production packaging plan.

## Standalone-only release policy — 2026-09-28

This supersedes earlier Full release plans below. New production releases use only `server-vX.Y.Z` / `desktop-vX.Y.Z`; no new Full packages or Full version increases. Desktop and Server advance independently only for actual changes to their deliverables; unchanged modules keep versions/packages/channels. Every Release Note states both modules' Updated/Unchanged status and Before/After versions. CD validates those rows against the tag and published channels. Both changed means two releases; no change means no release. Server-hosted Web UI belongs to Server; Electron/connection UI belongs to Desktop. Documentation/test/CI-only changes do not automatically bump either. The published baseline for that policy was Server 1.7.3 and Desktop 0.2.1; current source targets are described above. Historical Full remains for migration/recovery; Latest retains the historical Full policy, while new downloads use Releases/component channels. See `docs/guide.md` §8 and `docs/release-notes/README.md`.

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Windows native engine distribution — 2026-10-07

Windows `stage_desktop` now requires a prepared absolute `CURATED_NATIVE_BUNDLE`. `prepare_native_player.py` consumes the immutable MSYS2 production lock, validates binary/source recipe hashes and selected runtime checksums, preserves package build records, all corresponding source snapshots/Cargo dependencies and licenses, and creates a deduplicated Zstandard archive with offline restoration. Complete sources/build records are published as a separate Native Sources ZIP in the same Release; the installer retains only runtime files, licenses and an exact URL/SHA notice. Publication verifies the source asset against the locked engine and excludes it from the Desktop update feed. The x64 PE import/delay-import closure must be fully bundled or a known Windows system DLL. mpv/FFmpeg licenses remain third-party terms; Curated uses GPL-3.0-only. Packaged playback ignores the development executable override. CD installs the host compiler and verifies native operation from the installed path with synthetic authenticated media/minimal PATH; Mac stays Web. No new business API, library-config or IPC endpoint. Install/release evidence: native plan §14.18.

## Windows Desktop native integration — 2026-10-06 (branch source)

Formal main/preload now expose optional `window.javLibrary.playback`: capabilities, setPreferences, open, snapshot, command(sessionId, enum), subscribe and onWebFallback. Only the committed trusted main frame may open/change preferences; local `window.curatedPlayer` controls the current session through a separate preload. `NativePlaybackCoordinator` owns mpv/proxy/host, one serial session, captured current main Session/origin/generation, file identity, frozen queue/source query and native progress/history/daily watch-time writes. Router chooses native before PlayerView/HLS prefetch; dedicated local player reuses existing round controls and the helper's exclusive physical geometry. Default is Web; per-machine preference/volume/speed live in userData/playback-settings.json.

Static frame capture is implemented in the local player: `window.curatedPlayer.capture(sessionId, retryId?)` invokes `curated:playback-capture`; `capturePreferences()` invokes `curated:playback-capture-preferences` and reads only the existing main-page capture shortcut/sound keys via a fixed main script. mpv `screenshot-to-file ... video` creates a temporary source-resolution PNG with actual paused frame time; original play/pause state resumes. The main coordinator uploads frozen metadata/file identity and PNG via existing authenticated multipart `POST /api/curated-frames`; failed uploads retain one candidate for idempotent retry, source replacement clears it, and auth failure closes playback. Shared receipt/full-image preview and three languages are supported. `captureRevision` refreshes the main frame library. No new HTTP endpoint/config key. Automatic extra local export and frame stepping remain pending; see plan §14.15.

Native GIF capture now uses short/long camera or configured-key presses and a separate round GIF start/finish button. Local bridge methods `prepareCapture(sessionId)`, `commitCapture(sessionId,captureId,gif)`, `discardCapture(sessionId,captureId)`, `cancelClip(sessionId)` and `retryClip(sessionId)` invoke their matching curated:playback-* handlers. Main freezes one bounded candidate with actual starting frame time, reads mpv ending time, saves the still and creates GIF/10fps/640px through existing `POST /api/library/movies/{id}/clips?fileId=...` with curatedFrameId. Main owns the task ID, polls existing `GET /api/tasks/{taskId}` and cancels via `DELETE /api/tasks/{taskId}/clip`; renderer cannot supply arbitrary task IDs/URLs. Server owns generation and `/api/curated-frames/{frameId}/motion`. Media ranges are 0.4–6 seconds; main slightly reduces the cap to avoid floating-point overflow of Server's six-second check. Unsubmitted candidates expire after 60 seconds, polling after 150 seconds or five consecutive failures; replacement/quit cancels the owned task. Retry preserves the original frame ID/range, auth failure stops playback, and a rejected cancellation remains monitored. Completion bumps captureRevision. See plan §14.17; no new public API/config or Desktop FFmpeg dependency.

Playback information in the formal native window uses Info / D and `NativePlaybackInfo`: strong typed optional `NativePlayerState.diagnostics` with one-second mpv projection and proxy receive/cache metrics. Only the actual source host:port is public; byte counting is streaming/backpressure-aware, rate uses monotonic elapsed time, history is capped at 30 points, and source replacement clears stats/timers. Audio/video share the raw media stream; no fabricated DASH segments or separate transfer speeds. `window.curatedPlayer.copyDiagnostics(sessionId)` invokes `curated:playback-copy-diagnostics`; `saveDiagnostics(sessionId)` invokes `curated:playback-save-diagnostics` and returns saved/cancelled. Trusted main/local frame and current session checks apply. Main whitelists the JSON fields and uses clipboard/native save dialog; no renderer-provided text/path, full URL, cookie/PIN, movie/file ID, executable path or HWND is exported. No Server HTTP/config change; see plan §14.16 and guide “Native playback information”.

Existing HTTP contracts reused: `GET /api/auth/status`, `GET /api/library/movies/{id}`, `POST /api/library/movies/{id}/playback-session?fileId=...` with `{mode:"direct"}`, `GET /api/library/movies/{id}/stream?fileId=...`, `PUT /api/playback/progress/{id}?fileId=...`, `POST /api/library/played-movies/{id}` and `POST /api/playback/watch-time/daily`. No new public endpoint or library-config key. Auth 401/403 stops; explicit Web handoff stops native first. Successful Server commit/quit cleanup await native; close-to-tray preserves it.

Commands: `pnpm native-player:prepare` (pinned QA binary, 7-Zip), `pnpm dev:electron`, `pnpm build:desktop-player`; Windows helper needs gcc/CURATED_NATIVE_CC, non-Windows skips helper compilation. Optional absolute CURATED_NATIVE_BUNDLE stages a SHA-validated runtime/source/build/license manifest. Current QA pin is not distribution-ready; M4 complete materials and installer acceptance remain pending. The static-capture increment passes 123 Electron tests, 13 targeted frontend tests, typecheck/lint and Desktop/player builds; the real host verifies source-sized PNG, frame time, pause/play preservation and temporary-file cleanup. The GIF increment passes 140 Electron tests and 23 directed frontend tests, including real mpv ending-time reads, same-frame task retry, deadline/cancel/auth cleanup, long-press cap and release suppression. Synthetic production-main UI generated actual 640px/10fps GIF, verified short press, six-second key hold, cancellation and narrow feedback. Earlier 21 packaging tests and formal main synthetic authenticated playback/watch/lock cleanup also pass. User-supplied CD1 five minutes per engine: native zero observed drops, Chromium direct 2498/9037 (27.64%), native seek/watch passed; conditions/limits in plan §14.10. More files, full-film sync, mixed DPI/LAN/HTTPS/native install and M5 other clip formats/PiP/tracks/embedding remain pending. Prototype statements below record the earlier phase; see guide and plan §14.9/14.15/14.17 (REQ-0059).

## Project Overview

**Windows native playback prototype (2026-10-05, geometry fix 2026-10-06):** The separate `electron/native-player-prototype.ts` entry exposes a restricted `window.nativePlayerLab` bridge for connect/unlock/search/detail/resume/start/control/status, engine selection and `windowAction(fullscreen|minimize|close)`. Main owns an origin-scoped HttpOnly session, a one-file raw-media proxy and mpv named-pipe control. An independently written Win32 helper hosts mpv via `wid`; a transparent owned Electron window displays shared Curated controls. The helper exclusively sets physical geometry through SetWindowPos; main synchronizes visibility, and the overlay cannot move/resize independently. Ownership alone does not bind geometry. HWND and helper commands never reach renderer. Helper verifies overlay PID and exits on parent death/EOF. It reuses existing health/auth/library/stream/playback-session/progress APIs; no new public endpoint/config key. `pnpm dev:native-player` needs Windows MinGW gcc (or absolute `CURATED_NATIVE_CC`) and local mpv; separate profile/build output remains. At that prototype phase production main/preload/media path was unchanged; the optional formal integration section above supersedes this historical boundary. All 98 Electron tests passed, including actual overlay edge hit tests, exact physical move/resize/restore geometry and close cleanup. Native/Web composition was previously verified; production routing/engine integration, capture/PiP/HDR, mixed-DPI movement, distribution, macOS and real problematic MP4 comparison remain pending. See [plan](docs/plan/2026-10-05-windows-native-player-prototype.md) §12 and [guide](docs/guide.md#windows-native-playback-prototype). This qualifies older future-mpv statements below.

**Curated** (product name; repo folder `jav-shadcn`) is a desktop-oriented media library application for managing, browsing, scraping, and playing video collections. It consists of a Vue 3 frontend with a Go backend, using SQLite for persistence and metatube-sdk-go for metadata scraping.

**Current Architecture Phase:** Local-first Electron delivery around a shared Vue SPA + Go HTTP API boundary. Electron currently starts or reuses the Go backend, starts or reuses Vite in development, uses the Curated app icon, hides to tray on window close, marks backend requests as Curated Desktop with `X-Curated-Client: desktop-electron` plus desktop OS headers, versions its renderer entry URL across app upgrades, and exposes a narrow `window.javLibrary.pickDirectory()` preload bridge for native directory selection plus read-only `windowChrome` for the macOS integrated titlebar. Production release packaging installs `Curated.exe` as the Electron desktop shell, bundles the Go backend under `resources/app/curated.exe`, serves entry HTML without caching while keeping hashed assets immutable, and cleans only managed `frontend-dist` directories before installer upgrades; legacy combined-package details in this paragraph are historical; current independent Desktop/Server boundaries and optional Windows mpv integration are described above.

**CD:** `cd-release.yml` consumes an immutable release batch and builds the selected independent Windows and Mac packages into one dated Release. Per-component feeds remain independent; see guide §8 for the Server upgrade bridge, Latest and recovery.


**Public docs rule:** Root `README.md` is the short English entry, `README.zh-CN.md` and `README.ja-JP.md` are full translations, `docs/guide.md` is the detailed handbook and documentation index, and root `API.md` is the single public API reference. Do not rebuild the full API table or operational long-form content inside the README.

## Tech Stack

- **Frontend:** Vue 3 + TypeScript + Vite + Tailwind CSS v4 + shadcn-vue + vue-i18n
- **Backend:** Go 1.25+ with SQLite (modernc.org/sqlite), Zap logging
- **Metadata:** metatube-sdk-go for adult video metadata scraping
- **Testing:** Vitest (frontend), Go test (backend)

## Commands

### Frontend

```bash
# Install dependencies
pnpm install

# Start development server (proxies /api to 127.0.0.1:8080)
pnpm dev

# Build for production
pnpm build

# Run linter
pnpm lint

# Run tests
pnpm test

# Run single test file
pnpm test -- src/path/to/file.test.ts

# Type check only
pnpm typecheck
```

### Backend

```bash
# Build the development backend binary
cd backend
go build -o curated-dev.exe ./cmd/curated

# Run backend HTTP server (default mode)
./curated-dev.exe

# Run with specific config
./curated-dev.exe -config path/to/config.yaml

# Run in stdio mode (for future Electron bridge)
./curated-dev.exe -mode stdio

# Run the Electron shell MVP from the repo root
# Development Electron starts/reuses backend :8080 and Vite :5173.
pnpm dev:electron

# Build Electron main-process output for release assembly
pnpm release:electron-main

# Build the release backend binary
go build -tags release -o curated.exe ./cmd/curated

# Run tests
go test ./...

# Run tests for specific package
go test ./internal/storage/...

# Run with verbose output
go test -v ./internal/storage/...

# Create / verify / preflight a backup package
go run ./cmd/curated -maintenance backup-create -backup-path C:\Backups\curated.curated-backup
go run ./cmd/curated -maintenance backup-verify -backup-path C:\Backups\curated.curated-backup
go run ./cmd/curated -maintenance backup-preflight -backup-path C:\Backups\curated.curated-backup

# Restore only after Curated is fully stopped and preflight succeeds
go run ./cmd/curated -maintenance backup-restore -backup-path C:\Backups\curated.curated-backup -confirm-restore

# Plan first; apply only while Curated is fully stopped and with a verified pre-migration backup
go run ./cmd/curated -maintenance path-migrate-plan -path-from D:\Media -path-to E:\Media
go run ./cmd/curated -maintenance path-migrate-apply -path-from D:\Media -path-to E:\Media -backup-path D:\Backups\before-path-migration.curated-backup -confirm-path-migration
```

Backup format v2 contains a ZIP with a SQLite snapshot (including static capture images/thumbnails), optional `library-config.cfg`, manifest and managed wishlist assets. External media, posters/previews, motion clips and comic/photo originals are excluded; v1 remains readable. Normal runtime holds `<databasePath>.runtime.lock`; offline restore and path migration must acquire the same cross-process lock. Restore retains `.pre-restore-*` rollback files. Path migration uses a read-only plan, a strict path-column whitelist, segment-aware Windows/Unix mapping, target/conflict checks, an automatically created and verified backup, one transaction for updates plus `path_migration_audits`, and storage-binding reset. Cross-platform missing/unchecked targets require explicit `-allow-missing-paths`; target type errors and conflicts cannot be overridden. In Web API mode, Settings -> Maintenance calls the PIN-protected create, verify, and preflight endpoints with absolute paths on the backend machine; it intentionally exposes no online restore or path-migration action.

Windows binary naming rule:
- Development backend builds use `pnpm backend:build:dev` (`scripts/dev/build-backend.cjs`): `curated-dev.exe` on Windows and `curated-dev` elsewhere.
- Release/package backend builds use `curated.exe`.
- Do not generate a dev Windows backend binary named `curated.exe`, because it can conflict with the installed production backend on the same machine.

### Full Stack Development

```bash
# Terminal 1: Start backend (from repo root or backend/)
cd backend && go run ./cmd/curated
# Or build the dev binary with: pnpm backend:build:dev
# Then run: ./backend/runtime/curated-dev.exe on Windows, ./backend/runtime/curated-dev elsewhere

# Terminal 2: Start frontend dev server
pnpm dev
```

**Environment Variables:**
- `VITE_USE_WEB_API=true` - Use real backend API (set in root `.env` by default)
- `VITE_API_BASE_URL` - Override API base URL; when unset, loopback Web API dev connects directly to dev backend `:8080` to avoid Vite proxying large uploads, while release hosting on `:8081` and other modes default to same-origin `/api`
- `VITE_LOG_LEVEL` - Optional default for browser `loglevel` (`trace`|`debug`|`info`|`warn`|`error`|`silent`); overridden by `localStorage['curated-client-log-level']` when set (Settings → Logging)

### Library Behavior Configuration

Library-specific settings are persisted to `config/library-config.cfg` (JSON) and merged on startup:

- **`organizeLibrary`** - Whether to organize library files into structured folders
- **`autoLibraryWatch`** - Whether to auto-scan when files change via fsnotify (default: `true`)
- **`autoActorProfileScrape`** - Whether actors without a stored remote or local avatar are auto-queued after successful movie scrapes and by a bounded background library sweep (default: `false`)
- **`autoDownloadUpdates`** - Whether startup background update checks may automatically download and SHA256-verify a newer installer after one is discovered (default: `false`); exposed in Settings -> About & updates, and installation still remains an explicit user action
- **`launchAtLogin`** - Whether Windows login autostart is enabled for the current user (default: `false`); supported runtimes sync `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` to launch `curated(.exe) -mode tray -autostart`, which starts silently in tray mode without opening the browser on that login launch
- **`lanEnabled`** - Whether the HTTP server should bind for LAN clients (default: `false`); Settings → Network & devices persists this without requiring a PIN, and a full quit/reopen rebinds `0.0.0.0` on the same port. Host/CORS still follow the current listener until restart.
- **`metadataMovieProvider`** - Primary metadata provider for movie scraping
- **`metadataMovieStrategy`** - Higher-level provider scheduling strategy (`auto-global` | `auto-cn-friendly` | `custom-chain` | `specified`)
- **`defaultImportLibraryPathId`** - Library path id used as the target for top-bar movie imports; persisted by Settings → Media Manager → Storage Directories and consumed by `POST /api/import/movies` and resumable upload endpoints under `/api/import/movies/uploads`
- **`backupDirectory`** - Last directory used by a successful Settings -> Maintenance backup creation. Only the directory is stored; each backup still receives a new UTC-timestamped filename. Empty means no remembered destination
- **Backend logs** — Always use the application default directory (dev: `backend/runtime/logs`; Windows release: `%LOCALAPPDATA%\Curated\logs`). Legacy `logDir` overrides in either config are ignored; old files are preserved. Saving `backendLog` removes the library-config override. `logMaxAgeDays` / `logLevel` remain editable only on Server-local Desktop/Web and apply after Server restart; `logFilePrefix` remains an advanced file setting. Local Desktop shows Open log directory; remote clients cannot open it or change policies.
- **`proxy`** - Outbound HTTP proxy for the Curated backend (Metatube scraping, asset downloads); persisted here and applied as process `HTTP_PROXY` / `HTTPS_PROXY` / `ALL_PROXY` via `backend/internal/proxyenv` so `http.ProxyFromEnvironment` picks it up

Update via `PATCH /api/settings`; changes are written atomically to the config file.

## Architecture

### Frontend Structure (`src/`)

```
src/
  api/              # HTTP client and endpoint definitions
  components/
    jav-library/    # Domain-specific components
    ui/             # shadcn-vue UI components
  composables/      # Vue composables (e.g., use-scan-task-tracker.ts, use-app-toast.ts)
  domain/           # Domain types and logic
    library/
    movie/
  lib/              # Utilities and typed mock data (jav-library.ts)
  locales/          # i18n translation files (en.json, ja.json, zh-CN.json)
  router/           # Vue Router configuration
  services/         # Frontend service layer
    adapters/       # Mock adapter, future HTTP/Electron adapters
    contracts/      # Service interfaces
  views/            # Page-level components
```

**Key Frontend Patterns:**
- Use `@/` alias for imports from `src/`
- shadcn-vue components are in `src/components/ui/`
- Domain components are in `src/components/jav-library/`
- Mock data and types are in `src/lib/jav-library.ts`
- Service layer with adapter pattern for backend communication
- State management defaults to composables plus the service layer; Pinia may be introduced later through a small, bounded service/new feature, not a broad upfront migration
- Routes: `library`, `favorites`, `recent` (redirects to library), `tags` (redirects to library, preserving query), `actors`, `history`, `detail/:id`, `player/:id`, `settings`, `lock`
- PIN App Lock: Web API mode can enable a backend-enforced PIN gate. `src/services/auth-lock-service.ts` owns auth status including `pinLength`, `src/services/auth-idle-lock-service.ts` keeps regular sessions alive on user activity and redirects after idle expiry, `/lock` renders the keyboard-first lock screen with the configured number of PIN cells, and the route guard redirects locked pages to `/lock?redirect=...`.
- Playback progress: dual storage (backend SQLite in Web API mode, `localStorage` in Mock mode)
- Daily watch-time: Settings -> Overview statistics use player-reported watch-time deltas; Web API mode stores per-day/per-movie aggregates in SQLite, Mock mode stores them in `localStorage`
- History page: `src/views/HistoryView.vue` displays watch history grouped by date
- Virtual scrolling: uses `vue-virtual-scroller` for large poster grids
- i18n: uses `vue-i18n` with locale files in `src/locales/`
- Toast notifications: use `pushAppToast()` from `@/composables/use-app-toast` (backed by vue-sonner)

### Backend Structure (`backend/`)

```
backend/
  cmd/curated/      # Application entry point (Go module: curated-backend)
  internal/
    app/            # Application lifecycle and wiring
    config/         # Configuration management
    contracts/      # DTOs, error codes, shared interfaces
    library/        # Library domain service
    logging/        # Zap logger setup
    proxyenv/       # Sync library proxy config to HTTP_PROXY/HTTPS_PROXY for outbound HTTP
    scanner/        # File scanning service
    scraper/        # Metadata scraping adapter
    server/         # HTTP server and handlers
    storage/        # SQLite repository layer
      migrations/   # Database migrations
    tasks/          # Async task management
```

**Key Backend Patterns:**
- Clean architecture with repository pattern
- Contracts define DTOs shared between layers
- Storage layer handles all database access
- Services contain business logic
- Server layer handles HTTP transport

### API Routes

The backend exposes these HTTP endpoints:

```
GET    /api/health                          # Health check (name, numeric Server version, buildStamp, optional installerVersion, channel, databasePath)
GET    /api/auth/status                     # PIN App Lock status for the current browser/session, including pinLength
POST   /api/auth/setup-pin                  # Create or replace the app PIN; stores only an Argon2id salted hash
POST   /api/auth/unlock                     # Verify PIN and issue HTTP-only curated_auth cookie; trustedForever creates a non-expiring trusted-device session
POST   /api/auth/change-pin                 # Change the PIN after an unlocked session verifies the current PIN
POST   /api/auth/lock                       # Revoke the current auth session and clear curated_auth
PATCH  /api/auth/settings                   # Update non-secret PIN lock settings; pinEnabled=false disables PIN independently of LAN access
GET    /api/auth/sessions                   # List active trusted-forever sessions by safe public ID (never exposes bearer tokens)
DELETE /api/auth/sessions/{publicId}        # Revoke one trusted-forever session
POST   /api/auth/sessions/revoke-others     # Revoke all trusted-forever sessions except the current session
GET    /api/connected-clients               # Process-lifetime client visibility for Settings overview (IP/UA metadata, no MAC)
GET    /api/dev/performance                 # Dev-only CPU summary for the frontend monitor bar
GET    /api/app-update/status               # Cached packaged-app update status vs latest GitHub Release
POST   /api/app-update/check                # Force a fresh packaged-app update check
POST   /api/app-update/download             # Direct local only: download and SHA256-verify installer
POST   /api/app-update/install              # Direct local only: launch verified installer after user action
DELETE /api/app-update/downloaded-installer # Direct local only: clear installer metadata/file
GET    /api/maintenance/backups/latest      # Latest package in configured backup folder/imports; local management only
POST   /api/maintenance/backups/inspect-file # Stream one multipart file (8 GiB), preflight and retain valid package; local management only
POST   /api/maintenance/backups             # Create a consistent package without overwriting an existing destination
POST   /api/maintenance/backups/verify      # Verify manifest, hashes, files, SQLite integrity, and migrations
POST   /api/maintenance/backups/preflight   # Assess compatibility, targets, and capacity without writing live data
POST   /api/library/health/scan              # Read-only SQLite/storage/file/asset/metadata/staging diagnostics with stable findings
POST   /api/library/health/repairs           # Start an explicitly confirmed bounded metadata repair queue
GET    /api/library/health/repairs/{repairId} # Read persisted parent/child repair progress and per-item results
POST   /api/library/health/actions           # Start confirmed audited orphan-state or strict import-staging cleanup
GET    /api/homepage/recommendations        # Persisted UTC-day homepage hero + recommendation snapshot
POST   /api/homepage/recommendations/refresh # Force-regenerate the current UTC-day homepage recommendation snapshot; optional body preserveHeroMovieIds keeps the hero slate and excludeRecommendationMovieIds avoids the current rail
GET    /api/homepage/recommendations/feedback # List active explicit recommendation feedback
POST   /api/homepage/recommendations/feedback # Create idempotent movie exclusion/snooze or actor/studio/tag down-ranking feedback
DELETE /api/homepage/recommendations/feedback/{feedbackId} # Remove one feedback item and restore future candidate eligibility
GET    /api/library/movies                  # List movies with orderRevision (mode/movieIds/q/tag/actor/studio/playState/userRating/resolution/addedAfter/limit/offset). movieIds accepts a JSON array of 1–50 IDs; tag and actor may be comma-separated AND; studio may be comma-separated OR
GET    /api/library/saved-views             # List ordered versioned Saved Views
POST   /api/library/saved-views             # Create one Saved View (maximum 50)
PUT    /api/library/saved-views/order       # Transactionally replace the complete Saved View order
PATCH  /api/library/saved-views/{id}        # Rename and/or replace canonical filters
DELETE /api/library/saved-views/{id}        # Delete only the view definition
GET    /api/library/movies/{id}             # Get movie detail
GET    /api/library/movies/{id}/playback    # Descriptor; optional clientVideoCodecs and finite nonnegative startPositionSec; explicit target applied before the first HLS start
POST   /api/library/movies/{id}/playback-session  # Independent HLS session or explicit direct /stream descriptor; direct never starts forced HLS
GET    /api/playback/sessions/recent        # List active + recently archived playback sessions for diagnostics
GET    /api/playback/sessions/{id}          # Get playback session status snapshot (encoderSpeed / writtenDurationSec / lastSeekKind)
PATCH  /api/library/movies/{id}             # Update: isFavorite, rating (0-5), userTags, metadataTags, user* overrides
DELETE /api/library/movies/{id}             # Delete movie (move to trash)
DELETE /api/library/movies/{id}?permanent=true  # Permanently delete (must be in trash)
POST   /api/library/movies/{id}/restore     # Restore from trash
GET    /api/library/movies/{id}/stream      # Video stream (HTML5 video/Range requests)
POST   /api/library/movies/{id}/native-play # Legacy backend-side native player launch hook
GET    /api/playback/sessions/{id}/hls/{file} # Serve HLS playlists and segments for pushed playback sessions
POST   /api/library/movies/{id}/reveal      # Open OS file manager at primary video (server machine; path rules same as stream)
POST   /api/library/movies/{id}/scrape      # Re-scrape metadata (async task)
GET    /api/library/movies/{id}/comment     # Get user comment for movie
PUT    /api/library/movies/{id}/comment     # Upsert user comment for movie
GET    /api/library/actors                  # List actors (query: q, actorTag, sort, limit, offset)
GET    /api/library/actors/profile          # Get actor profile (query: name)
GET    /api/library/actors/{name}/asset/avatar # Get same-origin cached actor avatar
PATCH  /api/library/actors/tags             # Update actor user tags (query: name)
PATCH  /api/library/actors/external-links   # Update actor user external links (query: name)
POST   /api/library/actors/scrape           # Scrape actor metadata (async task)
POST   /api/library/actors/merge-preview    # Read-only canonical merge preview with a complete-state token
POST   /api/library/actors/merge            # Confirm and transactionally apply an actor merge
GET    /api/library/actors/merge-audits     # List persisted immutable actor merge audits
GET    /api/insights/overview               # Bounded local watch/completion/rating aggregate for 30d/90d/365d/all
GET    /api/insights/breakdown              # Bounded canonical actor/studio/tag full-attribution ranking (max 25)
GET    /api/library/played-movies           # List played movies with timestamps
POST   /api/library/played-movies/{id}      # Mark movie as played
POST   /api/library/paths                   # Add library path (Server-local only)
POST   /api/library/paths/{id}/reveal       # Open configured library root in OS file manager
GET    /api/library/paths/storage-status    # List storage availability for configured library roots
POST   /api/library/paths/storage-status/check # Fresh storage probe; optional body libraryPathIds narrows scope
POST   /api/library/paths/{id}/storage-binding/rebind # Bind a library path to the currently detected backing volume
PATCH  /api/library/paths/{id}              # Update library path (Server-local only)
DELETE /api/library/paths/{id}              # Delete library path (Server-local only)
POST   /api/library/metadata-scrape         # Batch metadata refresh by library paths
POST   /api/import/movies/code-check        # Preview catalog-code matches for filenames before import
POST   /api/import/movies                   # Copy uploaded movie files into the configured default library path (returns import.movies task)
POST   /api/import/movies/uploads           # Create resumable movie import upload session for large browser uploads
GET    /api/import/movies/uploads/{id}      # Get resumable upload status
PUT    /api/import/movies/uploads/{id}/files/{fileId}/chunks/{chunkIndex} # Upload one raw binary chunk
POST   /api/import/movies/uploads/{id}/commit # Commit staged chunks into the library and trigger scan
DELETE /api/import/movies/uploads/{id}      # Abort resumable upload and remove staging files
GET    /api/settings                        # Get settings (includes backupDirectory / autoDownloadUpdates / launchAtLogin / launchAtLoginSupported / lanEnabled / lanListening / lanAccessUrls)
PATCH  /api/settings                        # Partial update (persisted to config/library-config.cfg)
POST   /api/settings/logs/reveal             # Open default Server log directory; direct loopback only, no path input
POST   /api/proxy/ping-javbus               # Test proxy: GET https://www.javbus.com/ (body.proxy optional = use form draft; omit = use persisted proxy)
POST   /api/proxy/ping-google               # Test proxy: GET https://www.google.com/ (same body as ping-javbus)
GET    /api/ai/settings                    # Global enable/read-only/privacy; stepLimit=0 unlimited (default), optional 1–30; existing positive limits preserved
PATCH  /api/ai/settings                    # Persist policy, cancel active generation; PIN protected
GET    /api/ai/usage                       # Measured usage + timing + outcome, filters/pagination
GET    /api/ai/audit                       # Metadata-only tool activity, filters/pagination
POST   /api/ai/cleanup                     # Expired metadata and standalone action receipts only
POST   /api/ai/provider/test                # Bounded probe: 1024 output tokens / 30s; 200 + ok=false on failure
POST   /api/ai/chat                         # SSE; message_done has status + reasonCode; needs_confirmation for previews, partial/tool_step_limit for opted-in limits
GET    /api/ai/sessions                     # List persisted agent chats
POST   /api/ai/sessions                     # Create an empty agent chat
GET    /api/ai/sessions/{sessionId}         # 80 rows/page, ?cursor; receipt-derived saved/unconfirmed history outcomes; no write authority
DELETE /api/ai/sessions/{sessionId}         # Delete one agent chat and its apply receipts; business changes remain
POST   /api/ai/actions/{name}               # Experimental agent L1/L2 action (polish_comment / translate_summary / translate_title / insights_narrative)
POST   /api/ai/confirm                      # Atomic write + durable receipt; identical retry returns snapshot with replayed=true
POST   /api/scans                           # Start scan task
GET    /api/events                          # SSE task.updated snapshots with optional resync on overflow
GET    /api/tasks/recent                    # Recently finished tasks (default 30, maximum 100)
GET    /api/tasks/{taskId}                  # Get task status
POST   /api/library/movies/{movieId}/clips # GIF/MP4/WebM, 0.4–6s, bounded queue and 2-minute deadline
POST   /api/library/movies/{movieId}/frame # Source-file PNG at positionSec; bounded 20s extraction
DELETE /api/tasks/{taskId}/clip # Cancel active queued/running clip; static frame remains
GET    /api/tasks/{taskId}/artifact         # Download completed GIF/MP4/WebM clip artifact
GET    /api/playback/progress               # List all playback progress
PUT    /api/playback/progress/{movieId}     # Update playback progress
DELETE /api/playback/progress/{movieId}     # Delete playback progress
GET    /api/playback/watch-time/daily       # List daily watch-time totals for Settings overview
POST   /api/playback/watch-time/daily       # Add one bounded watch-time delta
GET    /api/curated-frames                  # List curated frames (q, actor, movieId, tag, limit, offset, cursor, skipTotal; returns nextCursor; total=-1 when skipped)
GET    /api/curated-frames/stats            # Curated frames total count
GET    /api/curated-frames/tags             # Curated frame tag facets
GET    /api/curated-frames/actors           # Curated frame actor facets
POST   /api/curated-frames                  # Create curated frame (legacy JSON imageBase64 or multipart metadata + image); near-duplicates are allowed and reviewed in the library UI
POST   /api/curated-frames/export           # Export 1–20 frames as JPG/WebP/PNG with embedded tags/schemaVersion/exportedAt/appName/appVersion or ZIP
GET    /api/curated-frames/{id}/image       # Get curated frame image
GET    /api/curated-frames/{id}/thumbnail   # Get curated frame thumbnail
GET    /api/curated-frames/{id}/motion      # Stream persisted GIF motion artifact when ready
PATCH  /api/curated-frames/{id}/tags        # Update frame tags
DELETE /api/curated-frames/{id}             # Delete curated frame
POST   /api/providers/ping                  # Ping a single provider
POST   /api/providers/ping-all              # Ping all providers
```

**Agent answer publication (2026-09-09):** Chat uses request-scoped `answerRefs` and read-only `submit_answer` to fill movie facts on the server. Raw reasoning is not sent; `answer_progress` reports preparation, checked content uses `text_delta`, and `message_done.answerEvidence` optionally stores version-1 per-record source snapshots in existing `events_json`. A 15-second SSE heartbeat is independent of each model call's two-minute deadline. Invalid movie drafts receive at most one correction and then `partial` / `answer_rejected`. `present_movies` requires a local read and ignores free-text reasons. No new HTTP endpoint or configuration field. Historical refs grant no authority; standalone Actions and source-data correctness have separate limits.


**Async Task Pattern:** Long-running operations (scan, movie scrape, actor scrape) return a task ID. Poll `GET /api/tasks/{taskId}` for progress. Frontend uses `useScanTaskTracker()` composable for this.

**PIN App Lock:** PIN lock is disabled by default. When enabled, all protected `/api/*` routes are guarded by backend middleware and return `423 AUTH_LOCKED` without a valid `curated_auth` HTTP-only cookie. PIN values are stored in SQLite only as Argon2id salted hashes; the non-secret PIN length is stored separately and returned as `pinLength` so `/lock` can render the correct number of keyboard-entry cells. Curated now uses one global PIN policy for local and LAN clients; the old `lanRequiresPin` status field remains fixed at `true` only for compatibility and is no longer writable or shown as a switch. Settings -> Security can turn PIN off through `PATCH /api/auth/settings` with `pinEnabled: false`, which clears the stored hash and revokes all sessions; a later enable must use `POST /api/auth/setup-pin`. LAN access does not prevent disabling PIN. Regular unlock sessions use `sessionTtlMinutes` as an idle-lock delay: protected API use and frontend activity refresh `/api/auth/status`, extending `sessionExpiresAt` instead of locking on a fixed countdown. Unlock can also use `{ "trustedForever": true }`, which leaves `sessionExpiresAt` empty and survives backend restart-lock cleanup until the current device is explicitly locked or the session is revoked. Trusted sessions have a separate random `public_id`, allowing list/revoke APIs and a Settings -> Security device/session manager without exposing the bearer token stored in the HTTP-only cookie; the UI marks the current device and confirms single/other-device revocation. `/api/health`, `/api/auth/status`, `/api/auth/setup-pin`, `/api/auth/unlock`, and `/api/auth/lock` remain public so the lock UI can render and recover; `POST /api/auth/change-pin` is protected and additionally verifies the current PIN. Invalid setup/unlock attempts are limited by source IP and hashed client key: after five consecutive failures the backend applies exponential backoff and returns `429 AUTH_RATE_LIMITED` with `Retry-After` plus `details.retryAfterSeconds`; successful setup/unlock clears the counters.

**Library directory watch (fsnotify):** When the main config allows it (`libraryWatchEnabled`, default on) and **`autoLibraryWatch`** is true (default, persisted in `library-config.cfg`), the backend watches library roots for new files and, after debounce, queues a scan with `trigger: fsnotify`. Turning **`autoLibraryWatch`** off stops the watch loop and ignores watch-driven enqueue; manual or interval full scans are unchanged. When **`autoActorProfileScrape`** is true, successful movie metadata scrapes also enqueue `scrape.actor` tasks for actors without a remote avatar URL or local avatar path. Automatic writes preserve existing profile fields. Background checks run on enable, about 20 seconds after startup and every 15 minutes thereafter. They skip pending actors and those attempted in the last 24 hours of the current Server session before selecting up to 50 actors.

**Homepage daily recommendations and feedback:** `GET /api/homepage/recommendations` returns the UTC-day snapshot used by the homepage hero and today's recommendations. Generation version `v8` persists both the compatibility `recommendationMovieIds` list and same-order `recommendations` items with truthful reason codes plus optional `feedbackEffects`; the renderer only localizes those codes and does not invent Web API explanations. In Web API mode SQLite stores the display snapshot, long-lived per-movie memory in `homepage_recommendation_states`, and explicit feedback in `homepage_recommendation_feedback` (migrations `0033`/`0034`). `not_interested` permanently excludes a movie until feedback removal, `snooze` excludes it for 1-365 days, and `less` reduces actor/studio/tag weight while retaining a 0.1 exploration floor. Actor feedback and diversity use the same canonical Unicode identity normalization as actor aliases. Feedback targets must belong to the active source movie, duplicate submissions are idempotent, expired snoozes are ignored/cleaned, and the active set is bounded to 500. Mock mode mirrors the behavior with isolated `localStorage` key `curated-homepage-recommendation-feedback-v1`. Creating/removing feedback leaves the current card visible for immediate undo; the next explicit generation applies it. `POST /api/homepage/recommendations/refresh` only regenerates and never creates negative feedback; optional `preserveHeroMovieIds` and `excludeRecommendationMovieIds` retain the current hero and avoid the current rail where inventory allows.

**Saved Views:** The library toolbar can save, apply, update, rename, reorder, and delete versioned reusable filters. Web API mode persists canonical definitions in SQLite table `library_saved_views` (migration `0032`); Mock mode uses isolated `localStorage` key `curated-library-saved-views-v1` and never clears `jav-library-movie-prefs`. Filter v1 includes library mode, search, exact tag/actor/studio (tag and actor may be comma-separated AND; studio may be comma-separated OR), tab, play state, exact local user rating, normalized resolution, and a relative added-within-days window. Applying a view rebuilds a canonical route from an empty query; `selected`, `from`, `browse`, `back`, `autoplay`, and `t` are navigation-only and are never persisted. Deleting a Saved View never deletes media, ratings, playback history, or tags.

**Actor canonical identities and audited merges:** Migrations `0035`/`0036` add `actors.normalized_name`, globally unique `actor_aliases`, and immutable `actor_merge_audits` whose ID/name snapshots do not pin live actor rows. Identity comparison uses Unicode NFKC, case folding, trim, and whitespace folding. Profile lookup, list search, exact library filtering, avatar/tag/link operations, scraping, and metadata ingestion resolve aliases to the canonical actor. `POST /api/library/actors/merge-preview` is read-only and returns an opaque token covering complete relevant state; `POST /api/library/actors/merge` requires `confirm:true`, rejects stale tokens and unresolved profile conflicts, and atomically preserves/deduplicates movie links, actor tags, ordered external links, profile/avatar state, recommendation feedback, aliases, and curated-frame actor JSON before deleting the source. A canonical target can later merge again without losing earlier audits. The actor detail UI searches actors/aliases, lets the user choose the retained identity, and previews concrete aliases, movie union and final profile values. Avatar URL/cache and provider/provider-specific ID pairs must each use one actor (enforced on the server); changing identity clears prior choices and stale responses. A committed merge with a failed movie refresh returns a client-only refresh warning, never a failed transaction. Old alias routes canonicalize; standalone rename, undo and a history screen remain pending. Mock mode mirrors alias/audit persistence with `curated-actor-merges-v1`.

**Personal Insights:** The lazy `/insights` route calls `GET /api/insights/overview` plus three parallel `GET /api/insights/breakdown` requests for `actor`, `studio`, and `tag`. Ranges are fixed to `30d`, `90d`, `365d`, and `all`, with explicit inclusive `from`/`to` local calendar days and an IANA timezone; Go embeds `time/tzdata` for packaged Windows builds. `watchedSeconds` and started movies come from bounded `playback_daily_watch_time` aggregation. Completed means a movie watched in the selected range whose **current** saved progress reaches 90%; rated/average use the **current** local user rating for started movies, not historical completion/rating event times. Empty denominators return JSON `null`. Breakdowns are capped at 25, use stable ordering and `full-per-entity` attribution, so totals across actors/tags may exceed 100%; canonical actor aliases do not create separate rows. Mock mode performs the same bounded aggregate inside the adapter from local watch-time/progress state and never exposes raw rows to the page. Range changes reject stale responses, and null rates render as `—`, not a misleading `0%`.

**Library path management:** HTTP health exposes request-local `canManageLibraryPaths` (no-store). Three-library root POST/PATCH/DELETE, movie reveal/rebind, and PATCH settings default import ids require direct loopback access; remote path writes return `403 LIBRARY_PATHS_READ_ONLY` (settings PATCH uses `SERVER_SETTINGS_READ_ONLY`). Mixed settings requests are rejected before mutations. Frontend checks the API and Desktop main-owned Server origin and shows remote/unknown paths read-only; uploads still use Server destinations.

**Server settings administration:** `PATCH /api/settings` (including default import ids) and PIN/session administration, connected clients, backups/health maintenance, comic cache cleanup, provider/proxy tests and AI administration require direct local access; remote requests return `403 SERVER_SETTINGS_READ_ONLY`. Remote GET settings removes AI key/Base URL and proxy URL/credentials and is no-store. UI hides these controls and inaccessible deep links, preserving client preferences, current-session unlock/lock, Desktop connections and ordinary business APIs. See `docs/guide.md` → Remote settings access.

**Local source categories (0081).** `/api/local-libraries` supports `category` on each source. Existing sources and new sources without a category default to `video`. PUT retains the existing category when omitted. `anime` and `series` share season and episode grouping. Migration 0082 supports per-directory `rootCategories` overrides keyed by absolute path. `GET /api/library-views` exposes the effective `mediaType`. Settings → Media Manager groups Storage Directories and Library Manager. The sidebar menu switches libraries and links to management.

**Library views (development branch, 0080).** Direct local clients use `GET/POST /api/library-views` and `PUT/DELETE /api/library-views/{id}` for reusable folder selections. The default All library is implicit. Movie lists and details expose `sourcePathIds` and books expose `sourcePathId`. Both local movie list routes accept `viewId` for paginated movies and series. See [API](API.md#library-views).

**Logical movie library (branch):** SQLite migration 0074 assigns movie roots and titles to `legacy-movies`. `GET /api/settings` movie paths, `POST /api/library/paths`, `PATCH /api/library/paths/{id}`, movie lists and details, and live `scan.library` metadata can return `libraryId`. Migration 0075 adds separate host-only indexes. Migration 0076 tracks unique same-volume moves. Migration 0077 stores per-library NFO grants and derived fields. Migrations 0078 and 0079 add sidecar grants and optional manual Wikidata lookups. `readNfo`, `readSidecars` and `allowWikidata` default to false. Omitting a grant on PUT revokes it and clears its derived fields. Under `/api/local-libraries`, use GET/POST on the collection, PUT/DELETE on `/{libraryId}`, POST `/{libraryId}/scan`, POST `/{libraryId}/relocate` for a preview and atomic confirmation of detached roots, GET `/{libraryId}/tasks/{taskId}`, GET `/movies` (all host-only libraries) or `/{libraryId}/movies` (one library), GET/PATCH `/{libraryId}/movies/{movieId}` and GET `/{libraryId}/movies/{movieId}/stream`. Under each movie path use GET `/poster`, `/subtitle`, `/subtitles` and `/sequence`, POST `/native-play` with explicit confirmation for the configured host player, POST `/relink` for preview and confirmation, and POST/DELETE `/wikidata` for explicit item lookup or unlinking. Scans stay offline. Both lists accept `q` for title or external IDs, `view=all|favorites|continue|series`, `limit` and `offset`. Series rows group exact titles in matching season folders under the same library root. All use direct-local management and existing authentication. The optional `no_scraper` Server build excludes specialist adapters and reports `specialistMetadataUnavailable` in settings. The `external_metadata` development build can load the trusted `cmd/curated-metadata` helper with an explicit path and SHA-256 at startup. This serves the compatibility library only. Independent opt-in Wikidata remains available. No new configuration key. Do not interpret an ID as authorization. Upgrade safety and implementation status are tracked in REQ-0068 and REQ-0069.

**Library storage presence:** `GET /api/library/paths/storage-status`, `POST /api/library/paths/storage-status/check`, and `POST /api/library/paths/{id}/storage-binding/rebind` report whether configured library roots are online, offline, mismatched to their previously bound volume, missing, permission denied, or unknown. Windows is the primary supported volume-identity implementation; macOS/Linux currently rely on the fallback path probe and are future adaptation targets. The frontend checks storage on Web API startup, surfaces abnormal paths through the new toast/notification center, blocks scan/import actions when `canRescan` or `canImport` is false, and exposes manual rebind in Settings → Media Manager → Storage Directories for deliberate disk replacement or path migration.

**Server version:** Health (HTTP and stdio) separates numeric `version` from UTC `buildStamp` and `channel`. Go embeds `backend/internal/version/server.json`; the release planner reads the same file. The 2026-09-26 snapshot was 1.5.8. Current numbers are in `docs/reference/component-versions.md`. About shows both version and timestamp. Explicit BuildStamp injection is compilation time; the existing Git-time fallback is commit time. Legacy installer version/update comparison remains separate.

**Desktop version bridge:** `window.javLibrary.getDesktopInfo()` returns local build metadata (development flag, distribution, platform, arch, actual `serverOrigin`, and the Desktop version from `scripts/release/versions/desktop.json`). The 2026-09-26 snapshot was 0.1.0. `checkDesktopUpdate()` performs local manifest checking. Both IPC handlers validate the current main window/frame/origin. No new HTTP endpoint. Development builds never request production updates. The About page hides Desktop in browsers. Standalone Server/Desktop packages and legacy migration are implemented; the checked-in Electron config can still be legacy with no update feed. Automatic Desktop installation is not the default. See `docs/reference/component-versions.md` and the guide.

**Curated Desktop client marker:** Electron injects `X-Curated-Client: desktop-electron`, `X-Curated-Client-Version`, `X-Curated-OS`, and `X-Curated-OS-Version` on requests to the backend origin. `backend/internal/clienttracker` uses that marker before User-Agent parsing, reports the browser name as `Curated Desktop`, includes the marker in its in-memory client key so the desktop shell is not merged with a normal Chrome tab on the same machine, and trusts the desktop OS headers to show Windows 11 instead of Chromium's legacy `Windows NT 10.0` token. For regular browsers, the backend also uses `Sec-CH-UA-Platform` and `Sec-CH-UA-Platform-Version` when present.

**App update checks/download/install:** HTTP responses include request-local `localUpdateAllowed` (no-store); direct loopback peer/Host/Origin with no proxy headers is required for download/install/cache-delete, otherwise 403 `APP_UPDATE_REMOTE_DISABLED`. Frontend also verifies the API target and Desktop main-owned Server origin; standalone Desktop or unknown/remote connections only expose independent Desktop downloads, with no Full fallback. Automatic client downloads obey the same gate. Reverse proxies must preserve external Host or forwarding information. `GET /api/app-update/status` returns the packaged-app update state used by Settings -> About & updates and the sidebar brand badge, while `POST /api/app-update/check` forces a refresh. The backend compares the current runtime `installerVersion` with the latest GitHub Release for `yepHiu/Curated`, returns `installerDownloadUrl` and `installerSha256` when the release includes a Windows `.exe` installer asset with a digest, caches the result in SQLite, reuses the process proxy settings for outbound requests, and uses `0.0.0` as the dev-runtime fallback when no packaged installer version was injected. Settings -> About & updates exposes persisted `autoDownloadUpdates`; when enabled, the startup background check may automatically download and SHA256-verify a newer installer, but it never auto-installs one. `POST /api/app-update/download` downloads to the backend update cache and verifies SHA256; `POST /api/app-update/install` launches the verified installer only after explicit user action. Current local packages are unsigned, so this flow relies on SHA256 integrity and keeps silent auto-install disabled by default.

**Backup maintenance controls:** The existing create/verify/preflight JSON routes remain available with absolute Server paths and a 64 KiB body limit. `GET /api/maintenance/backups/latest` selects the newest package in the configured backup directory/imports. `POST /api/maintenance/backups/inspect-file` accepts one multipart `file` up to 8 GiB, streams it to a unique private file, runs preflight and retains verified packages under the backup directory's `imports` subfolder. Invalid/failed uploads are removed. Both new routes require direct Server-local access and existing PIN/session middleware. UI file selection itself does not upload; the check action submits it, then displays the retained Server path. Recent created/inspected paths are remembered per Server origin in client storage; restore remains offline. See guide §3.

**Offline path migration:** `path-migrate-plan` and `path-migrate-apply` are CLI-only maintenance actions. They map absolute Windows/UNC/Unix prefixes without arbitrary text replacement and only touch `library_paths.path`, `movies.location`, `scan_items.path`, `media_assets.local_path`, `actors.avatar_local_path`, `library_path_storage_bindings.root_path`, and `app_update_status.downloaded_file_path`. Plan is database-read-only and returns structured affected counts, samples, target status, conflicts, errors, warnings, and `canApply`. Apply requires `-confirm-path-migration` plus a new `-backup-path`, creates and verifies that backup first, then re-plans and commits path changes, binding deletion, integrity checks, and `path_migration_audits` atomically.

**Library Health and repair:** `POST /api/library/health/scan` is read-only and reports stable category counts/findings for SQLite quick/foreign-key checks, storage roots, source files, registered assets, duplicates, metadata attempts, orphan user state, and first-level `.curated-import` residue. Offline or mismatched roots produce one root finding and skip per-file checks. `POST /api/library/health/repairs` accepts only freshly revalidated `metadata_missing` / `metadata_failed` findings, requires `confirm:true`, is bounded to 100 backend items / 25 Settings items, persists the parent run and every child `scrape.movie` result, and marks restart interruptions explicitly. `POST /api/library/health/actions` similarly revalidates exact findings before whitelisted orphan-state deletion or strict non-symlink `upload_<16hex>` staging cleanup; both paths write audit evidence and never target final movie files. Settings -> Maintenance exposes scan/export, confirmation dialogs, task progress, and per-item results in Web API mode; Mock mode stays disabled. The health workspace and non-default locale payloads are dynamically loaded so the verified production bundle remains below hard budgets.

## Architecture Boundaries

**Implemented (Current State):**
- Go HTTP backend with SQLite database
- File scanning, metadata scraping, task system
- REST API at `/api`
- Frontend connects via HTTP when `VITE_USE_WEB_API=true`; backend defaults are loopback-only (`127.0.0.1:8080` dev, `127.0.0.1:8081` release). Settings → Network & devices can persist `lanEnabled: true` without a PIN; the next full restart binds `0.0.0.0` on the same port. A non-loopback main-config `httpAddr` also requires `lanEnabled: true`.
- Electron shell MVP under `electron/`: for the default local legacy connection starts or reuses the Go HTTP backend, waits for `/api/health`, starts or reuses Vite at `http://127.0.0.1:5173` in development, loads the Web UI in BrowserWindow with the Curated app icon and a versioned renderer query, keeps the app running in the tray when the window is closed, and exposes `window.javLibrary.pickDirectory()` through preload for native directory selection and read-only `windowChrome` for platform window styling. Packaged releases install `Curated.exe` as the Electron shell, package Electron app files under `resources/app/electron-dist`, place the Go backend at `resources/app/curated.exe`, load the backend-hosted static UI on `http://127.0.0.1:8081`, serve entry HTML with `no-store`, and remove managed old `frontend-dist` trees before installer upgrades.
- Library storage presence checks for configured roots are implemented Windows-first, with macOS/Linux kept as fallback/future adaptation targets
- Playback uses HTML5 `<video>` with HTTP Range streaming
- Trash/restore functionality (soft delete with `trashedAt` timestamp)

**Not Yet Implemented (Documented as Targets):**
- Deep Electron preload/main process IPC for business APIs or broad native desktop bridges
- mpv player integration with named pipes
- Desktop file system bridge
- WebHID / node-hid controller depth features such as touchpad gestures, adaptive triggers, LED control, and Electron main-process controller integration

**Design Principle:** Frontend code should not assume Electron, mpv, PotPlayer, or any native-player executable exists. All business logic goes through composables plus the service layer (`useLibraryService()`, service contracts, and adapter-owned `src/api`) to allow swapping transport (HTTP now, IPC later). Shared state defaults to composables and services; Pinia can be evaluated later from a small, bounded service/new feature when it reduces complexity, rather than as a broad upfront migration.

## Key Documentation

Reference these docs in `docs/` for detailed specifications:

- `API.md` - Public HTTP API reference; update this when public API behavior changes
- `docs/guide.md` - Detailed handbook and documentation index; keep operational long-form content here instead of the root README

- `docs/product/2026-03-20-jav-libary.md` - Complete product design document (domain models, UI design, task system)
- `docs/reference/2026-03-21-backend-go-standards.md` - Go coding standards and directory structure
- `docs/reference/2026-03-21-backend-contract-constraints.md` - API contract design (commands, events, DTOs, error codes)
- `docs/reference/2026-03-24-frontend-ui-spec.md` - Frontend UI design tokens and component specifications
- `docs/reference/2026-03-20-project-memory.md` - Current implementation facts and architectural decisions
- `docs/film-scanner/CLAUDE.md` - Reference implementation for metadata scraping (if present)

Additional guidance in `.cursor/rules/`:
- `architecture-boundaries.mdc` - Current vs target architecture
- `backend-task-patterns.mdc` - Background task design
- `jav-library-frontend-patterns.mdc` - Frontend patterns
- `project-facts.mdc` - Detailed project implementation facts

## Testing

### Frontend Tests

- Uses Vitest with jsdom environment
- Test files: `*.test.ts` in `src/`
- Vue components tested with `@vue/test-utils`

### Backend Tests

- Uses standard Go testing
- Repository tests use in-memory SQLite
- Test files: `*_test.go` alongside source files

## Important Conventions

### Video ID (番号) Parsing

Video IDs are extracted from filenames using patterns like:
- `ABC-123`, `ABC_123` → `ABC-123`
- `abc123` → `ABC-123`
- Supports special prefixes: `FC2`, `heyzo`, `tokyo-hot`, `1pondo`, `caribbeancom`

### Error Codes

Backend uses stable error codes (see `backend/internal/contracts/contracts.go`):
- `COMMON_*` - General errors
- `LIBRARY_*` - Library operations
- `SCAN_*` - Scanning errors
- `SCRAPER_*` - Metadata scraping errors
- `PLAYER_*` - Player control errors
- `SETTINGS_*` - Configuration errors
- `CURATED_*` - Curated frames errors
- `PROVIDER_*` - Provider health check errors

### Database Migrations

Migrations are in `backend/internal/storage/migrations/` and run automatically on startup.

Migration `0029_movie_import_upload_sessions.sql` persists resumable movie-import sessions, ordered files, synchronized chunk-range ledgers, per-file commit markers, expiry/diagnostics, and cleanup audits. `movie_import_upload_repository.go` owns transactional counters and state transitions; `movie_import_upload_runtime.go` restores `uploading` / `committing` sessions and original task IDs on startup, reconciles interrupted commits, and runs the scoped upload janitor. Chunk bytes are `Sync`/`Close`d before SQLite records the range, and startup derives counters from chunk rows rather than preallocated file size.

Upload DTOs expose optional `expiresAt`, `recoveryStatus`, `recoveryError`, and per-file `state`. `recoveryStatus` is `ready`, `unavailable`, or `unrecoverable`; offline target storage is retained for later reconciliation. The 24-hour sliding TTL and 15-minute janitor are safety bounded: cleanup is audited, only strict old `.curated-import/upload_<16 lowercase hex>` or registered terminal/expired staging is eligible, symlinks/out-of-scope paths are skipped, and final destination files are never deleted. Stable errors include `IMPORT_UPLOAD_PERSIST_FAILED`, `IMPORT_UPLOAD_UNRECOVERABLE`, and `IMPORT_UPLOAD_EXPIRED`.

### Backend Task System

All long-running operations (scan, scrape, asset download, movie import) are modeled as background tasks:

- **Task lifecycle:** `pending` → `running` → `completed` | `partial_failed` | `failed` | `cancelled`
- **Task types:** `scan.library`, `scrape.movie`, `scrape.actor`, `import.movies`
- **SSE events:** `GET /api/events` streams non-blocking `task.updated` snapshots; frontend task tracking and library-watch toasts consume it in Web API mode
- **Polling fallback:** Frontend still polls `GET /api/tasks/{taskId}` for progress updates when SSE is unavailable
- **Recent tasks:** `GET /api/tasks/recent` returns recently completed tasks for UI toast notifications
- **Idempotency:** Tasks are designed to be safely retryable without duplicates

### Playback Progress Sync

Playback progress has dual storage depending on mode:

- **Web API mode (`VITE_USE_WEB_API=true`):** Synced to backend SQLite via `GET/PUT/DELETE /api/playback/progress`
- **Mock mode:** Stored in browser `localStorage` (key: `jav-library-playback-progress-v1`)

Daily watch-time uses a separate aggregate path:

- **Web API mode (`VITE_USE_WEB_API=true`):** Player reports bounded wall-clock deltas to `POST /api/playback/watch-time/daily`; Settings reads `GET /api/playback/watch-time/daily?days=91`
- **Mock mode:** Stored in browser `localStorage` (key: `curated-playback-watch-time-daily-v1`)
- The Settings overview renders watch-time summary metrics for a fixed 91-day window; heatmap visualization is not shown.
- The separate lazy `/insights` page provides 30/90/365/all-time overview plus actor/studio/tag breakdowns through the `LibraryService` boundary; it does not replace the fixed Settings operational summary.
- Settings -> Overview also renders connected clients directly below the watch-time summary. Web API mode polls `GET /api/connected-clients` while Overview is active; Mock mode returns representative local/LAN examples. The backend tracker is process-lifetime in memory, deduplicates by IP + User-Agent, caps at 50 recent clients, and does not collect MAC addresses.

### Playback Descriptor Seam

Player startup should consume `GET /api/library/movies/{id}/playback` instead of assuming playback is only a raw `/stream` URL.

- Current behavior: backend returns a direct-play descriptor pointing at `/api/library/movies/{id}/stream`
- Descriptor also carries resume position, filename, mime type, and future track/session fields
- Descriptor now also carries structured playback diagnostics: `sessionKind`, `reasonCode`, `reasonMessage`, `sourceContainer`, `sourceVideoCodec`, `sourceAudioCodec`
- Purpose: preserve current browser playback while creating the expansion seam for remux/transcode/native playback later
- Browser playback may now move onto a backend-managed HLS session when stream push is enabled
- HLS startup is remux-first when the source is already HLS-friendly, with fallback to hardware/software transcode profiles. Remux returns after the first fMP4 fragment; transcode waits for about four media segments (or up to 12s). HLS muxer uses `independent_segments+temp_file`. Transcode uses realtime encoder presets (libx264 CRF 22) without a fixed `-readrate`, and follows the client with ffmpeg stdin pause/resume instead of GPU decode+encode together.
- AppShell now hosts one active PlayerPage across routes while native Picture-in-Picture is open, with localized errors, readiness checks and serialized entry/exit. The existing sidebar playback entry merges PiP status/progress and return/pause/stop controls, including collapsed mode; controls reuse the instance; lock, new movie or renderer teardown releases media. No new HTTP endpoints or Electron IPC. Background playlist end keeps the current browsing route. See docs/plan/2026-10-01-picture-in-picture-audit-and-optimization.md.
- The frontend keeps HLS playback inside that player instance and loads the npm-bundled official `hls.js/light` build on demand when the browser lacks native HLS support; Curated's current single-rendition local stream does not require the full build's subtitle, EME/DRM, alternate-audio, or CMCD controllers, and packaged desktop builds no longer rely on a CDN HLS script
- The backend now keeps a bounded in-memory archive for recent playback sessions so `GET /api/playback/sessions/recent` and `GET /api/playback/sessions/{id}` can diagnose recently stopped or expired HLS sessions
- The current player page prefers browser-side local-player handoff for external playback. With the PotPlayer preset, the frontend uses a browser protocol template (default `potplayer:{url}`) instead of depending on backend process launch.
- `POST /api/library/movies/{id}/native-play` still exists as a legacy/native-shell hook, but it is no longer the default path for the player page button

### Movie Comments

User comments/notes per movie:

- **Web API mode:** Stored in backend via `GET/PUT /api/library/movies/{id}/comment` (table `library_movie_comments`)
- **Mock mode:** Stored in `localStorage` (key: `jav-library-movie-comment-v1`)

### Comic and photo comments

The same notes card (Chinese title 我的评论) also appears on comic and photo detail pages. Reads and writes stay on the independent comic/photo services; Agent can polish and preview-write these notes when the matching directory is configured.

- **Web API mode:** `GET/PUT /api/library/comics/books/{id}/comment` (`comic_book_comments`) and `GET/PUT /api/library/photos/books/{id}/comment` (`photo_book_comments`)
- **Mock mode:** `curated-mock-comic-comments-v1` and `curated-mock-photo-comments-v1`

### Comic and photo ratings

Movie, comic, and photo detail pages place the rating card below tags in the info column at 250px. There is no site score on books, only a local 0–5 half-star rating.

- **Web API mode:** Comics reuse `PATCH /api/library/comics/{id}`; photos use `PATCH /api/library/photos/{id}` (`comic_books.user_rating` / `photo_books.user_rating`)
- **Mock mode:** Comic prefs stay in `curated-comic-prefs-v1`; photo ratings use `curated-mock-photo-ratings-v1`

### Comic and photo display titles

Media info on comic and photo detail pages can edit the display title. List/detail `title` prefers `user_title` over the scanned filename title. Scan updates the source `title` and does not clear the overlay (migration `0050`). Empty titles are rejected; the limit is 500 Unicode scalars.

- **Web API mode:** Comics keep `PATCH /api/library/comics/{id}` `title`; photos add the same field on `PATCH /api/library/photos/{id}`
- **Mock mode:** Comic titles stay in `curated-comic-prefs-v1`; photo titles use `curated-mock-photo-titles-v1`
- Agent `translate_title` accepts `movieId` XOR `comicId` XOR `photoId`; confirmation writes `update_comic_title` / `update_photo_title`

### Curated Frames

Frame extraction and management:

- **Web API mode:** paginated `GET /api/curated-frames`, `GET /api/curated-frames/stats`, `GET /api/curated-frames/tags`, `GET /api/curated-frames/actors`, `POST/GET/PATCH/DELETE /api/curated-frames`, with `GET /api/curated-frames/{id}/image` and `GET /api/curated-frames/{id}/thumbnail`
- **Export:** `POST /api/curated-frames/export` supports JPG (EXIF `UserComment`), WebP (EXIF metadata), or PNG (iTXt metadata) formats and embeds `tags`, `schemaVersion`, `exportedAt`, `appName`, and `appVersion`
- **Mock mode:** Stored in IndexedDB

### Trash/Restore

Movies support soft-delete (trash) workflow:

- **Delete:** Moves movie to trash (sets `trashedAt` timestamp); can be restored
- **Permanent delete:** Only allowed for movies already in trash
- **Restore:** Removes `trashedAt` timestamp, movie returns to library
- **Trash view:** Access via `mode=trash` query parameter on library endpoint

## Frontend Patterns

### Service Layer Usage

All data access and mutations go through the service layer:

```typescript
// Use the library service composable
const service = useLibraryService()
const movies = await service.getMovies({ limit: 50 })
```

Do not bypass the service layer for library actions. Views/components should not import concrete Web/Mock adapters directly; add a service-contract method when UI needs a new business capability.

### State Management

Use Vue composables and service-layer refs/computed values as the default shared-state model. Pinia or another store may be introduced incrementally for a small, bounded service or new feature when it removes real complexity; avoid starting with an app-wide migration or duplicate global store.

### Toast Notifications

Use the global toast system:

```typescript
import { pushAppToast } from '@/composables/use-app-toast'

pushAppToast('success', 'Operation completed')
pushAppToast('error', 'Something went wrong', { duration: 5000 })
```

### Player Route Navigation

The player page supports navigation context:
- `?t=123` - Start at specific timestamp (seconds)
- `?from=history` - Return to history page instead of detail page
- Build player route with helper: `buildPlayerRouteFromBrowse(movieId, options)`

### shadcn-vue Components

- Use `@/components/ui/input` `Input` component for form text fields (with explicit import)
- Follow dark mode contrast guidelines for form controls on dark surfaces
- Use existing theme tokens; avoid raw color values

### Actor Profile Card

When viewing library with `actor=` query param and `VITE_USE_WEB_API=true`, the `LibraryPage` displays an `ActorProfileCard` at the top showing actor info from `GET /api/library/actors/profile` with scrape capability via `POST /api/library/actors/scrape`.

## Development Notes

- The frontend Vite dev server proxies `/api` to `http://127.0.0.1:8080` (backend)
- Backend supports three modes: `http` (default), `stdio`, `both`
- Dev builds now expose backend name `curated-dev`; release builds keep `curated`
- Dev backend binary naming is an explicit constraint: `pnpm backend:build:dev` writes `curated-dev.exe` on Windows and `curated-dev` elsewhere. Reserve `curated.exe` for release/package builds only
- Current state: Frontend uses web adapter when `VITE_USE_WEB_API=true` (default in `.env`), mock adapter otherwise
- Settings -> About & updates now includes packaged-app update status, a manual update-check action, in-app latest `.exe` installer download with SHA256 verification, explicit installer launch when ready, and a release-page fallback link; Settings -> About & updates also provides persisted `autoDownloadUpdates` for opt-in startup background download-and-verify behavior; when an update is available, the sidebar shows a lightweight `New` badge (expanded) or dot (compact) that links to `Settings -> About & updates`, while the `Curated` brand text/icon links to the home page
- In development only, `src/layouts/AppShell.vue` mounts `DevDebugTools.vue`. The bottom-right DEBUG entry opens the shared dialog, whose Performance tab aggregates frontend runtime sampling, request stats from `src/api/http-client.ts`, backend health, and `GET /api/dev/performance`. The bottom performance bar and its restore entry have been removed.
- Auto-scan loop runs in background when backend starts
- Library organization (`organizeLibrary`), directory-watch-driven auto scan (`autoLibraryWatch`), missing actor avatar scraping after movie scrapes plus a bounded library sweep (`autoActorProfileScrape`), background installer auto-download (`autoDownloadUpdates`), default movie import target (`defaultImportLibraryPathId`), remembered backup directory (`backupDirectory`), Windows login autostart (`launchAtLogin`), LAN HTTP exposure (`lanEnabled`, default `false`, Settings → Network & devices, PIN optional, full quit to rebind), curated-frame export format (`curatedFrameExportFormat`, default `jpg`), and default curated-frame export style (`curatedFrameExportMode`, default `raw`, `raw` or `watermarked`) can be updated via `PATCH /api/settings` (persisted in `config/library-config.cfg`)
- Async tasks (scan, scrape): use `useScanTaskTracker()` composable to poll task status
- Task / provider diagnostics now carry machine-readable failure categories (`errorCategory`) for mainland-network troubleshooting
- i18n locale files are in `src/locales/` (en.json, ja.json, zh-CN.json)

<a id="comic-and-photo-library-beta"></a>

## Comic and photo directories

`GET /api/settings` returns `comicLibraryPaths` and `photoLibraryPaths`. For older clients, `comicLibraryEnabled` and `photoLibraryEnabled` indicate whether the corresponding directory list is nonempty. Server settings files and PATCH requests can still contain those keys, but their values are ignored. `PATCH /api/settings` persists `autoComicLibraryWatch`, `autoPhotoLibraryWatch`, `comicReader`, `photoViewer`, `comicCache`, `photoCache` and default import path IDs. Scans require configured paths. Imports require a default target. PIN and local path-management restrictions still apply.

| Method | Route | Behavior |
| --- | --- | --- |
| GET / POST | `/api/library/comics/paths`, `/api/library/photos/paths` | List roots; add only on Server computer |
| PATCH / DELETE | `/api/library/comics/paths/{id}`, `/api/library/photos/paths/{id}` | Update or remove a root on Server computer only |
| POST | `/api/library/comics/scans`, `/api/library/photos/scans` | Queue ZIP/CBZ scan; optional `paths` restricts to configured roots |
| POST | `/api/import/comics` | Copy uploaded archives to default comic root; preserve source and reject overwrite |
| POST | `/api/import/photos` | Upload ZIP/CBZ to default photo root; preserve source; no overwrite; queue photo scan |
| GET | `/api/library/comics`, `/api/library/photos` | List books |
| GET | `/api/library/comics/{id}`, `/api/library/photos/{id}` | Book detail |
| PATCH / DELETE | `/api/library/photos/{id}` | Photo display title (`title`), favorite (`favorite`), local rating (`ratingSet` / `ratingClear` / `rating` 0–5), or index deletion that preserves the source archive |
| PATCH | `/api/library/photos/books/{id}/tags` | Replace photo tags with `{ tags: string[] }`; returns updated detail |
| GET / PUT | `/api/library/comics/books/{id}/comment`, `/api/library/photos/books/{id}/comment` | Per-book personal notes (`{ body, updatedAt }`); empty body when none saved; 10000 Unicode scalars |
| PATCH / DELETE | `/api/library/comics/{id}` | Comic metadata update / delete; `title` writes the display overlay |
| POST | `/api/library/comics/books/{id}/reveal` | Reveal source archive locally |
| GET | `/api/library/comics/books/{id}/pages`, `/api/library/photos/books/{id}/pages` | Ordered page metadata |
| GET | `/api/library/{comics|photos}/books/{id}/pages/{index}/image` | Page image |
| GET | `/api/library/{comics|photos}/books/{id}/pages/{index}/thumbnail` | Thumbnail; photos return a JPEG with longest side <=420px and private ETag revalidation |
| GET / PUT / DELETE | `/api/library/comics/books/{id}/progress` | Comic reading progress |
| GET / PUT | `/api/library/comics/books/{id}/preferences` | Comic reading preferences |
| GET | `/api/library/images/cache/status` | Local Server only. Return `disk` and `memory`, each with `maxBytes`, `usedBytes` and `entryCount` |
| POST | `/api/library/images/cache/cleanup` | Local Server only. Clear comic disk thumbnails and photo memory previews, then return the same status shape. Original files and reading progress are preserved |
| GET | `/api/library/comics/cache/status` | Independent comic cache usage |
| POST | `/api/library/comics/cache/cleanup` | Delete derived comic cache only |

Settings → Media Manager → Storage Directories shows one Image media card when any comic or photo directory exists. Each change to automatic scanning or reader defaults sends one `PATCH /api/settings` with both watch flags or both complete reader objects. An edit preserves differences in unrelated fields. Turning off automatic watching leaves manual scans and browsing available.

`comicCache.maxBytes` limits disk thumbnails. Photo previews use a separate 32 MiB memory cache. `photoCache.maxBytes` remains reserved. The default photo import target is used by the Add media photo tab. Photo per-book progress and preferences APIs are not implemented.

### Agent domain boundary

Agent context continuity (2026-09-21): `POST /api/ai/chat` additionally emits `context_status` with `context.phase=compacting|ready|limited`, under one `message_start` and monotonic sequence. Migration 0052 stores independent session checkpoints; original messages stay intact, session deletion cascades to checkpoints. Recent history is combined with incrementally summarized older goals; same-session chat requests are serialized. Settings GET/PATCH persists aiProvider.contextWindow (default 65536 tokens, integers 32768–2097152); model presets fill capacity only. Each chat snapshots this setting. Working context reserves min(32768, W/4) output and W/20 safety, then compacts at 80% of the remaining input budget, conservatively charging JSON bytes rather than measured tokens; explicit provider context overflow has one recovery retry. Irreducible input returns `context_input_too_large` and can continue in the same session. `agent-system-v7` treats summaries as untrusted history without granting fact references or write authority. No new endpoint; contextWindow is the new library-config field. Chat and summary requests send the output reserve as max_tokens; standalone Actions and connectivity probes keep their existing policy. See `docs/plan/2026-09-21-agent-context-continuity.md` for limits and deferred run recovery.

When a comic or photo directory is configured, Agent can search, present, polish notes, and translate display titles for that library. Page context is collected on the six book routes, `@` mentions include loaded books, `get_task_status` can read the matching scan/import/cache tasks, and chat cards use `present_comics` / `present_photos` plus SSE `book_cards`. Insights, Saved Views, provider/source-page tools, curated frames, summary translation, and ratings remain movie-only. For missing directories, Agent tools return `COMIC_LIBRARY_DISABLED` / `PHOTO_LIBRARY_DISABLED`. See `docs/plan/2026-09-12-comic-photo-agent.md` and `docs/plan/2026-09-14-comic-photo-title-edit.md`.

### Photo archive upload (2026-09-11)

`POST /api/import/photos` accepts multipart `files` (ZIP/CBZ) and optional `totalBytes`; uses the configured `defaultPhotoImportLibraryPathId`, returns HTTP 202 with an `import.photos` TaskDTO after copying, and reports `completedFiles`, `failedFiles`, `errorItems`, and `scanTaskId` when scanning starts. A 202 response can contain `failed` or `partial_failed`; callers must inspect status. Missing target returns `PHOTO_IMPORT_TARGET_MISSING` and conflicts report `PHOTO_IMPORT_CONFLICT`. Files are copied within the configured photo root and existing archives are never overwritten. Agent tools do not expose a dedicated photo-import write action; `get_task_status` can read `import.photos` when a photo directory is configured.

### Book page previews (2026-09-11)

Photo `/thumbnail` now derives a <=420px JPEG instead of returning the original image. The independent process LRU holds at most 32 MiB of thumbnails; source archive size/mtime invalidate entries, and a matching `If-None-Match` returns 304 after access checks. Generation is serialized, with 32 MiB source-byte and 24M source-pixel bounds. Invalid/oversized preview sources return 422 `PHOTO_ARCHIVE_READ_FAILED`; `/image` still serves original bytes. No new API or persistent photo cache table writes are introduced. `photoCache.maxBytes` continues to reserve a future disk-cache policy.

The frontend preview grid replaces batches instead of accumulating an entire book: two adaptive rows, 4–20 tiles, viewport-based image loading and numbered batch pagination with ellipses. Exact image-page input/locate controls are removed; clicking a thumbnail opens that image. Photo edit/delete/reveal controls are hidden because those operations have no implemented service endpoints.

## Wishlist HTTP API (2026-09-22)

- `POST /api/integrations/wishlist/items`: no token; requires browserPluginEnabled=true; strict `{ "code": "SSIS-001", "sourceUrl": "https://javdb.com/v/example" }` (`sourceUrl` optional, HTTP(S), no credentials, max 4096 bytes); 201 created / 200 existing or in_library. No metadata, image URLs, site cookies or file paths in plugin payload.
- `GET /api/wishlist/items`: status=pending|in_library|completed|all, q, cursor, limit (1–60); returns items/total/pendingCount/nextCursor.
- `POST /api/integrations/wishlist/status`: no token, requires browserPluginEnabled; strict `{codes: string[]}` with 1–100 entries; returns `{statusMap: {[requestedCode]: {added: boolean}}}` with `Cache-Control: no-store`. Uses wishlist identity aliases; all retained states count as added, deleted items do not. Exposes no metadata, note, source URL or item ID; only these two integration POST routes bypass application PIN/extension-Origin checks.
- `GET/PATCH/DELETE /api/wishlist/items/{id}`: independent details including sourceUrl; version-checked note/code/completed patch; removal does not delete movies.
- `GET /api/wishlist/items/{id}/playback`: on-demand fixed-site availability check (Jable and MISSAV), returning available/missing/blocked/unknown. Blocked responses (403/429/Cloudflare challenge) include the fixed detail URL for manual verification without claiming availability; protected application session.
- `POST /api/wishlist/items/{id}/refresh`: enqueue/merge enrichment, 202.
- `PUT /api/wishlist/items/{id}/library-links`: `{movieId, excluded}` manual confirmation/exclusion; protected application session.
- `GET /api/wishlist/items/{id}/assets/{assetId}?thumbnail=1`: current local image, protected application route.
- `GET/PATCH /api/settings`: `browserPluginEnabled` defaults to false, persists to library-config.cfg and applies immediately. Disabled wishlist intake and identified browser-plugin API requests return `403 BROWSER_PLUGIN_DISABLED`. Token management endpoints have been removed; ordinary API PIN/Origin rules still apply.

Migration 0055 preserves the original source URL separately from scraped metadata; duplicate intake only backfills missing URLs. Details show a site-name link after the metadata provider. Migrations 0053/0054 and `internal/app/wishlist*.go` implement durable enrichment and import reuse. Images persist beside SQLite at assets/wishlist and are included in format-v2 backup. Web routes are `/wishlist` and `/wishlist/:id`; Mock uses separate localStorage. See docs/guide.md#Wishlist and docs/plan/2026-09-22-wishlist.md for setup, verification and live-site acceptance limitations.


### Desktop connection IPC (2026-09-26)

`window.javLibrary.getServerConnections()` returns a read-only names/addresses/current-origin snapshot to the current trusted renderer. `openServerConnections(savedId?)` opens the bundled, offline-capable manager, optionally requesting an existing saved target through native switch confirmation. `addServer({name,url})` permits only the current trusted main-window main frame to add a new record, rejecting supplied IDs and duplicate origins. Settings → Network & devices uses an in-page Dialog to add a server, then refreshes the list without switching; management remains in the bundled window. The separate `curated:connections` IPC supports list/save/remove/connect only from the exact local manager window main frame. `electron/server-connections.ts` persists named HTTP/HTTPS origins and last success in userData/servers.json, validates health identity and partitions cookies/storage by origin including port. No HTTP endpoint or library-config field was added. Target loading is completed before replacing the current renderer; failed remote connection never starts a local Server. The default local legacy target retains owned backend/Vite lifecycle. See guide: Desktop server connections.


Server 1.7.0 adds public `GET /api/server-info` (product, persistent UUID, version, protocolVersion/desktopBridgeVersion 1) and discovery-gated `GET /discovery/description.xml`. `PATCH /api/settings` accepts local-only `discoveryEnabled`; restart to apply. Desktop connection/device preferences are local IPC, not Server settings. See guide “Desktop discovery and upgrade”.

## Full 1.7.2 compatibility

No API endpoints changed. Windows Full embeds `cmd/curated-migrate` for backup-first internal legacy uninstall and split installation; `internal/installmigration` owns the journal/backup and `internal/launchprofile` preserves external custom data/config on normal Server startup. Full/Server source versions are 1.7.2, Desktop remains 0.2.0. Same-user registered legacy layouts only; running apps and unsafe/ambiguous paths stop preflight. Windows real installer gates include pinned 1.4.13/1.5.8 baselines and remain pending until CD runs. See guide migration section; published 1.7.1 remains manual.

## Windows installer localization and shutdown — 2026-09-27

Source targets Full/Server **1.7.3**, Desktop **0.2.1**. Windows setup has Simplified Chinese and English language selection, localized migration/upgrade prompts, and Full passes its selected language to component installers. A repository-vendored Inno translation avoids build-host language dependencies. The embedded `curated-migrate -action stop` helper uses exact installation executable paths, PID creation times, same-user SID/session checks and non-forced Restart Manager shutdown; it waits for exit before component file replacement. Full uses the same shutdown step before the existing verified backup and legacy uninstall. Split components retain their AppId and upgrade in place; library data is preserved. Refused/uninspectable shutdown stops the upgrade. Desktop launcher now handles session shutdown; Server ignores cancelled shutdown. No new HTTP API or library-config fields. Local Inno compile checks, real Windows process fixtures, Go tests/vet and Electron tests/build passed; real historical-package/UAC acceptance remains in CD. Published packages are immutable; changed component installers require new versions rather than reusing 1.7.2/0.2.0. See guide “Migrating an old all-in-one installation”. This supersedes the earlier manual-exit requirement for the new source only.

## Latest policy — 2026-09-27 (supersedes legacy pinning)

GitHub Latest now selects the highest public stable Full SemVer; standalone Server/Desktop keep independent component manifests. Component preflight no longer depends on a legacy Latest. Component, legacy and recovery publication share `release_lib/latest_release.py`: list all pages, ignore drafts/prereleases and single-component tags, validate the matching nonempty installer, then set/verify Latest without changing public assets or visibility. No Full means highest legacy fallback. Manual `Release - Reconcile Latest` shares the publication lock. Old installed all-in-one binaries cannot be remotely patched: verified v1.5.8 rejects Full tags and requires a one-time manual Full migration. Full 1.7.3 has passed Windows/Mac CD and is published. No new runtime/API/config changes. See guide §8 and docs/plan/2026-09-27-latest-release-channel-separation.md.

## MCP access

`POST /api/mcp` and `DELETE /api/mcp` accept bearer-authenticated loopback and direct LAN clients when LAN access is enabled and listening. `GET /api/ai/mcp/settings` returns `lanEndpointUrl` for a direct LAN connection. MCP allows snapshot-backed writes by default when enabled. Setting `writeEnabled` to `false` immediately makes existing and new clients read-only. Token issuance, rotation and snapshot rollback require local management. See [API](API.md) and [LAN setup](docs/guide.md#mcp-over-lan).

## AI user-tag organization and topics (2026-10-01)

All endpoints use the existing authenticated/unlocked API boundary. No endpoint below permits NFO writes. The UI exposes all-library, single-movie (context/More menu) and selected-batch scope using the same POST endpoint; selected remains 1–600 and only one job can be active. Existing user labels and topic aliases are reused, with paged semantic reconciliation and no cumulative 160-topic cap. Sidebar progress and compact latest-50 history use the existing GET endpoints; no new API/configuration/migration.

| Method | Endpoint | Behavior |
|---|---|---|
| GET | `/api/library/topics?limit=100&offset=0` | Paged topic array `{items}` |
| GET | `/api/library/topics/{topicId}` | Topic and active member count |
| PATCH | `/api/library/topics/{topicId}` | Either `{hidden: boolean}` or `{name: string, expectedName: string}`; user-only rename preserves IDs, rejects active jobs/conflicts, retains old name as alias and records audit |
| GET | `/api/library/movies?topicId=...` | User-topic membership plus existing filters |
| GET | `/api/homepage/topics` | At most three groups of six posters `{items}` |
| GET | `/api/ai/tag-organizations` | Latest 50 persistent jobs `{items}` |
| GET | `/api/ai/tag-organizations/issues?limit=25&offset=0` | Persistent live-movie problem queue `{items}`; read-only, no-store |
| GET | `/api/ai/tag-organizations/stats` | Active library `{total,organized,unorganized,outdated,needsAttention,unresolved}`; unresolved is included in organized; source-fingerprint freshness, no-store |
| POST | `/api/ai/tag-organizations` | `{scope:"all"|"selected"|"unorganized"|"outdated"|"issues",movieIds?:string[],requestId:string,locale?:"zh-CN"|"en"|"ja"}`; 202 job; selected 1–600 |
| GET | `/api/ai/tag-organizations/{jobId}` | Persistent progress/counters; frozen `locale` (default zh-CN), `vocabularyProcessed`, `vocabularyReady`; stage includes `vocabulary`, `classifying`, `applying`, `waiting_quota` |
| GET | `/api/ai/tag-organizations/{jobId}/items?limit=25&offset=0` | Paged result/evidence records `{items}` |
| DELETE | `/api/ai/tag-organizations/{jobId}` | 204; remove inactive history, preserving tags/coverage/issues; active AI_ORGANIZATION_ACTIVE, missing/deleted 404; migration 0065 tombstone |
| POST | `/api/ai/tag-organizations/{jobId}/cancel` | Stop and retain committed results |
| POST | `/api/ai/tag-organizations/{jobId}/retry` | Resume pending/failed/conflicting items |
| POST | `/api/ai/tag-organizations/{jobId}/undo` | `{restored,conflicts}`; later manual edits are preserved |

Unknown input fields/trailing JSON return 400; disabled/read-only AI returns 403; missing job/topic 404; unavailable operation/state returns 409; GET never mutates tasks. No automatic schedule/config fields are added. AI task writes use an internal job-bound gateway, shared write budget and audit; ordinary chat/MCP cannot invoke this apply capability. Invalid or unsupported evidence does not clear user tags.


## AI prompt TXT resources (2026-10-02)

**Mandatory convention confirmed by the user:** all future AI Agent prompt text must be maintained as independent TXT files under `backend/internal/agent/prompts/`, using the existing prompts-package loading/rendering entry points. Edit an existing TXT or add one for a new purpose; do not add inline instruction text to business code or create a separate Markdown/YAML prompt system. Dynamic data projection, message assembly, protocol fields and hard validation stay in code. Follow `.cursor/rules/backend-go-standards.mdc` for maintenance details.

Built-in model instructions now use 15 independent `backend/internal/agent/prompts/*.txt` files. `templates.go` embeds/parses them once with strict missing-variable checks; Go retains bounded context projection and output/write validation. Source values are rendered once and never interpreted as templates. `system.md` moved to `system.txt`; topic calls carry text and their existing audit version together. Existing prompt text, roles and versions are preserved. TXT edits require rebuilding/restarting Server, with no hot reload, new API, configuration key or migration. Task-level immutable prompt snapshots remain pending. See `docs/guide.md` → AI prompt TXT resources for the file map and editing/testing procedure.

### AI organization coverage and correction (2026-10-03)

`POST /api/ai/tag-organizations` runs selected tag, title and summary model steps through Server-managed OpenCode. The worker retains evidence checks, write authority, checkpoints and retries. Each batch or field gets a fresh native session. Translation and classification overlap up to two independent requests. Vocabulary pages run in order. Engine failure reports `AI_ORGANIZATION_ENGINE_UNAVAILABLE` in Task Center.

Migration 0062 persists per-movie successful/no-match analysis and backfills eligible history. Remaining scopes snapshot current source-aware status in the job transaction; empty scopes return 400 `AI_ORGANIZATION_NO_MOVIES`. Undo removes only the restored movie’s completion for that job, preserving newer analysis. New proposals normalize whitespace/duplicates and omit ambiguous aliases; invalid definitions/counts/reuse mappings get one correction then distinct `AI_ORGANIZATION_VOCABULARY_INVALID`, `AI_ORGANIZATION_VOCABULARY_LIMIT`, or `AI_ORGANIZATION_REUSE_INVALID`. Prompt versions: vocabulary v5, reuse v2. No new configuration keys. See guide → AI user tags and homepage topics.

### AI per-movie skip policy (2026-10-03)

Migration 0063 stores pending user decisions in movie_topic_issues; failed/conflict checkpoints and problem records commit atomically, success/no-match clears the queue in the same transaction. Issues take priority over older analysis and are excluded from default unorganized/outdated scopes. Vocabulary response errors shrink to single-movie scope before skipping; staged definitions cannot leak from rejected pages. Explicit task retry re-prepares pending vocabulary failures while preserving completed items. Global outages, permissions/settings and checkpoint failures remain task blockers. Completion summarizes skipped count; users inspect, individually retry, retry scope issues, or leave for later. No configuration changes.

## AI subtitles — 2026-10-16

All business calls use existing authentication/PIN rules. The write/test/reveal operations below require direct Server-local access; remote authenticated clients can read and download. `fileId` always belongs to the selected movie. Models: `configured-ai`, `qwen-flash`, `qwen-plus`.

| Method / path | Contract |
|---|---|
| `GET /api/subtitles/settings` | Redacted settings: enabled; apiKeyConfigured; translationModel; configuredModel; request-specific canManage. Never returns the key. |
| `PATCH /api/settings` | Optional subtitleProvider: enabled; apiKey; translationModel. Omit apiKey to retain it; explicit empty string clears it. Local only. |
| `POST /api/subtitles/provider/test` | Local; checks saved-key temporary upload authorization only. Does not upload audio or call ASR. |
| `GET /api/library/movies/{movieId}/subtitle-audio-tracks?fileId=…` | Audio-relative index; language/title/codec/channels. |
| `POST /api/library/movies/{movieId}/subtitle-jobs` | Local. Accepts requestId (8–128 chars), fileId, translationModel and audioTrack. Optional retranslateFromJobId seeds translation from a completed job's verified Japanese SRT for the same file revision, audio track and ASR model. Returns 202 with the durable job. |
| `GET /api/library/movies/{movieId}/subtitle-jobs` | Persisted jobs with audioTrack (also populated for legacy jobs), optional retranslateFromJobId and validated output metadata. |
| `GET /api/subtitle-jobs` | All persisted subtitle jobs for global sidebar tracking; authenticated read, no task creation. |
| `GET /api/subtitle-jobs/{jobId}` | State; stage; completed/total for that stage; error; timestamps; assets. |
| `POST /api/subtitle-jobs/{jobId}/{cancel or retry}` | Local; durable cancellation or retry from checkpoints. |
| `POST /api/subtitle-jobs/{jobId}/restart` | Local; requeues the same failed/blocked/cancelled job from preparing with the same ID/file/audio track and creation time. Clears progress/errors/expiry, freezes current subtitle defaults/prompt and uses a fresh checkpoint namespace. Existing outputs remain; expired checkpoints are allowed. Already active returns the same job unchanged; another active job for the file or a full queue returns 409. Superseded legacy failures cannot retry/restart. |
| `GET /api/library/movies/{movieId}/subtitles?fileId=…` | Latest usable completed generation for selected file. |
| `GET /api/subtitles/{assetId}/content` | UTF-8 subtitle/text body; optional download=1 attachment. Metadata-backed ID only; size/hash/source validated. |
| `POST /api/subtitles/{assetId}/reveal` | Local; system file browser for registered output, no path input. |

Job states: queued; running; completed; failed; partial_failed; blocked; cancelled. Stages: preparing; extracting; uploading; recognizing; translating; saving; done. Counts belong to the current stage, rather than an invented whole-job percentage. Closing a dialog does not cancel work. Subtitle jobs are not projected to the generic task-center SSE stream; clients poll persisted metadata (UI every two seconds).

Migration 0066 stores metadata in subtitle_jobs; cues/audio are temporary cache checkpoints. Final files are next to the video under sub/. See the handbook and implementation record for recovery/retention and validation limits.

2026-10-16: `POST /api/subtitles/provider/key` explicitly reveals the saved subtitle provider API key to a direct Server-local authenticated settings client only; response `{apiKey: string}` with `Cache-Control: no-store`. Ordinary settings GET remains redacted. Remote calls return 403.

2026-10-16: subtitleProvider settings add recognitionModel: qwen-audio-3.1-asr-flash-filetrans (default) or qwen3-asr-flash-filetrans. GET returns it; PATCH validates/persists it. Each new job freezes the selected recognitionModel in metadata; old jobs default to 3.1 on resume.


## Unified task center (2026-10-17)

Subtitle creation and task-center rows share `TaskDetailDialog` and `TaskDetailContent`. `SubtitleJobDialog` keeps file/audio/model setup and a per-file history index; submission switches the same dialog to shared details, while active jobs open directly there. Cancel/retry confirmations and result operations are owned by shared details. Returning to setup/history does not cancel execution. No new API or config is required.

| Method | Endpoint | Contract |
| --- | --- | --- |
| GET | `/api/task-center/summary` | Full persisted-source counts: total/running/queued/waiting/attention/history. |
| GET | `/api/task-center/tasks` | kind=all/subtitle/organize; state=all/active/attention/history; cursor; limit=1..100 (default 20). Returns items/nextCursor/summary. The UI replaces pages with previous/next navigation and offers 20/50/100 rows. |
| GET | `/api/task-center/tasks/{taskKey}` | URL-encoded subtitle:id or organize:id; common task fields and typed business data; 404 for unavailable records. |

All three require existing API authentication and return no-store. Cursor order is createdAt then stable key descending. Soft-deleted organization records are excluded. `canManage` reflects a direct Server-local request; existing business mutation endpoints still enforce their own permissions and current-state rules. No generic write endpoint, migration or new config. Subtitle provider errors are reduced to a safe category; credentials and internal paths are not part of the projection. The UI shows stage-specific units rather than invented total progress. See docs/plan/2026-10-16-ai-task-center-requirements.md §14.


## Subtitle translation capacity — 2026-10-17

Translation combines pending cues across all recognition parts, sending one request when the estimated context/output budget fits. Capacity groups replace the fixed 30-cue loop. Requests omit max_tokens; explicit context overflow or output truncation halves only the affected group. Successful groups checkpoint; auth/rate/policy/validation failures remain errors. Translation timeout is 15 minutes with cancellation. Configured AI inherits contextWindow; unknown/Qwen entries use a conservative 65536-token estimate. No API, config, schema or prompt-version changes. See the subtitle implementation record and guide.


## Subtitle omission repair and usage validation — 2026-10-17

Translation usage now includes ValidateTranslations before run completion. Safe subsets report failed/incomplete_translation with expected/received counts; unknown/duplicate IDs and blank translations report invalid_translation. Measured tokens remain recorded. Service independently validates and checkpoints safe subsets before at most two missing-ID repair rounds per group; empty results stop immediately. Full successful batches still use one call. No API/schema/config/prompt-version changes or historical status rewrites. Rebuilt/restarted development backend; see the subtitle implementation record.

2026-10-17: SubtitleJob optionally exposes `supersededBy` for failures replaced by the initial restart implementation. Such records retain their original failure details in history, with a replacement link, but are excluded from task-center attention counts/lists. Startup reconciliation only links a single matching prior failure with a `restart-` generation (same movie/file/audio/source revision); ambiguous matches stay untouched. New full restarts keep the task ID; internal attemptId isolates cache only, without a schema/config migration.

Full-restart output asset IDs also distinguish the execution attempt (opaque IDs; clients must not parse them), while legacy asset IDs continue to resolve. This prevents saved per-version subtitle timing preferences from leaking across attempts with the same task ID.

On Server startup, interrupted running subtitle records are requeued before the worker starts. Task IDs, attempts, stages/counts, timestamps and checkpoints are retained; a task becomes running only when the worker actually resumes it.


### Book metadata AI (2026-10-17)

- `GET/PATCH /api/ai/settings`: `writePerMinute` accepts 1–1,000,000, default 10,000 globally; existing explicit values persist. The settings UI and gateway fallback use the same default.
- `POST /api/ai/book-organizations`: local-only task submission, `{kind: comic|photo, bookIds: [1–600 IDs], locale, requestId}`. The organization worker uses a private OpenCode session per book to generate a durable proposal for review.
- `GET /api/ai/book-organizations/{jobId}/items?limit=25&offset=0`: persisted original values, metadata, evidence, status and revision; never invokes a model.
- `POST /api/ai/book-organizations/{jobId}/{cancel|retry}`: local-only lifecycle controls; retry skips applied/discarded/ready items.
- `POST /api/ai/book-organizations/{jobId}/review`: local-only `{bookId,revision,decision:apply|discard}`. Reissues a gateway ticket from the saved proposal, checks source/version and applies metadata, receipt and item state in one transaction. No model call or dependence on an old ticket.
- Task Center projects `book-organize:{id}` as kind `organize`, unit `books`; `needs_confirmation` is an attention state. Submit one book from detail More or the card context menu; submit selected books from Batch management. No AI action in the normal library toolbar and no implicit filtered-list scope. Review in shared task details. Proposals survive page close and Server restart.
- Existing comic/photo list `tag` filters match either personal tags or exact confirmed credit names (comic authors/circles; photo models/photographers). Detail author/model badges use the same tag navigation; circles/photographers are hidden in detail and review displays, while stored metadata and search remain available. Pending proposals are excluded; metadata names are derived without modifying personal tags or adding migrations.
- Internal recognition continues through `POST /api/ai/actions/recognize_book_metadata` and existing `update_book_metadata` confirmation tool. Only original titles/filenames are sent to the provider; roles require source evidence. Migration 0068 stores book metadata; 0069 stores task proposals. No cfg change. Mock tasks/results persist in localStorage and are explicitly simulated.

### Movie organization tasks (2026-10-17)

`POST /api/ai/tag-organizations` accepts optional `tasks: ["tags", "title", "summary"]` for selected scope only; omitted means tags. Empty, duplicate or unknown tasks are rejected. Migration 0067 persists chosen tasks and per-field translation checkpoints. Existing job DTO adds tasks/translationProcessed; item DTO adds translations. Internal task-only translation writes share gateway permission/rate/audit controls and atomically compare source/override plus save the checkpoint. Task center projects translating_metadata; tag undo preserves translations. No new endpoints/configuration keys.


### Book path removal (2026-10-17)

Existing DELETE /api/library/{comics|photos}/paths/{id} now transactionally detaches books that lose all root coverage and rebinds overlaps to a remaining root. Migration 0070 repairs legacy unbound books. Lists/search/details exclude detached books; rescanning the same location restores the original record and user metadata. Source files are untouched. Web invalidates list caches and rejects stale list/detail responses after removal. No new endpoints or cfg keys.


## Android media loading — 2026-11-23

New source supports optional `GET /api/homepage/recommendations?include=cards` and read-only `POST /api/library/movies/summaries` (1–50 movieIds, 16 KiB request, ordered deduplicated items/missingIds). Card DTOs omit full details. Capabilities: movie-cards-v1, movie-image-variants-v1. Movie list/detail/card DTOs add optional coverVariants/thumbVariants; details add previewVariants keyed by original preview URL. Existing movie cover/thumb/preview GETs accept width=320/640/960, validating source access before serving derived files. Missing variants redirect to the original with no-store. Background cache: 2 workers, 64 jobs, 1 GiB, versioned by source size/mtime and encoding policy; first access may still use originals. No new library-config field or migration; remote preview persistence and foreground device benchmarks remain pending. See guide and the 2026-11-23 media loading plan.


## Android 播放启动协商（2026-11-23）

当前源码提供 `native-playback-v1`（`GET /api/server-info` 的 capabilities）。手机先用既有 `POST /api/library/movies/{movieId}/playback-session` 的 `mode: "plan"` 获取准确片源格式，再用 `mode: "auto"` 与版本化的 `nativePlayback` 选择播放方式；旧 GET/POST 行为保留。plan 不启动 FFmpeg 转码，返回的 token 绑定选中文件、size/mtime 和探测信息，auto 校验后再次检查文件访问权限并保留强制推流、时间戳保护和续播。

Android 首轮对单视频/单音频、8-bit H.264 或 HEVC Main、AAC-LC/MP3 的 MP4/MKV 做实际 MediaCodec 格式检查（含 profile/level、尺寸、帧率、码率和声道/采样率）。支持则请求 direct；明确不支持则请求转码；未知格式、10-bit/HDR 或多轨保留旧决策，发生明确解码错误时最多一次转码恢复。旧 Server 不声明能力时走旧 GET；鉴权/网络失败不伪装成旧版本。客户端固定原 Server/fileId 写回进度并在退出时有界关闭 session；HLS 本地位置与原文件时间分别换算。

诊断：Android Debug 日志记录 descriptor 与点击到 `onRenderedFirstFrame` 的耗时；新 POST 返回 `Server-Timing` 的 file/probe/playback 及 HLS queue/first_segment/prebuffer 阶段。详细 native 探测使用已有 size/mtime 内存缓存，尚未写入旧 SQLite 探测缓存；Server 重启后首次 native plan 可能重新探测。首次播放多出能力/计划请求，净收益需真机对照。没有降低现有软件转码预缓冲，未新增数据库迁移或 library-config 字段。

两端必须使用包含此改动的构建才能启用新协商；源码、测试与合成媒体通过不代表已安装、已发布或首帧达标。操作与待验收项见 `docs/plan/2026-11-23-android-media-loading-performance.md`。


### Android 大 MP4 索引起播（2026-11-23）

native-playback-v1 的支持源若 MP4 moov >4 MiB、推流可用、时间戳正常且可无损复制，则优先 remux-hls，reasonCode=native_large_mp4_index，避免手机先下载大索引。保持原文件与音视频编码；旧客户端、小索引、HEVC 不因此转码。只读扫描最多64个顶层box头；无新端点、配置或数据库迁移。大索引样本 的 moov 为16,650,985字节，无损封装服务端准备约1秒；手机首帧需另测。证据见媒体性能计划。

Android HLS 播放必须按 descriptor.mode 使用 Media3 的 application/x-mpegURL；直接透传服务端 application/vnd.apple.mpegurl 会错误进入 progressive extractor。本次已修正、构建并覆盖安装测试 APK；首帧结论以真机日志为准。


## Server proxy modes — 2026-11-24

GET/PATCH /api/settings and POST /api/proxy/ping-google, /api/proxy/ping-javbus now accept/return proxy.mode (direct/system/manual), with legacy enabled compatibility. Windows system mode reads the Server account's static/PAC/WPAD settings; macOS supports static settings, other platforms use startup proxy environment. No new public API. Update checks and SDK requests share the current Server policy through proxyenv (legacy SDK uses an authenticated loopback bridge). See docs/guide.md#server-outbound-proxy-modes for operation and platform limits.
