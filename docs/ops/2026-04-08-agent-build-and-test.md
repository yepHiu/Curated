# Agent 构建 / 编译 / 测试范式（Curated）

## 元数据预览原型（2026-12-22）

仓库根目录执行。先按下节准备 OpenCode，预览页启动见[手册](../guide.md#metadata-lab)。自动测试只用临时库和本机模拟数据，真实来源另行手动验收。

```bash
go -C backend test -tags no_scraper,metadata_lab ./internal/catalog ./internal/server ./internal/app ./internal/localmedia ./internal/metadataext
go -C backend test -race -tags no_scraper,metadata_lab ./internal/catalog ./internal/server -run 'TestCatalogProfiles|TestLookupBoundaries|TestRejectProfiles|TestMetadataLab'
go -C backend test -tags release,no_scraper,metadata_lab ./internal/server -run TestMetadataLabExcluded
go -C backend test ./internal/server -run TestMetadataLabExcluded
go -C backend vet -tags no_scraper,metadata_lab ./internal/catalog ./internal/server
```

## Go 聊天集成测试（2026-12-07）

首次在仓库根运行 `python3 scripts/release/prepare_opencode.py <target>` 为源码构建和 `go test ./...` 准备固定版本 CLI。目标支持 `windows-x64`、`macos-arm64`、`linux-x64`、`linux-arm64`，也可设置 `CURATED_OPENCODE_BIN` 为已校验 v2.4.5 CLI 的绝对路径。正式聊天入口测试使用临时资料库和本机脚本模型，不需要付费凭据。真实模型回归需显式设置试点变量，见 [Server 聊天说明](../guide.md#opencode-server-chat)。

## Code Atlas 内部分析工具（2026-10-18）

仓库根目录运行 `pnpm code:atlas:check`，执行独立 Vue 类型检查及扫描器、服务、完整文件依赖图模型的 Node 测试；`pnpm code:atlas:build` 构建内部页面到 `.workspace/code-atlas-dist/`。`pnpm code:atlas:export` 更新离线快照；网络交互修改需同时验证动态页与导出的离线 HTML。此工具独立于产品前端，启动与画布操作见 guide “Code Atlas”。

## macOS 原生播放（2026-10-09）

根目录 `pnpm build:electron:main` 自动编译 Cocoa Node-API 适配层，依赖 Xcode Command Line Tools 与 Node include/node（非标准安装可设置 `CURATED_NODE_INCLUDE`）。仓库内 `electron/native/include/mpv/` 只有 ISC 头文件，构建机不必为了编译去链接 libmpv。未打包的开发运行可以使用 Homebrew 的 libmpv 或绝对路径 `CURATED_NATIVE_LIBMPV`。正式 Mac 包内置 libmpv，安装后的应用不再探测 Homebrew。版本与打包边界只看 [组件版本](../reference/component-versions.md)。

编译后执行 `CURATED_NATIVE_MAC_TEST=1 CURATED_NATIVE_MPV=/opt/homebrew/bin/mpv NODE_OPTIONS=--no-experimental-webstorage pnpm test:electron`，验证真实 Electron/Cocoa/libmpv 和独立 CLI 引擎；ffmpeg 需可执行（可设 `CURATED_NATIVE_FFMPEG`）。Intel/自定义安装调整路径。未显式启用 Mac 集成时跳过该项；Windows 窗口项在 Mac 跳过。不要将这些跳过视为验收。发布 staging 检查 `native-player-macos.node`、`playback-preload.cjs` 与 `player/index.html`；Python Mac 打包测试沿用 `python3 -m unittest scripts.release.tests.test_macos_desktop`。详见 guide 的 macOS native playback。

## Desktop 日常测试：构建一次，直接运行

主界面热更新：开发 Server 在线后，在根目录 PowerShell 设置 `$env:VITE_USE_WEB_API = 'true'`，运行 `pnpm dev --host 127.0.0.1 --port 5173 --strictPort`；保持 Vite 运行，完全退出旧测试 Desktop，再运行 `pnpm desktop:test:hot`。首次单独运行 `pnpm build:electron` 准备壳层，普通 Vue/CSS 修改无需重建。该入口复用测试 profile，但页面来源变为 `5173`；Electron、本地连接页/播放器及 Go 修改仍需各自构建并重启。详见 guide。

先停止该分支的原生播放并完全退出测试 Desktop，再于根目录运行 `pnpm desktop:test:build`，构建 Web API 页面到 `.workspace/desktop-test-ui` 并构建 Electron 壳和本地播放器，避免 Windows 正在运行的宿主 EXE 锁定输出。后续 `pnpm desktop:test` 只启动已有产物，不自动编译，不需要 `pnpm dev`。需保持开发 Server `127.0.0.1:8080` 在线。源码变化后先退出、重建再启动。Electron 内托管复用 `5183`；首次切换应结束旧测试 Vite，保留其它开发服务。详见 guide。

## Windows 原生播放原型（2026-10-05）

在专用原型分支的仓库根运行，生产 Desktop 构建入口不变：

```powershell
pnpm build:native-player-prototype
pnpm dev:native-player
```

开发命令先以 Windows MinGW gcc 编译 `electron/native-player-host.c`，再编译独立 Electron/Vue 入口并启动。gcc 需在 PATH，或设置绝对编译器路径 `CURATED_NATIVE_CC`；构建脚本会将编译器目录加入其子进程 PATH，避免 MSYS2 编译器 DLL 不可见。helper 只链接 Win32 系统库，无 Qt/Node native addon；产物为 `.workspace/native-player-dist/`。需自行运行 Server 并选择本机已有 mpv.exe。可用主进程环境 `CURATED_NATIVE_MPV` 指定引擎绝对路径，`CURATED_NATIVE_PROFILE` 指定绝对临时 profile。默认 profile 与正式 Desktop 隔离。详细操作与业务写入效果见 [原型指南](../guide.md#windows-native-playback-prototype)。

相关检查：`pnpm typecheck`、`pnpm exec eslint src/native-player-prototype src/env.d.ts src/components/jav-library/PlayerTransportControls.vue src/components/jav-library/PlayerPlaybackSettingsMenu.vue src/components/jav-library/MoviePartSelect.vue src/components/jav-library/PlayerPage.vue`、`pnpm build:native-player-prototype`。仓库 ESLint 配置只匹配 src；Electron TS 用两份 tsconfig 编译和 Electron 测试验证，不能将 ignored-file 提示当成 lint 通过。

先完整构建原型，再在 Windows 设置 `CURATED_NATIVE_MPV` 后运行 `pnpm test:electron`。2026-10-06 当前 15 文件 / 98 项通过，包含认证原始 HTTP MP4/Range/控制/坏媒体、真实 HWND 播放、宿主缩放/全屏/最小化恢复、外部 HWND 拒绝、EOF/父 PID 退出回收，以及实际 Electron 入口的透明层八个边角命中、六组物理边界、最小化恢复与关闭回收。透明层测试使用独立临时 profile，只选择本次 Electron PID 的 helper/owner 窗口；其 PowerShell fixture 必须保留 UTF-8 BOM，兼容 Windows PowerShell 5.1 中文注释。无 mpv 时跳过真实引擎用例，无 Windows 或未编译产物时跳过对应集成用例；这些跳过不能视作嵌入验收。测试用 FFmpeg 生成合成片源，本机须可执行 `ffmpeg`。此前共享 UI 回归为 PlayerPage 的 progress-hover/loading/i18n/frame-markers、PlayerPlaybackSettingsMenu 和 PlayerView 六个测试文件，40 项通过。设置 `NODE_OPTIONS=--no-experimental-webstorage` 与现有 Vitest 范式一致。实际原生/Web 合成需桌面客户端截图；单独 Chromium 页面截图不能证明视频层显示。合成验证不能替代问题片源对照，本轮未运行完整 display-scaling 或发布打包。

## Release batches — 2026-10-01 (current)

This supersedes older release policies below. New source supports one **Curated YYYYMMDD** Release, with **-2**, **-3**, etc. for later Beijing-date batches, containing Server, Desktop or both. `pnpm release:prepare` inspects each module against its published source; `--write` prepares independent versions, immutable batch metadata and Notes for review. No change means no release. `release:version:show` shows both source versions. CD consumes the batch and never creates Full; old all-in-one CLI/publication triggers are disabled. Shared/unknown delivery inputs conservatively affect both modules and need scope review. Same-source retries reuse versions and batch identity.

About & Updates remains per-component: Desktop uses desktop.json; new Server uses server-v2.json. The first Server-containing batch uses a legacy-compatible server-v tag but a dated title, and publishes both Server feeds; old server.json remains pinned to this bridge thereafter. New date-tagged Server releases require the bridge. Both components can share the bridge Release. Latest selects the greatest dated batch, with historical Full fallback until the first batch. No new HTTP API or library-config setting. Implementation is local until explicitly pushed/published; real Windows/Mac package gates remain in CD. Current operations: docs/guide.md §8; design/history: docs/plan/2026-03-31-production-packaging-and-config-strategy.md.

## Windows installer flow — 2026-09-29

Source now targets Server **1.7.4** and Desktop **0.2.2** because both independent Windows installers changed. These are prepared versions, not a publication claim; no new Full. Setup shows existing/target versions, a dedicated destination page, an overwrite/reinstall summary, then a conditional running-application page before file replacement. Fresh installs allow an empty custom local directory; upgrades retain the registered location and reject relocation. Downgrades and unsafe/program-local-data folders are blocked. Read-only probing never stops an app; explicit confirmation requests scoped graceful shutdown with retry/manual exit/recheck. Silent shutdown requires `/CLOSECURATED=1`; interactive in-app updates do not bypass the wizard. The finish page offers launch; stopped upgrades default unchecked. First Server launch opens management, upgrades start quietly. No HTTP API or library configuration changes. Local fixture installer tests and Go checks cover these branches; production CD remains required. See `docs/guide.md` (Windows installation flow) and the production packaging plan.

## Standalone-only release policy — 2026-09-28

This supersedes earlier Full release plans below. New production releases use only `server-vX.Y.Z` / `desktop-vX.Y.Z`; no new Full packages or Full version increases. Desktop and Server advance independently only for actual changes to their deliverables; unchanged modules keep versions/packages/channels. Every Release Note states both modules' Updated/Unchanged status and Before/After versions. CD validates those rows against the tag and published channels. Both changed means two releases; no change means no release. Server-hosted Web UI belongs to Server; Electron/connection UI belongs to Desktop. Documentation/test/CI-only changes do not automatically bump either. The published baseline for that policy was Server 1.7.3 and Desktop 0.2.1; current source targets are described above. Historical Full remains for migration/recovery; Latest retains the historical Full policy, while new downloads use Releases/component channels. See `docs/guide.md` §8 and `docs/release-notes/README.md`.

本文档约束 **Agent 与本机协作者** 在本仓库内执行安装、开发、构建、测试时的**默认做法**，避免不同会话各用一套命令（例如在错误目录跑 `go test`、或随意改锁文件而不提交说明）。

**优先级**：若与对话中的临时指令冲突，以本文档为准；若与 `package.json` / `go.mod` 实际脚本冲突，以仓库脚本为准并应更新本文档。

---

## 1. 全局约定

| 项 | 约定 |
|----|------|
| 包管理器 | **首选 `pnpm`**（以 `pnpm-lock.yaml` 为准）；**允许** `npm`、`npx`（见下节等价命令） |
| 前端工作目录 | **仓库根目录**（含 `package.json`、`vite.config.ts`） |
| 后端工作目录 | **`backend/`**（Go 模块 `curated-backend`） |
| Go 构建/模块缓存 | **默认使用** `go env GOCACHE`、`go env GOMODCACHE`（一般在用户目录）；**禁止**为跑测试而把缓存指到仓库内路径（见 §5.1） |
| 联调端口 | 前端 Vite 常见 **5173**；后端开发 HTTP 默认 **`127.0.0.1:8080`**（`vite` 仍提供 `/api` 代理；本地 loopback Web API 开发态默认直连，避免大上传经过代理）；release 默认 **`127.0.0.1:8081`** 仍走同源 `/api` |
| 环境变量 | 复制根目录 `.env.example` 为 `.env`；`VITE_USE_WEB_API=true` 走真实 API，`false` 为 Mock |

**禁止（除非用户明确要求）**

- 在 **`backend/`** 外目录执行 **`go run ./cmd/curated`**（路径会错）。
- 将 **`GOCACHE`**、**`GOMODCACHE`**、**`GOTMPDIR`** 指到**本仓库目录或其子目录**（见 §5.1；发布脚本另有约定时以脚本为准）。
- 跳过锁文件（**`pnpm-lock.yaml`** / 若使用 npm 则 **`package-lock.json`**）随意升级依赖并提交，且不在 PR 中说明。

### 1.1 `npm` / `npx` 与 `pnpm` 等价（任选其一）

| 场景 | pnpm（首选） | npm / npx |
|------|----------------|-----------|
| 安装依赖 | `pnpm install` | `npm install` |
| 开发服务器 | `pnpm dev` | `npm run dev` |
| 类型检查 | `pnpm typecheck` | `npm run typecheck` |
| Lint | `pnpm lint` | `npm run lint` |
| 测试 | `pnpm test` | `npm run test` |
| 构建 | `pnpm build` | `npm run build` |
| 单文件 Vitest | `pnpm test <file>` | `npm run test -- <file>` |

若用 **`npm`** 管理依赖并需提交锁文件，应维护 **`package-lock.json`**；**不要**在同一 PR 里混改 `pnpm-lock.yaml` 与 `package-lock.json` 且无说明，以免团队混乱。

---

## 2. 一次性安装

在**仓库根目录**执行：

```bash
pnpm install
```

（或使用 `npm install`；见 §1.1。）

后端无单独 Node 依赖；Go 依赖由模块在构建/测试时解析。

---

## 3. 开发环境启动前后端

先完成 **§2 一次性安装**（`pnpm install`）。联调需要**两个终端**，顺序不限，但需**同时保持运行**。

| 角色 | 工作目录 | 默认地址 | 说明 |
|------|-----------|----------|------|
| 后端 HTTP API | `backend/` | `http://127.0.0.1:8080` | 默认仅监听 loopback；`vite` 仍把 `/api` 代理到此端口；release `127.0.0.1:8081` 静态托管使用同源 `/api`。非 loopback 监听必须显式 `lanEnabled: true` 且已初始化 PIN。 |
| 前端 Vite | 仓库根目录 | `http://127.0.0.1:5173` | 浏览器访问此地址 |

**终端 1 — 后端**

```bash
cd backend
go run ./cmd/curated
```

看到服务监听 **8080**（或你在配置里改的 `httpAddr`）即就绪。可访问 **`GET http://127.0.0.1:8080/api/health`** 确认后端已响应。

**终端 2 — 前端**

```bash
pnpm dev
```

（或 `npm run dev`；见 §1.1。）

浏览器打开 Vite 提示的本地地址（一般为 **5173**）。

**与后端真实联调（非 Mock）**

1. 把根目录 `.env.example` 复制为 `.env`，保持 **`VITE_USE_WEB_API=true`**。要只看 Mock，把该值改为 `false`。
2. 确保后端已启动在默认 **`http://127.0.0.1:8080`**（本地 loopback Web API 开发态会直连该端口；非 loopback / fallback 仍由 **`vite.config.ts`** 里的 `/api` 代理转发）。
3. 改 `.env` 后需**重启** `pnpm dev` 才会生效。

**端口被占用时**：先结束占用 **5173** / **8080** 的旧进程，再重新启动前后端。

---

## 4. 前端：类型检查 /  Lint / 测试 / 构建

均在**仓库根目录**执行：

| 目的 | 命令 |
|------|------|
| 类型检查 | `pnpm typecheck` |
| ESLint | `pnpm lint` |
| 单元测试（Vitest） | `pnpm test` |
| Electron 单元测试 | `pnpm test:electron` |
| 轻量运行时 e2e（Chromium） | `pnpm test:e2e` |
| 生产构建 | `pnpm build`（内部含 `typecheck` + `vite build`） |

`pnpm build` 执行分级体积监管，配置集中在 `bundle-policy.json`。正常增长放行；超过关注线、单次突增或累计增长只提醒；仅超过绝对严重上限才失败。取消逐个具名 chunk 的硬预算与“chunk 缺失即失败”规则，单块超过 1 MB 或 HLS 进入首屏只提示检查懒加载。

| 指标 | 关注线（不阻断） | 严重上限（阻断） |
|---|---:|---:|
| 首屏静态 JS raw / gzip | 900 / 300 kB | 1500 / 500 kB |
| 全部 JS raw / gzip | 5000 / 1600 kB | 8000 / 2500 kB |
| 全部 CSS raw | 500 kB | 1500 kB |
| 前端产物总量 raw | 100 MB | 150 MB |

阈值严格使用 `>`，等于阈值不升级等级。单位为十进制字节。首屏包括入口的静态依赖闭包，动态导入不计入；总量包含字体、图片、JSON、public 复制文件等，排除报告自身。gzip 为逐 JS 文件压缩估算，不代表真实网络传输；范围不含 Electron、Go、FFmpeg 或最终安装包。

增长提醒采用双基线：

- 最近主分支 **frontend-quality 作业成功**的 Web 构建：增加量同时超过 **20%** 和绝对噪声门槛时提醒。
- 版本控制中的人工确认基线 `bundle-baseline.json`：增加量同时超过 **50%** 和两倍绝对噪声门槛时提醒，防止每次小幅增长不断累计。
- 各指标噪声门槛依次为首屏 raw 100 kB / gzip 30 kB、总 JS raw 300 kB / gzip 100 kB、CSS 100 kB、全部产物 10 MB。缩小不报警。基线不自动抬高绝对上限。

`dist/bundle-analysis.json` 提供完整机器报告（指标、策略、对比快照、分块及大模块、资源排行），`dist/bundle-report.md` 提供可读摘要。报告在严重超限报错前写出。GitHub Actions 自动写入作业 Summary、显示 warning/error，并上传报告保留 90 天。只有主分支 push 且前端质量作业成功才保存下一次比较缓存；PR 只读。缓存可能因首次运行、过期或驱逐不可用，报告会注明，绝对上限及人工基线仍执行；Web/Mock 不跨模式比较。没有同模式人工基线时明确注明未进行累计比较。

人工更新基线：先在 Web API 模式运行 `pnpm build`，审阅报告及新增功能合理性，再运行 `pnpm bundle:baseline` 并提交 `bundle-baseline.json`。该命令拒绝 Mock、损坏的报告和绝对严重超限，不改变 `bundle-policy.json`；读取的是最近一次本机 `dist` 报告，必须确保重新构建后再运行。不要把该命令加入每次构建或 CI，以免掩盖累计增长。调整策略阈值需在修改中说明原因，不能为了消除提醒而自动上调。

新增监管测试：`pnpm test src/lib/bundle-policy.test.ts`。该测试覆盖真实 Vite 构建，包括提醒放行、超限失败后保留报告，以及 public/CSS 统计和动态导入排除。

**单测文件**（示例）：

```bash
pnpm test path/to/file.test.ts
```

`pnpm test:e2e` 会自动在独立的 4173（Mock）与 4174（Web API stub）端口启动 Vite，覆盖 Mock 导航不访问后端、锁定启动不请求受保护资源、解锁后只 hydrate 一次等日常运行时流程。它不依赖本机 5173/8080 开发服务。`pnpm test:display` 是独立的跨浏览器/多 viewport 长耗时套件，仍需按 UI 规范获得明确同意后才能运行，不纳入日常 CI。

前端单元测试配置不加载开发机 `.env`，并显式设置 `VITE_USE_WEB_API=false`、`VITE_API_BASE_URL` 为空，避免本地 Web 开发配置触发真实 Server 请求。需要 Web 行为的用例通过 `vi.stubEnv` 显式启用并 mock HTTP / Desktop 权限边界，结束后恢复环境。默认最多 4 个 worker，避免大量 jsdom 实例争用资源产生超时；资源受限时可用 `pnpm test --maxWorkers=2`。该设置不改变开发服务器、生产构建或独立 e2e 的服务模式。

---

## 5. 后端：测试与编译

在 **`backend/`** 目录执行：

| 目的 | 命令 |
|------|------|
| 全量测试 | `go test ./...` |
| 静态检查 | `go vet ./...` |
| 单包测试 | `go test ./internal/storage/...`（示例） |

备份维护命令同样必须从 `backend/` 运行。`backup-create` / `backup-verify` 可在不替换运行数据的情况下执行；`backup-restore` 必须先完全退出 Curated，并在成功 preflight 后显式传 `-confirm-restore`：

```powershell
go run ./cmd/curated -maintenance backup-create -backup-path C:\Backups\curated.curated-backup
go run ./cmd/curated -maintenance backup-verify -backup-path C:\Backups\curated.curated-backup
go run ./cmd/curated -maintenance backup-preflight -backup-path C:\Backups\curated.curated-backup
go run ./cmd/curated -maintenance backup-restore -backup-path C:\Backups\curated.curated-backup -confirm-restore
```

自定义主配置需同时传 `-config <path>`。恢复会获取 `<databasePath>.runtime.lock`；仍有 Curated 进程持锁时必须失败，不能通过删除锁文件绕过。

路径迁移同样是离线维护操作。必须先完全退出 Curated，先运行只读 plan，确认 `canApply=true`、影响数、样例、目标状态和冲突，再为 apply 提供一个尚不存在的备份包路径与显式确认：

```powershell
go run ./cmd/curated -maintenance path-migrate-plan -path-from D:\Media -path-to E:\Media
go run ./cmd/curated -maintenance path-migrate-apply -path-from D:\Media -path-to E:\Media -backup-path D:\Backups\before-path-migration.curated-backup -confirm-path-migration
```

Windows→Unix 等当前操作系统无法检查目标的场景，只有在人工确认目标布局后才可显式增加 `-allow-missing-paths`；该参数只放行 missing/unchecked，不放行目标类型错误、I/O error 或冲突。apply 会自动创建并验证迁移前备份，随后在同一事务内更新白名单路径、清除旧存储 binding、执行完整性检查并写审计。禁止删除 `.runtime.lock`、跳过 plan、复用已有备份目标或直接用 SQL 字符串替换代替维护命令。

从仓库根目录也可：

```bash
cd backend && go test ./...
```

**运行二进制（开发）**：见第 3 节 `go run ./cmd/curated`。

**开发后端二进制**（可选）：仓库根目录 `pnpm backend:build:dev`（`node scripts/dev/build-backend.cjs`）。Windows 写入 `backend/runtime/curated-dev.exe`，其它系统写入 `backend/runtime/curated-dev`。不要生成开发态 `curated.exe`。

### 5.1 Go 缓存与测试产物（避免在仓库里「长」一大坨）

`go test`、`go build` 会写**构建缓存**（`GOCACHE`）和**模块缓存**（`GOMODCACHE`）。若把这两项指到仓库内（例如自建 `.tmp-go-modcache`、`.gocache` 再设环境变量），会产生数万文件、拖慢 Git 与 IDE，且易被误提交。

**Agent / 日常约定：**

1. **不要设置** `GOCACHE`、`GOMODCACHE`、`GOTMPDIR` 指向本仓库路径。直接执行 `cd backend && go test ./...` 即可，让 Go 使用默认位置（Windows 常见为 `%LocalAppData%\go-build` 与用户 `go` 目录下的 `pkg/mod`）。
2. 若曾误设，可删掉仓库内误生成的目录后，在新终端执行 **`go env -u GOCACHE`**、**`go env -u GOMODCACHE`**（若此前用 `go env -w` 写过），或改为本机**仓库外**路径。
3. **覆盖率 / 测试输出**：不要默认把 `-coverprofile=coverage.out`、`-memprofile` 等写到仓库根或未忽略路径；需要时写到系统临时目录、或 `backend/` 下明确路径并确保在 **`.gitignore`** 中。
4. 仓库内 **`.gocache/`**、**`.tmp-go/`**、**`.tmp-go-modcache/`** 已在 **`.gitignore`** 中作为兜底；仍应避免主动把缓存指到此处。当前 release Python 脚本也已改为使用系统临时目录承载 Go 构建缓存，不再以仓库内缓存目录作为例外。

---

## 6. 变更后推荐检查顺序（PR 前）

在仓库根目录依次执行（可按需跳过已确认步骤）；使用 npm 时见 §1.1 将 `pnpm`/`pnpm vitest` 换成 `npm run` / `npx vitest`。

1. `pnpm typecheck`
2. `pnpm lint`
3. `pnpm test`
4. `pnpm test:electron`
5. `pnpm test:e2e`
6. `cd backend && go test ./...`
7. `cd backend && go vet ./...`

全绿后再进行 `pnpm build`（若本次改动涉及前端发布构建）。

GitHub Actions 的 `.github/workflows/ci.yml` 在 pull request 与 `master` push 上执行以上质量门禁，并额外运行生产依赖 high 漏洞审计、前端/Electron 构建和发布脚本测试。display-scaling 套件保持人工选择，不在该工作流中运行。

CD 的 `.github/workflows/cd-release.yml` 通过 `workflow_call` 复用 CI，并传入固定标签 commit；三个 checkout 均使用该 commit。前端 Vitest 设置 `NODE_OPTIONS=--no-experimental-webstorage`，避免 Node 原生 localStorage 与 jsdom 冲突。发布脚本门禁运行 `python -m unittest discover -s scripts/release/tests -p "test_*.py"`，包含版本、打包、CD 校验与发布失败恢复测试。本地可用 actionlint 检查两个 workflow，首次 Windows 打包仍需 GitHub runner 验收。详见生产打包计划中的 2026-09-27 CD 实现。

CI 的生产前端构建步骤显式设置 `VITE_USE_WEB_API=true`，与 Windows 生产包保持一致；仓库检出不依赖开发机未跟踪的 `.env`。Mock 模式继续由独立的运行时 e2e 服务覆盖。复现生产构建时，在 PowerShell 中先执行 `$env:VITE_USE_WEB_API = 'true'`，再运行 `pnpm build`；Web/Mock 报告必须按模式隔离，不可通过交换基线绕过差异。

---

## 7. 与 Cursor 规则的关系

- 日常端口、代理、库配置：**`.cursor/rules/workspace-quick-reference.mdc`**
- 目录与 API 概览：**`.cursor/rules/project-facts.mdc`**
- 本文档：**只解决「命令与目录」的统一范式**；产品行为细节以上述规则与 `CLAUDE.md` 为准。

---

## 8. 修订

修改 `package.json` 脚本或默认端口时，请同步更新本文档与 `AGENTS.md` / `workspace-quick-reference.mdc` 中相关描述。

## 9. 生产包版本号与批次（2026-10-01 当前）

Server 与 Desktop 的版本源分别为 `backend/internal/version/server.json`、`scripts/release/versions/desktop.json`。在干净且已提交的源码上执行 `pnpm release:prepare` 查看变化归属与拟定版本，再执行 `pnpm release:prepare --write` 写入版本、批次 JSON 和 Notes，审阅后提交。默认仅有交付变更的组件递进 patch；可显式指定 `--server-bump minor` / `--desktop-bump major`。`pnpm release:version:show` 展示两端源码版本，无网络写操作。

批次标题为 `Curated YYYYMMDD`，同日后续追加 `-2`、`-3`，日期按北京时间。一条 Release 可包含两端。正式构建、安装与升级验收由批次 CD 执行；Windows x64 两端，macOS arm64 Desktop。旧一体包 `release_cli.py publish/package-portable/package-installer/set-version-base` 已阻断；`pnpm release:publish` 改为发布已暂存并校验的批次资产，优先使用 CD。

本地验证：仓库根目录 `python3 -m unittest discover -s scripts/release/tests -p "test_*.py"`；工作流用 actionlint；更新器在 backend 运行 `go test ./internal/appupdate`、`go test -tags release ./internal/appupdate` 与 `go vet ./internal/appupdate`。Desktop 与关于页相关用例按 §4 运行。macOS 本地无法替代 Windows 安装器实装测试；正式发布仍须通过 CD 两端门禁。

旧 Server 的 `server.json` 固定指向首次桥接包，新 Server 读取 `server-v2.json`；Desktop 继续读取 `desktop.json`。首次桥接使用兼容旧客户端的 server-v 标签但仍是日期标题，后续普通批次使用 release-日期标签。详见 guide §8。不得主动删除既有生产包或移动旧标签；无需为了失败重试递进普通批次的未发布组件版本。

## Production pinyin dictionary asset

`vite.pinyin-data.ts` extracts the five pure dictionary literals from the locked `pinyin-pro` ESM source into a content-hashed JSON asset. The optional pinyin chunk fetches it from the same origin before initializing its existing synchronous matching exports. Deploy the complete `dist` directory, including JSON assets. A changed upstream dictionary format fails the build; a missing runtime asset rejects the import explicitly. This reduces executable JavaScript, not total dictionary data. Existing JS budgets stay unchanged. `src/lib/pinyin-data-build.test.ts` checks extraction and rejects executable literals; real production-browser matching was checked during the media Beta integration.

## Apple Silicon Desktop 打包

Apple Silicon macOS 在仓库根目录执行 `pnpm release:macos-desktop`。首次安装依赖后需 `node node_modules/electron/install.js` 下载当前平台的锁定 Electron runtime。打包只编译 Electron main，生成独立客户端 DMG/ZIP，不调用 Windows PowerShell/Go/FFmpeg 链路；输出 `release/macos-desktop/`，已有文件拒绝覆盖。验证脚本：`python3 -m unittest discover -s scripts/release/tests -p "test_*.py"`；workflow 用 actionlint 校验。CD 的 macos-15 job 与 Windows 并行，最终统一校验和发布。


## Split release implementation (2026-09-27)

Windows Full/Server/Desktop installers and ZIPs are now implemented in `component_cd.py` / `windows_components.py`; Apple Silicon Desktop DMG/ZIP shares the Desktop version. Full embeds the exact standalone installers, uses their component identities, preserves newer installations and reports partial failures. Server runs independently in the current-user tray; Desktop only connects. Component releases use `full-v` / `server-v` / `desktop-v` tags and isolated stable manifests on `release-channels`; legacy `/releases/latest` stays on the compatible all-in-one package. Server rejects legacy installer cache; local Desktop connections expose independent Desktop update checks. Initial versions: Server 1.6.0, Desktop 0.1.0, Full 1.6.0. Old-install detection requires the documented backup/manual migration; automated custom/account migration remains pending; SSDP is implemented in 1.7.0. Windows real installer/lifecycle smoke checks gate CD. See guide §8 for exact names, update isolation and recovery.


## 2026-09-27 worktree integration

Desktop 0.2.0 uses the bundled Vue launcher and starts independently (`pnpm dev:electron` no longer starts Go/Vite). Server 1.7.0 adds public `/api/server-info`, persistent `<databasePath>.server-id`, optional IPv4 SSDP and `/discovery/description.xml`. `discoveryEnabled` requires LAN listening; changes apply after restart. Released `servers.json` and origin sessions are preserved; development `connections.json` imports atomically only when no released profile exists. Canonical CD/names/version/update isolation remains authoritative; package.yml delegates to it in draft mode. Upgrade details and limitations: docs/guide.md, “Desktop discovery and upgrade”. These facts supersede earlier development/pending notes above.

## macOS DMG layout build (Desktop 0.2.1)

Before local Mac packaging, create/activate a Python virtual environment and install `scripts/release/macos/requirements.txt`; see [DMG build instructions](../../scripts/release/macos/README.md). The macOS CD job installs the same pinned dmgbuild/ds_store/mac_alias versions. New builds verify the compressed image, mount it read-only and check the actual Finder layout, app signature and Applications link. Artwork updates also require opening the resulting DMG in Finder. Use a fresh output directory for validation; do not overwrite existing packages.

<a id="library-upgrade-checks"></a>

## 单服务多库升级回归（开发分支）

从仓库根目录运行。使用已安装锁定依赖的 Node 24、pnpm 11、Go、Python 3、Chromium 和支持 libvpx 的 FFmpeg。全程使用自动清理的临时合成库。用 `release-20261202` 的固定提交构建旧程序，当前工作区构建新版。`--browser` 验证双库侧栏、聚合过滤、NFO 与海报字幕授权和撤销、双向人工重绑、根目录迁移及移回、多语言字幕切换、分片续播、分季详情和看完统计、构建能力提示、重启后监听改名及多库恢复。CI 的 `runtime-e2e` 对默认构建和 `no_scraper` 开发构建分别执行。后者排除专用适配器，仍包含其他联网能力。Web 素材检查核对独立文件摘要及声明，权属和再分发许可需另审。

```bash
export CI=true
fixture=$(mktemp -d)
git archive fd6109f3c9905c458c16413d6bd29c1da4d2f8dc backend | tar -xf - -C "$fixture"
go -C "$fixture/backend" build -o "$fixture/old" ./cmd/curated
go -C backend build -o "$fixture/current" ./cmd/curated
go -C backend build -tags no_scraper -o "$fixture/no-scraper" ./cmd/curated
go -C backend test -tags no_scraper ./internal/app -run 'TestNoScraperBuild|TestIntegration_RunScan'
go -C backend list -tags no_scraper -deps ./cmd/curated > "$fixture/deps.txt"
if grep -E '^(github.com/metatube-community/|curated-backend/internal/scraper/(metatube|fc2)(/|$))' "$fixture/deps.txt"; then exit 1; fi
pnpm exec playwright install chromium
VITE_USE_WEB_API=true pnpm build
python3 scripts/build/check-library-assets.py --report "$fixture/web-asset-inventory.json"
python3 scripts/build/check-library-upgrade.py "$fixture/old" "$fixture/current" --browser
python3 scripts/build/check-library-upgrade.py "$fixture/old" "$fixture/no-scraper" --browser
```

默认用例只检查 Wikidata 授权、表单与关闭状态。需要实测外部来源时，在上述默认版浏览器命令前加 `CURATED_TEST_WIKIDATA=1`。会向 Wikidata 请求公开条目 `Q25188` 并在临时库验证 NFO 优先级、移除关联与再次授权。网络异常不应混入离线回归。`no_scraper` 仍可独立授权此来源。CI 单独保存 `web-asset-inventory.json`，列出源文件、构建路径、摘要和许可声明。直接内嵌的媒体 data URI 需要复核。

跨卷测试在 `backend/` 运行 `CURATED_TEST_RELINK_VOLUME=/Volumes/Test go test -race ./internal/localmedia -run '^(TestRelinkOfflineRoot|TestLocalRelocateRoots)$' -count=2`，将 `/Volumes/Test` 换成已挂载测试卷。确认系统临时目录与测试卷设备号不同。测试在目标卷创建并清理临时子目录，原目录通过改名模拟断开。未设置变量时两端均使用系统临时目录。

系统已安装 `mpv` 时可在默认浏览器回归命令前加 `CURATED_TEST_MPV=1`，让临时 Server 通过 `--no-config --vo=null --ao=null --frames=2` 实测从 6 秒附近开始解码。不要对真实用户目录运行。CI 的 `windows-local-libraries` 在 Windows 临时目录执行目录联接和文件身份检查，另需实机验证换盘与 NAS。

**专用适配器开发验证**。沿用上方临时目录，在仓库根目录构建。`external_metadata` 与 `no_scraper` 同时启用时以禁用为准。以下用例不依赖第三方元数据站点。

```bash
go -C backend build -tags external_metadata -o "$fixture/external-server" ./cmd/curated
go -C backend build -o "$fixture/curated-metadata" ./cmd/curated-metadata
go -C backend build -ldflags='-s -w' -o "$fixture/curated-metadata-next" ./cmd/curated-metadata
go -C backend test -race ./internal/metadataext
python3 scripts/build/metadata-extension.py check "$fixture/curated-metadata" "$fixture/external-server" --upgrade "$fixture/curated-metadata-next"
python3 scripts/build/check-library-notices.py --report "$fixture/library-notices.json"
```

安装可信的本机开发构建时，运行 `python3 scripts/build/metadata-extension.py install <本机文件> <已核对的SHA256> <专用安装目录>`。脚本以摘要区分版本，输出 `CURATED_METADATA_EXTENSION` 绝对路径与 `CURATED_METADATA_EXTENSION_SHA256`。在 `external_metadata` Server 的启动环境显式设置这两项后重启。切换两项到新版本可升级，保留旧目录可切回。移除两项并重启可停用。缺失、摘要错误或握手失败时查看 Server 警告，`GET /api/settings` 应显示 `specialistMetadataUnavailable`。同时检查旧设置与任务。该构建未对外发布，扩展具有同一系统用户的权限，摘要无法确认发行方身份。启用前要核查来源和兼容库已有联网与自动任务设置。本机只读库不调用此扩展。

`library-notices.json` 按构建列出 Go 模块，另列 pnpm 生产依赖、声明及缺失根目录声明文件的清单。与 `web-asset-inventory.json` 一起用于发行复核。包内其他目录、原生二进制、品牌授权与实际分发范围仍需单独核查。

macOS arm64 可继续执行以下客户端用例。脚本校验官方旧版 ZIP 摘要。新版采用仓库编译的 Electron 客户端。两个客户端共用本次测试生成的临时 profile。不要传入用户自己的数据目录。`--desktop` 包含 `--browser`。这里验证开发构建，正式签名、安装和原生播放器仍按发布流程验收。

```bash
node node_modules/electron/install.js
pnpm build:electron:main
python3 scripts/release/download_upgrade_baseline.py --platform macos --output "$fixture/desktop"
ditto -x -k "$fixture/desktop/Curated-Desktop-0.1.0-macos-arm64.zip" "$fixture/desktop/app"
export CURATED_OLD_DESKTOP="$fixture/desktop/app/Curated Desktop.app/Contents/MacOS/Curated Desktop"
git archive fd6109f3c9905c458c16413d6bd29c1da4d2f8dc src public electron index.html package.json 'tsconfig*.json' 'bundle*.json' 'vite*.ts' | tar -xf - -C "$fixture"
ln -s "$PWD/node_modules" "$fixture/node_modules"
(cd "$fixture" && VITE_USE_WEB_API=true pnpm exec vite build --configLoader native)
export CURATED_OLD_WEB_DIST="$fixture/dist"
mkdir -p "$fixture/servers"
mv "$fixture/old" "$fixture/current" "$fixture/servers/"
python3 scripts/build/check-library-upgrade.py "$fixture/servers/old" "$fixture/servers/current" --desktop
```
