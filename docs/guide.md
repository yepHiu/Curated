# Curated Handbook

<a id="metadata-lab"></a>

## Metadata lab · 本机只读元数据预览

在 `codex/library-migration` 上使用 `no_scraper,metadata_lab` 标签构建 Server，并设置 `CURATED_CATALOG_DIR` 启用预览。普通构建和带 `release` 的构建均不开放页面。下面的 macOS / Linux 示例从仓库根目录执行，使用单独工作目录、空数据库和回环监听，不读写日用资料库。测试结束用 Ctrl+C 停止。Windows 采用相同 Go 标签、独立目录与环境变量。

```bash
lab=$(mktemp -d)
cp -R examples/metadata "$lab/profiles"
go -C backend build -tags no_scraper,metadata_lab -o "$lab/curated" ./cmd/curated
printf '%s\n' '{"httpAddr":"127.0.0.1:18941","databasePath":"preview.db","libraryPaths":[],"libraryWatchEnabled":false,"discoveryEnabled":false}' > "$lab/server.json"
(cd "$lab" && CURATED_DATA_DIR="$lab" CURATED_CATALOG_DIR="$lab/profiles" ./curated -mode http -config "$lab/server.json")
```

打开 [本机预览](http://127.0.0.1:18941/api/metadata-lab)，选来源并提交片名或编号，手动选择候选后核对详情与主图。电视剧输入季和集，番剧先确认对应季度的条目，再按本篇集数查询。Bangumi v0 分集列表只读取第一页，最多 200 条。旧分集接口为可手选的对照，按条目 ID、本篇类型和 sort 校验，不自动切换。上游超时可重试。未声明探测路径时直接手动搜索。页面按请求重读配置，改变来源后重新查询。

- 本机管理员在 `connections.json` 按连接设置唯一小写 ID、显示名、同目录描述名、服务源与可选图片源。地址不带路径、查询或尾斜线，使用 HTTPS 或本机回环 HTTP。受信配置目录应独立于 Web 资源和媒体目录。服务令牌由启动 Server 的环境变量 `CURATED_CATALOG_<大写连接ID>_TOKEN` 提供，不能写入描述文件。例如 TMDB 电影与剧集连接分别读取 `CURATED_CATALOG_TMDB_MOVIE_TOKEN` 和 `CURATED_CATALOG_TMDB_TV_TOKEN`，均使用 API Read Access Token。重启进程后凭据生效。仅向可信服务提供凭据。
- [配置示例](../examples/metadata/) 中 `version` 为 1，`kind` 为 movie、tv 或 anime。`search` 返回候选数组，`details` 取单条详情，`episode` 可直接取单集或声明列表。`fields` 使用点分字段路径，`|` 选择非空候补，`[].name` 读取数组对象名称。`require` 限制响应类型，`containerId` 核验列表所属条目。相对路径支持 `{id}`、`{source}`、`{season}`、`{episode}`，关键词在 query 使用 `{keyword}`。仅搜索允许 `keywordBodyType` 指定条目类型并构造固定 keyword / filter.type JSON POST，其他请求均为 GET。禁止脚本、重定向和任意输入地址。每次请求限 30 秒，JSON 4 MiB，海报 5 MiB，搜索最多展示 20 项。
- 本机直连与 PIN 锁仍然生效，POST 必须同源。只有用户手动提交才会查询。查询词会交给所选服务，详情可能请求其指定图片源。预览不写回，不按库授权，也不保证外部服务不记录查询。不要输入文件路径或私人信息。该开发构建仍包含原 Server 的其他功能，不能视为经过发行审计的 public 包。
- 接口依据为 [Bangumi API](https://github.com/bangumi/api/blob/master/open-api/v0.yaml) 与 [TMDB OpenAPI](https://developer.themoviedb.org/openapi/tmdb-api.json)。本工具使用 TMDB API，未获 TMDB 认可或认证。真实发行前需复核各来源用途、归属声明和资源许可。

## Library refresh and daily recommendations

Web 与连接 Server 的桌面端首次打开资料库时可以先浏览首批影片。后续刷新保留上一次结果，直到所有分页读取成功。若资料库出现错误提示，检查 Server 连接后点击“重试”。扫描期间影片顺序发生变化时会自动从头重读一次。导出需要成功读完全部分页。

成功刮削通常只更新涉及的影片。目录监听重连或窗口重新可见时会补查最近任务，若任务过多而无法衔接则重新加载影片及漫画列表。已超出最近 100 条的通知可能无法补回。

每日推荐最多从一万部普通影片中筛选。超过一万部时，最近入库的八千部每天参与，其余影片按 UTC 日期轮换，每天两千部。进入候选池后仍会应用反馈与冷却规则，已有当日快照继续有效。

## Code Atlas / 代码地形图

代码地形图现在是 `scripts/analysis/` 下的内部动态程序。仓库根目录运行 `pnpm code:atlas`，打开终端显示的地址（默认 `http://127.0.0.1:8795`）。需现有 Node 依赖、Git 与 Go；不依赖 Curated Server、数据库或产品 Vite 服务。首次启动自动扫描，页面“重新扫描”读取当前工作区的新内容，完成后保留视图与筛选条件。“导出离线 HTML”下载最后一次成功结果。

| 命令（仓库根目录） | 用途 |
| --- | --- |
| `pnpm code:atlas` | 启动动态工具与 Vite 页面热更新 |
| `pnpm code:atlas --port 8796` | 指定其他本机端口 |
| `pnpm code:atlas:build` | 构建页面到 ignored `.workspace/code-atlas-dist/` |
| `pnpm code:atlas:preview` | 用已构建页面运行相同动态服务，无 Vite 开发服务 |
| `pnpm code:atlas:export` | 命令行扫描并覆盖 [仓库离线快照](reference/code-atlas.html) |
| `pnpm code:atlas:check` | 独立 Vue 类型检查及扫描器/服务/依赖图模型测试 |

停止程序用终端 Ctrl+C。扫描状态与最后成功结果保存在进程内存中；重启重新扫描。修改代码后需要点击“重新扫描”，页面不会自动监控整个仓库。扫描过程中继续显示上次成功结果；失败可重试；多标签页同时刷新共用一个任务。只轮询状态，结果修订号变化时才下载数据。

**依赖脉络**是完整文件级画布，保留所选范围内全部文件、无连接文件和范围外的直接本地依赖目标，不截取 Top N。选择“全部仓库文件”可加入测试、文档、配置与资源；没有已解析连接不等于未使用。点击“展开画布”占满视窗，拖动平移，滚轮或双指缩放，右下缩略图跳转位置，“适应全图”回到全景。画布获得焦点时可用方向键、加减键、`0` 适应全图，Esc 退出展开。

搜索只高亮匹配节点，点击结果或按 Enter 定位；点击图上节点查看导入、被引用及文件详情。放大逐步显示文件名，选中节点突出直接连接，其他节点保留。圆点是文件，菱形是 Go 包；实线箭头表示静态导入，虚线表示文件属于 Go 包，不是函数调用。目录按稳定布局分组。切换视图或重新扫描保留缩放与选择，切换范围或重置视图恢复全景。离线 HTML 包含相同画布能力。

源码行数为物理行（包含空行、注释和 Vue 模板/样式）；函数识别覆盖 JS/TS、Vue script 和 Go，包含匿名回调。动态页面扫描 Git 已跟踪文件与未忽略的新文件。命令行导出只读取已跟踪文件的当前内容，省略原始报错。两种方式都可能包含尚未提交的修改，浏览器下载的副本仅供本地使用。两种方式均排除依赖、构建产物、运行数据及报告自身，仅覆盖本仓库。分支指标与静态导入不是完整运行时调用图或质量评分。完整口径与解析诊断在页面底部。

工具默认只监听 loopback，拒绝其他 Host 和跨来源请求。内部接口为 `GET /api/atlas/status`、`GET /api/atlas/snapshot`、`POST /api/atlas/scan`（需要 `X-Code-Atlas: 1`）、`GET /api/atlas/export`，不属于产品 Go API。代码不会接收任意仓库路径或写入业务数据。设计与验证见 [代码地形图记录](plan/2026-10-17-code-atlas.md)。

## AI subtitle recognition and translation

源码已集成字幕生成与播放，需重新构建并重启 Server；原生字幕控制还需更新 Desktop。当前未发布安装包。

1. 在 **Server 本机**打开「设置 → AI 助手 → AI 字幕识别与翻译」，启用云端字幕识别，保存百炼北京地域 API Key。
2. 选择字幕翻译模型：**用户配置的 AI 模型**沿用上方 AI 配置；**Qwen Flash**作为经济选项；**Qwen Plus**作为均衡选项。千问识别和千问翻译共用字幕配置中的密钥，和 Agent 写入权限独立。
3. 打开影片详情的更多菜单 →「AI 字幕识别与翻译」，选择视频文件、识别音轨和本次翻译模型，点击「开始生成」。识别默认使用 `qwen-audio-3.1-asr-flash-filetrans`，也可在设置中选择千问 3 文件转写。云端识别当前片时，Server 会提前准备下一片音频。
4. 弹窗显示真实阶段和当前阶段数量。关闭弹窗后任务继续，再次打开可恢复查看。失败、受阻或已取消的字幕任务提供两种操作：“重试未完成部分”复用原检查点，翻译继续使用已识别结果，保存继续使用已完成译文；“重新执行整个任务”在原任务上从头识别和翻译，保留任务编号、创建时间、文件和音轨选择及已有成品，使用当前字幕设置中的识别/翻译模型及最新提示词。清空进度、错误和过期时间后进入排队/执行中，退出“需处理”；整次重试有确认提示，会重新产生识别和翻译费用，检查点过期后仍可用。重复点击不重置活动任务；同文件另有活动任务时拒绝重复执行。详情和深链接保持原任务。取消不能撤销云端已接受的请求，仍可能计费。
5. 完成后列出文件，可下载；Server 本机具备系统桌面能力时可在文件夹中显示。播放器的字幕按钮提供中文、日文、中日双语、关闭，以及字号、背景、底部位置和时间偏移。正偏移让字幕延后。样式按设备保存，偏移按 Server、影片文件和字幕版本隔离。

**换模型重译**时，在同一弹窗选择翻译模型，点击「仅重新翻译」。此按钮使用当前文件、音轨和识别模型对应的最近一份可用日语 SRT。Server 核对影片修订及字幕哈希，沿用原字幕时间轴，只调用翻译模型，另存一套成品。使用已配置的 AI 模型重译时只需启用字幕功能并配置该翻译模型。需要重做日语识别时选择「重新生成」。

长片翻译会参考同一模型入口和提示词版本近期实际消耗的 token 调整每批大小。未积累用量时先使用保守估算。短片可以一次译完，超限时继续缩批并保存进度。

最终文件和影片放在一起。例如：

```text
影片目录/
  DEMO-001.mp4
  sub/
    DEMO-001.ja.srt
    DEMO-001.zh-CN.srt
    DEMO-001.zh-CN.txt
```

同名成品存在时使用带任务后缀的文件名，不覆盖用户文件或旧生成版本。TXT 是可阅读的中文文本；两个 SRT 含时间轴。备份时请把影片目录下的 `sub` 一起备份，Server 数据库备份不包含这些外部字幕文件。

翻译会合并所有识别分段的待译字幕，容量估算允许时一次提交，不再固定每30条调用。超过输入/输出预算才分组；供应商明确报告上下文超限或输出截断时自动缩小当前组。每组成功后保存检查点，重试跳过已有译文。用户AI沿用设置中的上下文窗口；未知及千问入口采用保守预算。请求不发送固定 `max_tokens`，实际输出能力由供应商决定；长请求最多等待15分钟，仍可取消。若模型返回的结果只是漏了部分句子，先保存ID唯一且译文非空的有效结果，再只补译遗漏条目，每组最多补译两轮；完全空结果则停止。鉴权、限流、内容审核、JSON格式、未知/重复ID及空译文仍保留为任务错误。AI用量记录包含句子完整性校验：漏译标记incomplete_translation，错误ID或空译文标记invalid_translation，已消耗的Token仍照实统计；调用结果不代表后续文件保存结果。历史调用状态不回写。

初版整次重试曾创建不同编号的新任务。新版保留这些已在执行的任务及进度，不强行合并或改号；启动时仅对可唯一确认的旧失败记录标记接替任务（`supersededBy`），保留失败历史和诊断，退出“需处理”。历史详情可跳转接替任务，旧记录不再允许再次重试；无法唯一确认的关系不自动归档。后续整次重试始终沿用所选任务编号。Server重启时，尚未实际恢复执行的任务先显示排队中，保留原阶段、进度和检查点；后台实际领取后再显示执行中。

长期任务与成品元数据保存在 **Server 当前配置的 SQLite 数据库**（`databasePath`）；不建立永久对白正文表。音频和结构化对白检查点放在 **Server 的 `<cacheDir>/subtitle-jobs/<任务ID>/`**，成功保存后清理；失败或取消约 24 小时后清理，过期需要重新生成。它们不放进影片的 `sub` 目录。百炼临时上传文件有效期为 48 小时，每次新上传取得新授权，不要求用户先配置自己的 OSS。

「验证已保存的密钥」仅检查临时上传授权，不上传音频，也不证明完整识别、余额或翻译模型已经可用。创建/取消/重试/整次重试、配置和文件定位仅限 Server 本机；远程已认证客户端可查看任务、播放和下载成品，沿用现有 PIN/Session 保护。

普通影片整理接入受管成品复制与索引更新；永久删除只清理登记且内容未变化的字幕，记录删除保留磁盘文件。手工移动或外部改写文件会使资产验证失败；不会按任意请求路径读取。离线路径迁移在同一数据库事务中同步字幕的源文件路径；成品需随媒体的 `sub` 一起迁移，文件大小、时间与字幕哈希仍按原始记录验证。跨平台真实恢复仍需验收。

当前证据：千问 3.1 真实短音频上传/识别/结果下载，Flash/Plus 严格句子 ID 翻译均通过；Web/Go/Electron 自动检查通过，Windows mpv 的字幕命令已实测。**2026-11-01 Mac 兼容修复**：原生播放器接受整次重试后的长资产 ID（与 Server `AssetPath` 对齐），并在 macOS 启动前写入仅含系统字体目录的 fontconfig、显式使用 `PingFang SC`，避免默认原生路径下“无字幕/中日文空白”。**整片识别与翻译质量、正式包字幕画面实机验收仍待补**。播放器打开时加载当前成品；同一播放会话中重新生成字幕后，需重新打开播放器加载新版。详见 [实施与验证记录](plan/2026-10-16-subtitle-implementation-plan.md)。

## macOS native playback

新版 Mac 安装包内置 MPV 引擎和运行依赖，**用户无需安装 MPV、Homebrew 或配置环境变量**。安装 Curated、连接已有 Server 后即可播放；没有保存过播放偏好的 Mac 客户端默认使用原生播放器，已有偏好保持原值。设置 → 播放仍可切换，原生失败继续现有 Web 回退。视频、Curated 控件和 Mac 红黄绿按钮同窗显示，支持系统全屏、Retina、分片进度、截图和现有萃取入口。

当前内置包目标为 **Apple Silicon、macOS 15 及以上**。正式包只使用 `Contents/Resources/app/native-player-macos/libmpv.dylib`；系统 MPV、PATH 与开发覆盖变量均不参与选择。缺引擎、依赖不完整或来源资料校验失败会阻止出包。MPV 随 Desktop 更新，无须用户单独维护。

以下命令仅供开发/打包维护者：

```bash
python3 scripts/release/prepare_macos_native.py
export CURATED_NATIVE_MAC_BUNDLE="$PWD/.workspace/native-player-macos-production"
# 先安装 scripts/release/macos/requirements.txt，再使用该 Python 环境
python3 scripts/release/release_cli.py package-macos-desktop --output-dir release/macos-desktop
```

`macos-arm64-production.json` 固定每个 Homebrew bottle、上游源码、补丁和构建资源的 URL/SHA；CD 不采用开发机已安装库或 latest。准备步骤解包已锁定库，将依赖统一改为同目录 `@loader_path`，移除 rpath 并重签名。包内保留 licenses、按 SHA 命名的 sources、原配方/SBOM 和 build-inputs；恢复/修改说明见 [Mac 引擎源码说明](../scripts/release/native-player/MACOS-SOURCES.md)。本阶段源码资料直接随 app 交付，会增加体积。已有输出拒绝覆盖。

开发态可使用 Homebrew libmpv 或绝对 `CURATED_NATIVE_LIBMPV`，需要 Xcode Command Line Tools 和 Node include/node（可用 `CURATED_NODE_INCLUDE` 指定）。`pnpm dev:electron` 编译适配层并连接已有 Server；开发依赖不转嫁给用户。

打包后的 `scripts/release/native_player_smoke.cjs` 使用临时 profile 和认证 Range 合成媒体，清除引擎覆盖、限制 PATH，并通过 macOS sandbox 禁止承载 libmpv 的主进程读取 `/opt/homebrew` 和 `/usr/local`，覆盖播放/暂停/seek/截图/分片/关闭。ffmpeg 只用于测试端生成素材。开发真实 Cocoa 测试用 `CURATED_NATIVE_MAC_TEST=1 NODE_OPTIONS=--no-experimental-webstorage pnpm test:electron`（先构建 Electron，需要开发 libmpv/ffmpeg）。

自包含引擎不等于完成公开发行：当前 Mac 包仍是 ad-hoc 签名、没有 Apple 公证，不能保证从互联网下载后的首次启动无系统拦截；正式免设置交付还需要 Developer ID 签名与公证。Intel、HDR/轨道/PiP、混合 DPI 多屏及整片音画同步未验收。libmpv 位于主进程。无新增 Server API 或 library-config 字段。详见 [实现与验收记录](plan/2026-10-09-macos-native-player.md)。

## Desktop test runs with prebuilt pages

需要边改边看时使用 `pnpm desktop:test:hot`。先运行开发 Server `127.0.0.1:8080`；在一个 PowerShell 终端执行 `$env:VITE_USE_WEB_API = 'true'`、`pnpm dev --host 127.0.0.1 --port 5173 --strictPort` 并保持运行，再完全退出旧测试 Desktop，在另一个终端运行热更新入口。首次需 `pnpm build:electron` 准备壳层。该入口复用 `.workspace/desktop-native-test-profile`，显式清除静态页面目录环境变量，连接既有 `5173` Vite；不会重建前端或管理 Vite 生命周期。启动前检查 Vite 是否就绪，缺失时给出启动命令。页面来源从 `5183` 切换到 `5173` 后，来源隔离的登录与本地偏好可能需要重新设置。

热更新覆盖主界面的 Vue、CSS 与 Vite 模块；部分模块更新会触发整页刷新。Electron 主进程/preload、连接页与原生播放器仍需退出、`pnpm build:electron`、重新启动；Go 仍需重新编译并重启 Server。切换静态/热更新模式必须从托盘真正退出旧测试 Desktop，避免单实例锁继续复用旧进程。

日常测试 Desktop 使用已编译页面。先停止该分支的原生播放并完全退出测试 Desktop，再在当前测试分支根目录运行 `pnpm desktop:test:build`，一次构建 Web API 前端到 `.workspace/desktop-test-ui`，并构建 Electron 壳、连接页和本地播放器。随后 `pnpm desktop:test` 只读取这些产物；缺失产物会提示先构建。源码更新后同样先退出、重新构建再启动；Windows 无法覆盖正在运行的原生宿主 EXE。

测试端连接既有开发 Server `http://127.0.0.1:8080`，继续使用 `.workspace/desktop-native-test-profile` 的登录、连接和播放偏好。Electron 主进程直接在 `http://127.0.0.1:5183` 托管静态页面，并流式转发同源 `/api`，保留 Cookie、上传、Range 与 SSE。运行期间没有独立 Vite/编译器/文件监听进程，不替换共享 Server 的静态前端目录。关闭窗口仍隐藏到托盘；真正退出后托管监听随 Desktop 回收。

首次切换时，结束仅属于该测试分支的 `5183` Vite，再启动测试 Desktop；端口冲突会明确失败，不会复用旧 Vite。本机旧 `.workspace/start-desktop-test.cjs` 入口转到仓库脚本，旧 Vite 启动入口停用。`pnpm dev` / `pnpm dev:electron` 保留用于需要热更新的开发。

该模式通过 `CURATED_ELECTRON_FRONTEND_DIR` 显式启用，仅未打包 Desktop 的本机开发 Server 连接生效；正式包和远端 Server 页面选择保持原行为。没有新增公共业务端点或 `library-config.cfg` 字段。

This is the detailed project handbook. Root `README.md` stays a short GitHub entry; this file holds the operational detail that used to live in the README, and it is the index for deeper articles under `docs/`.

Public HTTP API remains in root [`API.md`](../API.md). Folder policy for new documents remains in [`docs/README.md`](README.md).

If this handbook and current code disagree, treat the code as the source of truth.

## Windows Desktop native playback integration

The branch `codex/windows-native-player-prototype` now connects the production Desktop main/preload and existing Server UI playback routes to a Desktop-managed dedicated player window. This is optional Windows source behavior. Default playback remains Web; the installed historical packages do not gain it until a corresponding future delivery. See the [authorized plan and evidence](plan/2026-10-05-windows-native-player-prototype.md#149-2026-10-06-实施记录与验收边界), REQ-0059.

From this branch's repository root in PowerShell:

```powershell
pnpm native-player:prepare
pnpm dev:electron
```

The prepare command requires Python and 7-Zip and downloads a fixed Windows x64 QA mpv with verified archive/executable SHA into ignored `.workspace/native-player/`. Alternatively set `CURATED_NATIVE_MPV` to an absolute existing development executable. Building the helper requires MinGW `gcc` on PATH or an absolute `CURATED_NATIVE_CC`, with `windres.exe` beside the compiler for the existing Curated Desktop icon. `build:electron:main` includes the bundled local playback UI and helper; non-Windows builds skip Win32 compilation. Desktop starts independently; start Server separately with this branch's built/development frontend, then connect through Desktop's existing server page.

In Settings → Playback, enable **优先使用桌面原生播放器 / Prefer the Desktop native player** when the capability is available. Existing movie/part/history/frame playback opens the native player directly, using the committed main window's actual login session. No separate Server address, PIN or executable chooser appears during normal playback. Browse in the main window and use its sidebar card to pause/resume, stop or focus the current player. Reopening the same file focuses without rewinding; a frame-specific intent can seek explicitly. Source queue/category/return context is held by the Desktop session and restored after main-page reload.

The local player shares round transport buttons, part selection and speed controls with Web. It offers progress/seek, volume/mute, previous/next movie, auto-advance, fullscreen, diagnostics, close and **Use Web player**. The Windows window title shows only the current movie's code, falling back to Curated when absent. Closing the player saves/stops it and focuses the main window; closing the main window to tray preserves the native player. Auth lock/401/403, successful Server switch and application quit stop it. The helper owns both layers' physical geometry; the transparent UI cannot move or resize independently. Desktop alone writes native progress/history/daily watch time through existing Server APIs. Web handoff stops native resources before starting Web at its actual file/time.

The native window retains the Windows system title bar and its minimize, maximize/restore and close buttons. Its caption uses only the current movie's code and updates when playback switches movies; missing codes fall back to Curated. Use the system caption to drag or double-click the window and its native outer edges to resize. The player UI has no duplicate window buttons. Part selection retains its opaque semantic surface, and bottom toggles/open menus retain their circular primary tint. The native page and its portalled menus use the same dark theme. Focusing from the main page preserves a maximized window. See the current UI decision and validation in the native plan §14.13–14.14.

The native player supports **static frame capture** through the round camera button or the configured capture shortcut (default **C**). It reads the existing main-page shortcut and shutter-sound preferences when opened or focused. mpv produces a source-resolution PNG containing the video alone. Desktop saves it through the current authenticated Server session to the existing captured-frame library, with movie, selected file/part and actual frame time. The receipt shows saving/saved/failure, a thumbnail and full-image preview. A failed upload can retry the same frame and ID; changing the movie/part clears its old receipt and retry state. Successful captures refresh the main-page library revision. Play continues after the brief frame freeze; paused playback stays paused. Capture is unavailable during loading, seeking or after playback ends. See plan §14.15.

For **GIF capture**, resume playback, then hold the camera button or the configured capture key. Holding for 400ms starts recording; releasing exports the media actually played, from 0.4 seconds up to a six-second automatic limit. The separate round **GIF** button also starts recording; click it again to finish. Short presses still save one image. Pauses/buffering do not add unseen footage. Seeking, changing the movie/part or losing focus cancels an unsubmitted recording. The status panel shows elapsed time, generation progress, cancellation and success/error. A failed generation can retry the same saved frame and frozen range; a failed frame upload retries the original PNG and ID.

Desktop freezes the starting frame and reads mpv's actual ending time. The current authenticated Session saves the still and calls the existing Server clip/task APIs with GIF, 10fps, 640px and the same curatedFrameId. Server generates and associates the GIF with that frame in the library; Desktop does not need a separate FFmpeg install or a full movie download. Successful generation refreshes the main-page library. Task polling stops after 150 seconds or five consecutive status failures; cancellation, source replacement and application exit clean up the owned task. A rejected cancellation displays failure and keeps following the task. See plan §14.17 for source and local evidence; real LAN/HTTPS acceptance remains pending.

`userData/playback-settings.json` stores `{ preferNative, volume, speed }` locally, with `preferNative=false` by default. It does not write `library-config.cfg`. Browser, old Desktop, old Server UI and absent engine/helper retain Web; `engine=web` explicitly bypasses native. MP4/WebM clip formats, automatic extra download/directory export, frame stepping, native PiP, tracks/HDR and embedding inside the main page remain later capabilities; switch to Web for its existing features. Static native capture always saves to Server and uses the existing 12 MiB/pixel limits; it does not include the title bar, controls or subtitles.

**Windows production distribution:** Windows Desktop packaging now requires an absolute prepared `CURATED_NATIVE_BUNDLE`; missing engine materials fail the build. From the repository root:

```powershell
python -m pip install -r scripts/release/native-player/requirements.txt
python scripts/release/prepare_native_player.py
$env:CURATED_NATIVE_BUNDLE = (Resolve-Path '.workspace/native-player-production').Path
```

The production lock is `scripts/release/native-player/windows-x64-production.json`: MSYS2 UCRT64 mpv **0.41.0-8**, FFmpeg libraries **9.0.2-1**, 105 binary packages/131 runtime files, 153 source snapshots and 731 Cargo crate sources, all pinned by HTTPS URL and SHA256. Every binary package's `.BUILDINFO` recipe SHA must match its corresponding `PKGBUILD`; the bundle preserves original `.BUILDINFO`/`.PKGINFO`, source archives or exact Git snapshots, patches, licenses and offline Cargo sources. The whisper.cpp cache retains its exact commit/tree and the history needed for the original `git describe`/pkgver, removing unrelated history without changing source or recipes. Sources are deduplicated into `sources/complete-sources.tar.zst`; `licenses/restore-sources.py` restores snapshots and an offline Cargo vendor configuration. See the shipped third-party notice for restoration/build instructions. On Windows, restore to a short path or use Git's `-c core.longpaths=true` option for deeply nested restored repositories. Python 3.12 needs the pinned Zstandard wheel; Python 3.14 also supports it directly.

Staging keeps the complete prepared bundle for verification, then copies only runtime files, licenses and small build records into `resources/app/native-player/`, rechecks hashes, verifies x64 normal/delayed DLL imports against bundled files or a Windows system allowlist, and verifies the component source catalogue before splitting. The large source archive stays outside the installer. `licenses/SOURCE-DOWNLOAD.txt` records the exact same-Release Native Sources ZIP URL and SHA256. It requires the Win32 host, local player page and preload. The packaged runtime always uses its own mpv; development executable variables do not override it. FFmpeg/FFprobe command-line tools stay in Server. The CD Windows job explicitly installs the UCRT64 host compiler, prepares the locked bundle, then exercises the installed native player with synthetic authenticated HTTP/Range media and a minimal PATH. macOS distribution is described in the macOS section above.

The separate development QA pin remains `distributionReady=false` and is not used for production distribution. The production lock and preparation above supersede the earlier optional staging design. Local final-payload native playback/seek/frame capture/part replacement/cleanup and source restoration are checked before release; real installer upgrade/clean install/uninstall remain mandatory CD gates. Server Web UI and Desktop must both include the new source for existing play buttons to call this bridge; a new Desktop connected to old UI continues Web. Complete materials are published separately as `Curated-Desktop-Native-Sources-<version>-windows-x64.zip` in the same GitHub Release, at no charge. This ZIP includes the complete source archive, exact build inputs, licenses and restoration script; extract it and run `python licenses/restore-sources.py sources/complete-sources.tar.zst restored-sources`. Publication rejects missing/corrupt source assets or a mismatched engine lock, and uploads/verifies all assets before making the Release public. Desktop update feeds list only app installers/ZIPs; no source download is needed for normal playback. Exact installer sizes are recorded after building.

Local evidence: 109 Electron tests, frontend/Electron builds and 21 packaging tests passed. Actual production main with an isolated profile played protected synthetic H.264/part-2 through the same HttpOnly session using d3d11va, saved file-specific progress and normal daily watch-time deltas, retained 40 seconds on duplicate focus, and closed its native resources on lock. A local H.264 sample was then tested for five minutes per engine: native d3d11va reported zero display/decoder drops, while Chromium direct reported 2498 dropped of 9037 frames (27.64%); native seek to 1200 seconds and 299.927 seconds of isolated watch-time accounting passed. See [the conditions and limits](plan/2026-10-05-windows-native-player-prototype.md). These counters have different engine semantics and do not establish all files are fixed. More formats, mixed-DPI monitor movement, full-film A/V sync, real LAN/HTTPS, actual Server switching/crash and native installation acceptance remain pending.

### Native playback information

In the formal native window, use the **Info** button or **D** to open playback information. The panel reuses the Web player's two-column information pattern with Curated semantic colors. Its title row contains round **Copy information**, **Save information** and close buttons; hover shows their names. Content scrolls internally above the transport controls, including at narrow window sizes. Escape or D closes it and restores focus to Info; interacting inside it does not pause the video.

The four groups show mpv version, HTTP/HTTPS Range transport, actual MIME/container/status/speed; source resolution/frame rate, decoded pixel format, video bitrate estimate, hardware decoder, video output, display refresh rate, presentation/decoder drops and estimated file frames; audio codec/sample rate/channels/bitrate estimate and signed A/V offset; and the actual Server host:port, received bytes/s, session received bytes, media/Range requests, forward cache seconds/bytes, buffering and cache waiting. Network history retains at most 30 one-second samples. Cached playback can show **0.00 B/s** while continuing smoothly; the speed measures media arriving from Server, not how fast the decoder consumes its cache. Seek rereads contribute to session bytes. Source FPS and display Hz have different meanings, and estimated file frames are not a denominator for a drop percentage. Unsupported/unavailable values show `—`, distinct from measured zero.

Live numbers retain fixed decimal places (two by default, three for FPS/Hz, integers for counters). A/V offset always includes a sign. Fixed numeric and unit slots keep units and composite separators in place through missing values, digit changes and B/KiB/MiB transitions. The chart and scrollbar reserve space; sampling preserves the current scroll position.

Current raw media carries audio and video in one stream: the panel does not invent separate audio/video hosts or speeds or DASH segment counts. Copy writes a JSON report to the local clipboard; Save opens the native JSON save dialog. Main constructs the allowed metrics, excluding full source/capability URLs, login credentials, movie/file identity, paths and native handles. Both are current-session operations; replacing a part resets transfer statistics, and stale exports are rejected. No new Server HTTP endpoint or configuration key. See plan §14.16 for verification and remaining limits.

## Windows native playback prototype

The development branch `codex/windows-native-player-prototype` now presents native video and Curated controls in one Windows player. A small Win32 helper hosts mpv using `wid`; a transparent owned Electron window displays the Vue controls over its client area. The prototype reads original media from an existing Curated Server, avoiding automatic HLS transcoding. At the prototype phase production playback was unchanged. The optional formal source integration above now supersedes that phase; installed historical packages retain their behavior. The [implementation plan](plan/2026-10-05-windows-native-player-prototype.md#12-2026-10-05-页面融合实施用户已授权) records the implementation and evidence.

The plan's [section 14](plan/2026-10-05-windows-native-player-prototype.md#14-2026-10-06-正式-desktop-接入实施计划用户已授权) now records the authorized formal integration and its evidence. The standalone prototype below remains useful for diagnostics. Main-page embedding and complete native distribution/installer acceptance remain later work.

From this branch's repository root in PowerShell:

```powershell
pnpm dev:native-player
```

The build requires Windows MinGW `gcc` on PATH, or an absolute compiler path in `CURATED_NATIVE_CC`. It compiles the small helper with Win32 system libraries; no Qt runtime or Node native addon is installed. Choose an existing local `mpv.exe` in the preparation dialog, or set `$env:CURATED_NATIVE_MPV = 'C:/absolute/path/mpv.exe'` before launching. Start Server separately, enter its HTTP/HTTPS root address, connect and unlock with its PIN if required, then search for a movie and select its file. Its saved resume position can be changed before starting.

Playback closes the preparation dialog. The player reuses `PlayerTransportControls`, `MoviePartSelect` and `PlayerPlaybackSettingsMenu` from the existing Web player: round playback buttons, volume, part selection and a speed menu. Native settings offer speed without Web Direct/HLS switching. Changing parts reads that file's resume position and retains volume/mute/speed. The folder button reopens preparation; the information button shows decoder/drop diagnostics. Click the picture to pause/resume, double-click to enter/exit fullscreen. Space/K toggle playback, Left/J and Right/L seek 10 seconds, Up/Down adjust volume, M toggles mute, F toggles fullscreen, Escape exits fullscreen, and D opens diagnostics. Playing controls hide after five seconds; pointer movement reveals them, and open menus/dialogs or keyboard focus keep their controls usable. The native title bar handles moving, resizing, minimizing, maximizing and closing. Closing saves progress and stops playback.

The prototype **saves real progress for the selected file** on pause/stop and periodically during playback. Its authentication/profile is separate from installed Desktop at `%APPDATA%/Curated Native Playback Prototype`; QA can set an absolute temporary `CURATED_NATIVE_PROFILE`. Closing it stops its own mpv and helper processes. Build-only command: `pnpm build:native-player-prototype`; all output goes to ignored `.workspace/native-player-dist/`. The native host exclusively sets both layers' physical position and size through SetWindowPos; main synchronizes visibility. The transparent overlay cannot move or resize independently. Ownership maintains stacking without a global always-on-top window, but does not itself bind geometry. The renderer receives only fullscreen/minimize/close enums, never HWND or arbitrary native operations.

Synthetic MP4 playback with actual native/Web composition, authenticated Range requests, per-file resume/progress, controls, fullscreen/restore and minimize/restore have been verified. The synthetic H.264 sample used `d3d11va` and reported zero presentation/decoder drops during the observed session. On 2026-10-06, all 98 Electron tests passed, including a new test of the actual Electron overlay: eight edge/corner hit tests, six exact physical geometry samples across move/resize/restore, minimize visibility and orderly close. The independent prototype build and production Electron typecheck also passed. Earlier validation covered 40 relevant Web player tests, frontend typecheck and targeted ESLint. Comparing known problematic MP4 files for at least five minutes, audio/video synchronization, mixed-DPI monitor movement and real LAN/HTTPS performance remains pending. That 98-test result describes the prototype phase. Formal optional routing/session integration now exists as documented above; capture, native PiP, track selection/HDR, complete engine packaging and macOS remain later stages. This prototype does not announce a production release or confirm that every previous stutter is fixed.

## FC2 and multipart movies

Movies and FC2 are separate sidebar entries. Movies, its favorites/recent views and Home show ordinary titles; FC2 shows FC2 catalog codes, including FC2-PPV variants. Use FC2's Favorites button for FC2 favorites. Watch History combines ordinary movies and FC2 in viewing-time order with the same day grouping; it has no category selector, and old category links also show all records. Resuming a history record restores its file and position, then returns to the shared history page. Single and batch deletion work across both categories. Storage pools, actor records, metadata/user tags, ratings and notes remain shared. Files can stay together on disk.

Several files with the same catalog code now belong to one movie with one poster. The card shows the file count; details and the player offer a part selector with original filenames. Explicit CD/PART/PT/DISC/DISK numbers and numeric suffixes after the catalog code sort numerically (1, 2, 10). A single A-Z letter attached directly to a standard catalog code also denotes a part: `DEMO-306A.mp4` and `DEMO-306B.mp4` belong to `DEMO-306`, parts 1 and 2. `DEMO-307A-C.mp4` / `DEMO-307B-C.mp4` work the same way; separated `-C` / `-UC` version markers do not denote a part. `FC2-PPV-1000004-1.mp4` / `FC2-PPV-1000004-2.mp4` belong to `FC2-1000004`, parts 1 and 2. Unnumbered files remain available by filename; different catalog codes stay separate movies. Each file resumes its own progress. With auto-advance enabled, the next file of the same movie plays before the next movie in the queue.

To add another part to an indexed movie, use **Add media → Add movie**, select the new file with the same code and its part suffix, then start import. The preview distinguishes a new part from an already indexed part. Import copies files to the default movie storage directory and then starts a scan. If the file is already inside a configured storage directory, use that directory's **More actions → Rescan** under Settings → Library instead. The original movie does not need to be removed or renamed. Non-video sidecars such as `FC2-PPV-1000006 description.txt` are ignored by the video scanner.

The new Server automatically migrates the old indexed location, progress and captures to a stable file record on startup. Existing preferences remain on the movie. Rescan after upgrading to discover additional files that older scans replaced in the index; migration alone cannot recover discarded paths. Automatic organization preserves explicit part numbers; an occupied destination keeps the source in place and indexes it without overwriting. No new library-config setting is required. The source is locally verified; this entry does not announce a production release.

Opening movie details selects part 1 by default; if part 1 is absent, it selects the first available file. This also applies when the file list loads after the movie summary. A manual selection remains active during metadata refreshes, and **Play** opens that selected file. Entering another movie's details resets this choice. Playback launched without an explicit file, including existing history/resume flows, retains the last-played-file fallback.

See the [implementation and verification record](plan/2026-10-04-multipart-movies-and-fc2-library.md) and [file selection API](../API.md#fc2-and-movie-file-selection).

## FC2 metadata sources

FC2 metadata refresh and wishlist enrichment use dedicated adapters for **Javten (`fc2hub`) → FC2 official (`FC2`) → PPVDataBank → JavDB**, in that field-priority order. Automatic strategies query at most two sources concurrently with a 45-second total budget. The first successful source provides the title and source-page link; later sources fill missing fields, and a longer summary can replace a shorter one. Images retain their own source and Referer for downloads. These adapters also supply FC2 results to Agent title searches. The new JavDB adapter currently supports FC2 codes; this Metatube SDK build does not provide ordinary-title JavDB scraping.

An explicitly selected provider uses that provider alone. A custom chain containing FC2 sources queries only those compatible sources in the configured order; a chain containing ordinary-title sources alone uses the automatic FC2 sources. Both automatic strategies use the complete FC2 source list regardless of the generated ordinary-title chain. Existing configuration keys remain valid.

HTTP 403 and verification pages are reported as access failures, including when a verification page returns HTTP 200. Automatic FC2 queries put blocked sources into a five-minute cooldown; selecting that source alone permits a retry. An official product-not-found page means the movie is unavailable from that source and does not mark the source unhealthy. When all sources fail, the task retains each source's error. Ordinary-title provider chains also continue after a detail-fetch failure and mark a source healthy only after a complete metadata fetch succeeds.

The October 6, 2026 read-only check of a sample title, using the installed Server's proxy and legacy ordinary-title chain, obtained its title, 85-minute runtime, cover and one preview image from PPVDataBank. The cover returned HTTP 200 and decoded successfully. Javten returned HTTP 403, JavDB returned a verification page, and FC2 official reported the product missing. Browser request characteristics do not guarantee passing site verification. This check did not alter the installed Server or production database. Rebuild/restart or upgrade Server, then use **More actions → Refresh metadata** to apply this behavior to existing movies. See the [implementation record](plan/2026-10-06-fc2-metadata-reliability.md).

## User cover from curated frames

On an FC2 detail page, the cover has **Set from frames** (简体中文：**从萃取帧设置**). It lists curated frames already saved for that title, including frames from any video part. One frame opens a 2:3 crop used by the library wall; the detail image stays the whole frame. Select 2–8 frames and choose **Create collage** to preview a 4:3 detail cover and a 2:3 library card. Each has its own suggested layouts based on the frame proportions. Tap a layout thumbnail under either preview, then save both together. **Arrange manually** opens the freeform canvas and wall crop. If the title has no frames, capture them in the player first.

After a user cover is set, refreshing metadata keeps it. **Restore scraped cover** returns the scraped poster. The same stored cover is what existing cover and thumbnail URLs serve, so the wall and detail do not need a separate image path. The action is shown only for FC2 in this version. The saved cover is still one per title, not one per file. See the [implementation note](plan/2026-12-01-fc2-user-cover-from-frames.md).

## Home and movie library scrolling

Home and All Movies keep scrolling within the current page. Continuing to scroll with a mouse wheel or trackpad, or swiping on a touchscreen at either page boundary, does not switch pages. Use the “Continue to Movies” button at the bottom of Home or the sidebar Movies entry to open the movie library; use the sidebar Home entry to return. Normal scrolling, the movie library’s back-to-top button, and scroll restoration when returning from movie details remain available.

## Movie release dates

Movie details show the release date (`YYYY-MM-DD`) next to the studio below the title when available; otherwise the existing year is shown. Dates come from scraped metadata, with a manually edited release date taking priority. Use **More actions → Refresh metadata** to try to fill a missing date, or **Edit movie information** to enter it. Provider data may omit dates; Mock dates are demonstration data. See [release date display](plan/2026-09-27-movie-release-date-display.md).

## Build size monitoring

Builds allow reasonable feature growth. `bundle-policy.json` defines warning levels and generous absolute failure limits for initial JavaScript, all JavaScript, CSS, and the complete frontend output. A spike relative to the latest successful master frontend-quality job or cumulative growth since the reviewed `bundle-baseline.json` produces a warning, not a failure. Only an absolute severe limit blocks a build; named chunks no longer have individual hard caps.

Read `dist/bundle-report.md` after `pnpm build`, or the GitHub Actions job Summary and uploaded bundle-size artifact (retained for 90 days). The JSON report includes the largest files and modules for investigation. CI saves comparison snapshots only from successful master frontend-quality jobs; missing or incompatible snapshots are reported and never disable absolute limits. Limits do not increase automatically. After reviewing a fresh production Web API build, maintainers can explicitly run `pnpm bundle:baseline` and commit the reviewed baseline. This monitors frontend output, including fonts and public assets; Electron, Go, FFmpeg and installer sizes are outside its scope. See [thresholds and comparison rules](ops/2026-04-08-agent-build-and-test.md#4-前端类型检查--lint--测试--构建).

## Repository tracking policy

Git tracks source, tests, shared development standards, public guides, API contracts and release records. Keep the required fonts, licenses and sample configuration in version control.

Share sanitized [requirements](prd/requirements.csv), [plans and prototypes](plan/README.md), product designs, the [dashboard](../project-overview-dashboard.html) and [Code Atlas](reference/code-atlas.html). Use role names, relative paths and synthetic examples. Review links, screenshots and embedded report data before committing. Keep raw incident reports, private evidence and one-off reviews local.

Keep runtime data, backups, local configuration, signing material and build output out of Git. Check a new path with `git check-ignore -v -- <path>`. CI expects `git ls-files -ci --exclude-standard` to be empty. Use `git rm --cached` to stop tracking a file while preserving the current local copy. Back up private work before switching branches or updating another checkout. Earlier commits retain their contents.

---

## 1. Product

Curated is a local-first media library: a Vue 3 SPA, a Go + SQLite HTTP backend, and an Electron desktop shell. The product name is **Curated**. The repository folder and npm package may still use `jav-shadcn`. The Go module is `curated-backend`; the server entrypoint is `backend/cmd/curated`.

Current architecture is **web-first plus a minimal desktop shell**. Business APIs stay on HTTP. Electron starts or reuses the Go backend, loads the existing Web UI, hides to tray on window close, and exposes `window.javLibrary.pickDirectory()` plus a read-only `windowChrome` styling capability. Deeper IPC, mpv, and broad native bridges remain target-direction work.

Longer product and architecture writing:

- [Desktop / Server version sources and naming rules (split packaging pending)](plan/2026-09-25-desktop-server-connection-and-ssdp.md#11-2026-09-26拆分发行命名与版本规范)
- [Product design (current vs target)](product/2026-03-20-jav-libary.md)
- [Feature inventory](features/2026-05-03-feature-inventory.md)
- [Architecture and implementation](reference/architecture-and-implementation.html)
- [Project memory](reference/2026-03-20-project-memory.md)
- [Actor library design](product/2026-03-24-actor-libary.md)

### AI user tags and homepage topics

Open **AI 整理标签 / Organize tags** from the sidebar or home page to view library coverage. For one movie, use **AI 整理 / Organize with AI** in its right-click menu or detail-page **More** menu. For a selection, enter **Batch management**, select movies and choose **AI 整理**. Each entry previews the scope before you explicitly start; selected tasks accept 1–600 movies. Only one task can be active at a time. Configure and enable AI first, with read-only mode off. The task reads titles, summaries and source tags through the configured provider; it only changes **user tags**. It never writes NFO tags or NFO files. New AI topic names follow the interface language captured when the task starts (Chinese, English or Japanese), and prefer concise subject terms; changing the interface later does not rename saved tags or change a running task’s language. Simply browsing, playing or favoriting movies does not start a task. There is no automatic incremental trigger in this first version.

The panel counts **Organized**, **Unorganized**, **Needs update** and **Needs attention** movies across the active library. The main action organizes only unorganized movies; **Update changed movies** handles movies whose source title, summary or NFO tags changed, while **More → Reorganize all movies** explicitly includes already analyzed movies. No automatic model calls are triggered by the counts. Successful no-match analysis counts as organized, with a separate no-match count; vocabulary-only progress and cancelled pending items do not; skipped failures are counted separately as Needs attention. Manual user-tag edits, ratings and favorites do not invalidate source analysis. Empty scopes are rejected without creating a task. A failed statistics read disables library-scope actions and offers Reload.

Server migration `0062_movie_topic_analysis.sql` initializes per-movie analysis from historical succeeded/unresolved checkpoints with saved source fingerprints, excluding undone writes. History without a fingerprint cannot prove completion and remains unorganized. New completion records commit atomically with each successful/no-match item, including successful tasks that add no new tags. Undo removes the corresponding completion marker for restored movies while preserving a later task’s analysis and manually conflicted movies. Statistics exclude trash; restored movies recover their status. The counts and remaining-scope snapshots are computed on the Server, independently of the latest 50 history records.

Vocabulary responses now trim whitespace, deduplicate canonical names/aliases, and omit ambiguous new aliases without merging distinct subjects. Established topic ownership is preserved; ordinary user labels may still be normalized through valid aliases. Invalid definitions, too many proposals and invalid reuse mappings get one correction request, then reduce the source batch if still invalid. A single movie that still fails is skipped with its reason saved; saved vocabulary batches remain intact. Provider failures and genuine conflicts are not silently accepted. These changes require an updated Server and refreshed client; they do not modify an already installed binary.

The server stores task progress independently of the browser. Preparation now shows how many movies have been analyzed, saves each vocabulary batch and resumes it after retry/restart; classification progress and waits for the shared write quota are shown separately. Failed tasks/items show a specific reason without exposing raw provider errors. You can stop, retry failures, review per-movie evidence or undo a batch. Stop preserves committed results. Undo skips movies edited afterwards; manual exclusions take precedence on subsequent organization. Reconnecting restores status without replaying completion toasts; playback/fullscreen suppresses popups. A completed organization can be undone even if it created no visible homepage group.

Existing user labels and topic names are reuse candidates. Exact names and recorded aliases reuse directly; proposed labels are then compared against all candidate pages to reduce synonymous or redundant near-synonymous labels, while keeping distinct subjects. Ordinary user labels become topics only when chosen for the task. There is no cumulative 160-topic cap. Each proposal response is limited to 12 topics and receives bounded hints; omitted candidates are still checked during reconciliation. This adds model requests when the candidate catalog is large. The task does not globally rename or merge existing labels. Semantic decisions still depend on the configured model.

Per-movie input/output problems are isolated in both vocabulary preparation and classification. After bounded correction and smaller batches, a still-invalid single movie is saved in the problem queue and processing continues. Excessively long source text, unavailable movies and rejected per-movie writes also contribute to the task’s skipped count (a deleted movie remains visible in task history but cannot appear in the active-library queue). Completion reports classified, no-match and skipped counts. Open **View problem movies** to inspect a paginated list and reasons, follow a movie link to edit its data, or choose **Retry this movie** / **Retry problem movies** explicitly. **Leave for later** closes the list; it retains the queue and does not call the model. Default unorganized and changed-source runs exclude these movies until you explicitly select/retry them or run full reorganization. A successful or valid no-match retry clears its problem record. Network/provider outages, permission/configuration changes, invalid saved vocabulary and database checkpoint failures still pause the whole task and retain pending work.

Organization history → record’s More menu → **Delete this organization record** removes a completed, partially failed, failed, blocked or cancelled record. Cancel queued/running tasks first. Deletion persists after refresh and restart and does not require AI write permission. It keeps applied tags, movie analysis coverage and the problem queue; it does not undo organization or dismiss movie problems. The deleted record no longer offers details, retry or undo. Server migration `0065_tag_organization_history_delete.sql` retains internal task references using `deleted_at`; DELETE `/api/ai/tag-organizations/{jobId}` returns 204 (missing/deleted: 404, active: AI_ORGANIZATION_ACTIVE). Update and restart Server before using the Web API operation. Mock mode saves the deletion locally.

Migration `0063_movie_topic_issues.sql` backfills the latest unresolved failures and converts legacy source-too-long items from no-match to failed. GET `/api/ai/tag-organizations/issues?limit=25&offset=0` reads the queue; stats adds `needsAttention`, and scope `issues` snapshots that queue for explicit retry. The four main counts are mutually exclusive. Problems take precedence over a movie’s older successful analysis. Retrying a task with vocabulary failures rebuilds vocabulary for pending items only; completed items are not classified again. Opening lists and reading statistics never retries work automatically.

Progress appears beside the sidebar playback area with stage, measured progress and task count, leaving Settings accessible. Open it for the latest 50 persistent records in a compact list showing start time, movie count and status. The list scrolls within a limited height; expand a row for its result summary, or use its More menu for evidence, stop, retry or undo. Opening history and expanding summaries never call a model; evidence is fetched only when requested.

Large libraries are captured in one database transaction, so the task scope stays fixed as the library changes. Vocabulary preparation reduces source batches when needed; reconciliation pages also shrink on context overflow. Classification starts with five movies per request and reduces the batch for input/output limits or invalid evidence. If a single movie still cannot fit alongside the vocabulary, the vocabulary is also paged and validated before combining matches. Temporary provider timeouts, HTTP 408/429/5xx and network failures get at most three attempts with cancellable 1s/2s backoff. Persistent provider failures block the task with remaining movies still pending; use **Retry** after restoring the provider. Database checkpoint failures also block instead of leaving a silently running task. A service restart resumes active checkpoints; explicitly blocked/cancelled tasks require Retry. The shared write quota defaults to 10,000 writes per minute (configurable from 1 to 1,000,000); existing explicit settings are preserved. Normal batches should fit within this budget; only traffic reaching the configured threshold waits for quota. See [large-library diagnosis and tests](plan/2026-10-02-tag-organization-large-library.md) and [scope, reuse and history implementation](plan/2026-10-02-tag-organization-entry-and-history.md) for reproducible synthetic tests and their limits.

Home shows up to three topics with six representative posters each; a movie can belong to several topics. **View all** filters the movie library using user tags only. Existing recommendation feedback also applies to representative selection. Hidden topics can be restored in the organization panel. Completed changes offer an explicit refresh so existing rows do not jump while browsing. Mock uses deterministic source-tag examples and localStorage, with no model request; real persistence requires Web API mode.

Explicit topic renaming is available through `PATCH /api/library/topics/{topicId}` with `{name, expectedName}`. It preserves IDs, membership, manual decisions and undo meaning, stores a naming audit and retains the old name as an alias. Live organization tasks, stale names and label/alias conflicts reject the edit; it never merges unrelated tags. The current UI does not expose this API as an automatic rename action.

Natural-language chat initiation, automatic incremental organization, detail-page recommendations, automatic bulk topic localization/merge and real-provider classification quality acceptance remain pending. See [implementation and limitations](plan/2026-08-19-agent-user-prd.md#11-2026-10-01-实施记录代码已落地真实模型质量待验收).

### OpenCode for movie, comic and photo organization

On a connected Server, select movies and choose **AI organize** to classify tags or translate the selected titles and summaries. For comics and photo books, choose **AI metadata** on the selected books, then review the proposals in Task Center and apply or discard them. These actions use the same Server installation of OpenCode 2.4.5 and the configured AI provider as chat. Source builds need the CLI preparation described below. Restart the rebuilt Server to activate the change.

Each Server instance shares one on-demand OpenCode process across chats, background organization and individual book recognition. Organization runs up to two independent translation fields, books or movie classification batches at a time. Vocabulary building uses the previous page’s results and runs in order. Each movie batch, translation field and book starts a fresh conversation. If a book proposal fails validation, OpenCode receives one correction in that book’s conversation. Curated checks source evidence, saves progress and applies authorized changes. If Task Center reports an OpenCode engine error, check the installation on the Server and retry the task. Browser Mock mode continues to simulate organization locally.

### OpenCode Server chat

The existing chat window uses OpenCode 2.4.5 on the connected Server. Windows x64 Server builds bundle the executable and MIT license under `third_party/opencode/`. Start the Server, configure the model and enable AI in Settings. Desktop and browser clients use the same chat endpoint. The Server keeps up to four resumable chat sessions for five minutes. Cancelling a session interrupts that session. The process exits after the last active job and resumable chat release it. After cancellation, a confirmation preview, a structured answer submission, an engine expiry or a model change, the next turn restores the published transcript, card order and receipts. The configured model provider receives the question, projected history and relevant tool results, including a note when requested. The Server retains the provider credentials, proxy settings, usage reporting, library permissions and confirmation receipts.

For a source build, run `python3 scripts/release/prepare_opencode.py macos-arm64` at the repository root, substituting `windows-x64`, `linux-x64` or `linux-arm64` for that host. Then start the development Server normally. Development also accepts `CURATED_OPENCODE_BIN` as an absolute path to the pinned CLI. Release builds load the executable next to the Server under `third_party/opencode/`. A missing engine produces a chat failure; repair the Server installation and retry. The external MCP switch is independent of built-in chat.

### Agent chat follow-ups

You can talk through what you feel like watching, even with a movie page open. The assistant can respond directly and carry your preferences into a later request. For a taste analysis, the assistant explains patterns in your favorites, ratings, viewing or collection and how much the evidence supports. Ask for an example to see a movie card. When you ask for a pick or comparison, it can explain its judgment before showing the matching records.

In the same conversation, ask “How many pages does the second comic have?” after the Agent shows book cards. The Agent can use their display order to look up the selected record again. For a compound request such as “Show the movie and prepare a note saying weekend”, it can show the card and then open the write preview. A saved receipt tells a later turn which change you confirmed.

OpenCode decides the next lookup. The Server tracks failed reads, pagination and the configured per-turn tool limit. A rejected tool call returns its error to OpenCode. A 429 or temporary upstream 5xx before any output can trigger one native retry. A final text-only tool envelope reports `provider_tool_protocol`. The chat window shows model activity on the first engine token and retry progress when the engine schedules it. Published text and cards still require host validation.

### Agent prompt caching

Chat keeps base system rules and admitted history before the current page context and latest question, so navigation does not change the earlier shared prefix. Page projection and working-context compaction still preserve the current selection. Polish, title/synopsis translation and insights send source text/JSON once in a separate user message. Versions are `agent-opencode-v5` / `agent-actions-v3`. Rebuild and restart the Server to use the changes.

DeepSeek enables caching automatically. Valid reported cache counts produce Server Info logs named `AI prompt cache usage` with `promptTokens`, `promptCacheHitTokens` and, when reported, `promptCacheMissTokens`, plus run/model/version identifiers. Unknown counts are not zero, and cached tokens are not added to total usage again. Cache counts are currently logs only; the existing AI report still shows total measured usage. Divide summed hits by summed input tokens of calls with reported hits. Cold requests, eviction, compaction and model/toolset changes can reduce reuse. Code checks alone do not establish a real hit-rate improvement. See [implementation and observation limits](plan/2026-10-07-agent-prompt-cache-optimization.md) and [DeepSeek documentation](https://api-docs.deepseek.com/guides/kv_cache).

### AI prompt TXT resources

**Project convention:** all future AI Agent prompt additions and edits must use the independent TXT resources in `backend/internal/agent/prompts/` and the existing loading module. Edit the relevant TXT for an existing purpose; add a clearly named TXT and a prompts-package accessor for a new purpose. Do not introduce inline instruction text in Go/TypeScript business code or a separate Markdown/YAML prompt system. Dynamic request data, message assembly, protocol fields and hard validation remain in code.

Built-in AI prompt text lives in `backend/internal/agent/prompts/*.txt`, following OpenCode's separation of text assets and loading code. `templates.go` embeds and parses those files once; Go call sites supply bounded context and source data. The Server materializes `opencode-library.txt` and the response language in the private workspace instruction file at startup. Installed Server binaries need no external prompt directory. Editing a TXT in the source tree requires rebuilding and restarting the Server; prompts are not hot-reloaded.

| Purpose | TXT files |
|---|---|
| Chat and bounded page context | `system.txt`, `response-language.txt`, `page-context.txt`, `active-filters.txt`, `mentions.txt` |
| Topic organization | `topic-vocabulary.txt`, `topic-reuse.txt`, `topic-classification.txt` |
| Polish, display translation, insights | `polish-comment.txt`, `translate-display.txt`, `insights-narrative.txt`, `action-source.txt` |
| Memory and recovery | `memory-checkpoint.txt`, `answer-correction.txt`, `history-omitted.txt` |
| Provider connectivity probe | `provider-probe.txt` |
| Subtitle translation | `subtitle-translation.txt` |

Translation prompts explicitly scope the request to translating supplied text: no role-play, scene continuation, added details or inferred context. Display translation uses `agent-actions-v3`; subtitle translation uses `subtitle-translation-v3`. These instructions aim to reduce task misunderstanding, but do not override provider content filters; real-provider rejection-rate improvement has not been measured. After a Server rebuild/restart, an unfinished subtitle job recorded with an older prompt version cannot resume cloud work under the new prompt: the existing version guard requires a new generation. Completed translations that only need saving do not require cloud work. See the [translation prompt implementation record](plan/2026-10-02-agent-prompt-management-research.md#7-2026-10-17-翻译任务边界优化).

Templates use Go `text/template` fields such as `{{.Source}}`, `{{.Locale}}`, `{{.Kind}}` and `{{.Context}}`. Keep the required fields for each call site. Missing fields fail explicitly; inserted source text is never parsed as another template. The loader removes one final file newline and preserves other whitespace. The migration retains existing model-facing text, message roles and prompt versions; topic calls now receive their text and audit version together. Output validation, write permissions and NFO isolation remain enforced by Go.

When changing rules, update the applicable version in `system.go`, `templates.go` or `app/ai_governance.go` and review the regression expectations. From `backend/`, run `go test ./internal/agent/... ./internal/app/...`; before delivery, run `go test ./...` and `go vet ./...`. TXT assets do not add settings or HTTP endpoints. Task-level immutable prompt snapshots, independent Action versions, model-specific variants and online editing remain future work. See [source research and implementation record](plan/2026-10-02-agent-prompt-management-research.md).

### MCP over LAN

MCP 服务默认关闭。启用后，持有效令牌的本机和局域网客户端默认可使用快照保护的写入工具。在 Server 本机关闭「允许 MCP 写入」即可切换为只读，对已连接的客户端立即生效。升级时沿用已保存的写入偏好，只有缺少 `writeEnabled` 的配置采用新默认值。

1. 在运行 Curated Server 的电脑上打开「设置 → 网络与设备」，启用局域网访问。如果当前进程仍仅监听本机，请完全退出并重启 Server。
2. 在 Server 本机的「设置 → AI 助手 → MCP 服务」启用 MCP，并保存首次签发的访问令牌。已启用 MCP 的用户可沿用原令牌。若遗失，可在本机重新生成，并更新已经接入的客户端。
3. 在另一台设备上用浏览器或 Curated Desktop 直连该 Server。打开「设置 → AI 助手」，填入已保存的令牌，点击「复制 JSON」，将配置粘贴到支持 Streamable HTTP 的 MCP 客户端。

配置使用本次连接到达的服务器网卡 IP 和实际监听端口，例如 `http://192.0.2.20:8081/api/mcp`。远程输入的令牌只保留在当前页面内存中。局域网连接使用 Server 已配置的 MCP 读写权限；令牌签发、轮换和快照回滚在 Server 本机管理。关闭局域网访问会立即停止接受新的局域网 MCP 请求。

### AI settings and governance

Enable AI in Settings → AI and configure an OpenAI-compatible provider. The backend global enable switch defaults off, including after upgrading from the browser-only experimental switch. Persistent chats and edits require Web API mode and the Go backend. The current reliability implementation and remaining acceptance work are tracked in [the Agent milestone plan, section 14](plan/2026-08-19-agent-milestone-plan.md). The connectivity probe permits up to 1024 output tokens within 30 seconds, so reasoning providers have room to produce a final answer.

In **Configure model**, set **Context window (tokens)** to the total capacity offered by your provider. The default is **65,536**, with whole numbers from **32,768 to 2,097,152** supported. **Reference model preset** fills only this capacity; model ID, API URL and credentials remain independently editable. Presets include DeepSeek, MiniMax, GLM, GPT and Claude, with official source links. A relay or local deployment may expose a smaller capacity, so you can override the number. Valid changes save automatically and apply to the next chat request; Mock stores them in localStorage. The setting does not change provider protocol support.

The chat budget reserves `min(32768, floor(window / 4))` output tokens and `floor(window / 20)` safety units. The remainder is the input limit, charged conservatively at one serialized UTF-8 byte per unit until tokenizer/usage calibration is available. Recent history uses half that input budget; the message cap scales from 24 at 65,536 to at most 200. Summary input is separately bounded, and chat/summary requests send the output reserve as `max_tokens`. This policy covers Agent chat and checkpoints; standalone translation/polish actions and connectivity probes retain their existing limits. Presets and exact formulas are documented in [the context plan](plan/2026-09-21-agent-context-continuity.md#模型容量配置2026-09-21).

Use the Agent button in the top bar to open the right panel. At desktop widths (1024 CSS pixels and above), it shares the content area with the current page; drag the left divider to adjust its width, or focus the divider and use Left/Right (Shift for larger steps), Home, or End. The panel remembers its preferred width, is capped at half the content area, and scrolls independently. On narrower screens it fills the content area; closing it restores the mounted page. Closing also cancels an active response. History, page context, and mentions remain available.

Specific movie answers use references returned by the current request's queries. The server fills catalog codes, titles, actors and requested facts from the same source record, marks local/provider records, and keeps off-library results separate. Free-form movie identifiers and links are checked before publication; an invalid draft gets at most one correction, then ends with a partial result. A selected page ID needs a record read before a card can be displayed. Older `present_movies` free-text reasons are no longer shown. Sources may themselves contain incorrect metadata; this verifies record consistency, not every claim in arbitrary prose or standalone translation/polish actions.

While the model prepares an answer, the panel shows server progress instead of raw model thinking. Checked text appears once ready; cancellation or provider failure discards the unverified draft. SSE sends a heartbeat every 15 seconds, while each model call has a separate two-minute deadline. Published answers can carry source snapshots and a record-count note; reopening history preserves them without granting future tool authority. The chat first-text timing now measures the first published text. See [the implementation and validation record, section 16.6](plan/2026-08-19-agent-milestone-plan.md).

Chat continuation sends the current question. The backend keeps a recent window scaled to the configured capacity (default: up to 24 messages / approximately 22.4 KiB) plus a persistent checkpoint of older goals, constraints and progress. Older conversations are summarized forward from the beginning in bounded batches, including messages outside the latest 200 candidates. Original chat messages remain available in history; deleting a session also removes its checkpoint. Same-session requests are serialized and waiting requests can be cancelled.

During a long task, the Agent automatically organizes working context at 80% of the input budget derived from the configured context window, then continues with the latest input and a complete recent tool batch. The panel shows **Organizing conversation memory**, followed by completion or a partial-memory notice. Recognized provider context-overflow errors get at most one recovery retry. If the current input still cannot fit, shorten that input and continue in the same chat. JSON UTF-8 bytes are a conservative estimate, not measured provider tokens. Summaries are lossy historical clues; exact facts still require current tool reads, and summaries never authorize writes. Summary requests use the configured provider, contribute to measured usage when reported, and may add latency. Persistent checkpoints require Web API mode and migration 0052, applied on normal backend startup. Mock does not generate persistent model memory. See [the source research, implementation and next stages](plan/2026-09-21-agent-context-continuity.md).

Reopening a chat shows its latest 80 stored rows. Use Load earlier messages to read older pages without losing newly generated replies. New replies preserve tool evidence, failures, entity choices, and completion outcomes. Older records cannot recover evidence that was never stored. Historical editing previews are read-only; committed receipts mark known successful previews as applied, while other previews require fresh generation before confirmation.

Interrupted replies retain already-published text and restore the request to the composer; buffered drafts are discarded. Chat requests time out after 90 seconds without data; polish, translation, and narrative actions have a two-minute deadline and a Cancel control. Closing the edit dialog, changing its target, or leaving the page cancels generation. Empty terminal answers no longer leave a spinner; tool evidence remains visible. If a note, title, or summary changed after its preview, confirmation returns a conflict and leaves current data intact; regenerate the preview to continue.

On a movie detail page, the small AI icons beside the title and synopsis translate each field into the current interface language and show the result in place. Click the icon again to restore the original text. These detail-page translations are temporary previews; saving a translated display title or synopsis still uses the edit dialog's confirmation flow. The icons follow AI write-preview availability and are hidden for read-only wishlist details.

Successful confirmed writes and their receipts commit together in SQLite. Retrying an identical confirmation retrieves the original result without repeating the edit, including after a backend restart. Editors reload current data when the result is replayed. The app does not automatically retry writes; unused tickets still expire. Transient confirmation failures retain Retry; expired tickets or write conflicts require a fresh preview. Chat deletion removes that chat's receipts but does not undo its edits. Standalone Action receipts now expire under the configured retention policy. Mock mode simulates previews; durable receipt recovery requires Web API mode.

Tool calls have no default count limit (`aiGovernance.stepLimit: 0`). In Settings → AI, enable **Limit tool calls per turn** to choose 1–30, or turn it off to remove a saved limit. Existing positive settings are preserved on upgrade; changing an old limit to unlimited requires switching it off. Reaching an enabled limit stops before the next model request and displays **Partially completed**, with the specific limit reason and completed evidence retained. Network deadlines, context capacity, cancellation and write confirmation remain independent of this setting.

A write preview ends generation as **Awaiting confirmation**, not Completed. Successful confirmation changes its feedback to **Saved**; discarding it states that no changes were saved. Failed confirmation keeps the confirmation controls available for retry. When reopening history, durable receipts determine whether the changes were saved; an unconfirmed historical preview requires a new request. Older previews previously recorded as Completed are displayed using the same receipt rules. Usage records retain the original generation outcome, so Awaiting confirmation describes where generation stopped rather than the current receipt state. See [the investigation and implemented behavior](plan/2026-09-09-agent-early-completion-analysis.md).

The AI panel provides read-only mode, standard/minimal tool-result redaction, an optional per-turn tool limit (disabled by default; 1–30 when enabled), a global per-minute confirmation limit (1–60), and retention days (7–365, default 30). Changes are enforced by the backend; saving policy stops active generation. Read-only mode blocks write previews and applies, while ordinary queries and Insights remain available. Disabling AI still permits explicit provider connection tests and record inspection. Existing unused confirmation tickets are not restored or granted extra authority. The UI refreshes policy on window focus.

AI policy and model-provider fields save automatically. Switches and policy selections submit immediately; number and text fields save after a 550 ms typing pause or on blur. Each card shows saving, saved, validation or retry feedback. Writes for each group are serialized, failed drafts remain editable, and switching settings sections flushes pending valid edits. Effective AI policy changes only after the server confirms the save. Connection tests and expired-record cleanup remain explicit actions; editing settings does not trigger either. Saving fields does not reload usage or audit pages.

Usage includes chat, inline actions and connection tests, with time/channel/outcome filters and paginated recent requests and tool audit. Each request records provider kind, model, prompt version, duration, first visible text latency, model/tool calls, usage coverage and failure category. Non-streaming first-text latency is unknown. Only provider-reported token counts are summed; absent counts are unknown and incomplete coverage is labelled partially known. This panel does not estimate money or retroactively reconstruct old token counts. Invalid requests rejected before entering the App runtime are not recorded as model runs.

New statistics and tool audit store metadata without raw prompts, arguments, response text, keys, URLs or provider error bodies. Chat content still persists separately. Standard redaction hides paths in remote model tool results; minimal mode also hides titles, summaries and notes from those results. User messages, history context and explicitly submitted translation/polish text still go to the configured model. API keys remain in local configuration, not an OS credential vault.

Expired statistics, tool audit and standalone Action receipts are cleaned when records are queried or a run finishes, or by Clean expired records. Chat messages and chat-linked receipts remain until explicit session deletion. Cleanup never reverses library edits. This is access-triggered cleanup, not a scheduled background sweep; in-progress run statistics are not crash-durable. The new governance endpoints and contracts are documented in [API.md](../API.md#415b-experimental-agent实验性).

To opt into the synthetic real-provider suite, run from `backend/` in PowerShell: set `$env:CURATED_AI_EVAL_SETTINGS` to the absolute path of your configured `library-config.cfg`, then run `go test ./internal/app -run TestAILiveSynthetic -count=1 -v -timeout 20m`. This sends paid requests to that configured provider, using only temporary synthetic library data. It does not read the user's library database or register metadata/source-page tools. Unset the variable afterward with `Remove-Item Env:CURATED_AI_EVAL_SETTINGS`; normal tests skip the live suite. Do not commit configuration files or credentials. See section 14 of the milestone plan for evidence and coverage limits.

---

## 2. Quick start

Requirements: Node.js current LTS compatible with Vite 8, **pnpm**, Go `1.25.4+`.

Agent/build command conventions live in [docs/ops/2026-04-08-agent-build-and-test.md](ops/2026-04-08-agent-build-and-test.md).

### Backend

```bash
cd backend
go run ./cmd/curated
```

Development defaults: `127.0.0.1:8080` (loopback only), health name `curated-dev`.

Development binary, any OS:

```bash
pnpm backend:build:dev
```

This runs `node scripts/dev/build-backend.cjs` and writes `backend/runtime/curated-dev.exe` on Windows or `backend/runtime/curated-dev` elsewhere. It does not pass `-tags release`. Do not name a development backend `curated.exe`; that name is reserved for release builds. Electron prefers this binary and falls back to `go run ./cmd/curated` when it is absent.

### Frontend

```bash
pnpm install
pnpm dev
```

Vite usually serves `http://localhost:5173`.

### Real API vs Mock

- Copy `.env.example` to root `.env`. `VITE_USE_WEB_API=true` uses the real backend; `false` or omitting the variable keeps Mock mode.
- Restart `pnpm dev` after changing `.env`.
- Local loopback Web API development talks to `http://127.0.0.1:8080` directly; the Vite `/api` proxy remains as fallback.
- Optional `VITE_API_BASE_URL` overrides the API base. Optional `VITE_LOG_LEVEL` sets the default browser log level.

### Brand resources

Curated is the umbrella brand; Curated Server and Curated Desktop are the service and desktop client; Curated App names the Android / iOS mobile client; Curated Web is the Server-hosted browser entry. Names, Outfit typography, the existing pink mark, dark Server / Web icons and off-white Desktop / App icons are documented in [the brand guidelines](reference/curated-brand-guidelines.md). The [offline asset preview](../icon/brand/index.html) includes five wordmarks, named icons, mobile sources and font licensing; the [transparent asset preview](../icon/brand/transparent/index.html) shows all five wordmarks and the shared mark without an icon background. Generate both with `python scripts/dev/generate-brand-assets.py` after installing Pillow, fonttools and brotli. This resource pack does not imply mobile integration or release.

### Electron

On macOS, use the button next to the red, yellow and green window controls to collapse or expand the sidebar. The button stays in place as the sidebar below it shrinks to a column of icons. Drag the empty space in the top bar to move the window. Below 1024px, use the menu button to open the navigation drawer. See [window chrome notes](plan/2026-09-26-macos-integrated-titlebar.md).

Server uses a dark `#141826` icon background; Desktop uses soft cool off-white `#F5F6F8`. Both keep the same central pink artwork. Desktop windows, trays and Windows installer shortcuts use the off-white assets; the Server tray, installer and Web favicon keep the dark assets. Regenerate Desktop assets with `python scripts/dev/generate-desktop-icon.py` (Pillow required).

Finder and the Dock share the macOS bundle icon compiled from `icon/curated.icon`. After changing the mark or icon, run `sh scripts/release/macos/generate-dock-icon.sh` on a Mac with Icon Composer in the selected Xcode. This refreshes the foreground and exports a 1024 px PNG for Electron development and older build tools. Fully quit and reopen the development app to see the change. Installed apps need an updated bundle. See [the icon guide](../icon/README.md) and [the implementation record](plan/2026-04-13-desktop-icon-sync-plan.md).

```powershell
pnpm dev:electron
```

`pnpm dev:electron` builds `electron-dist/` and opens the Curated window. It starts or reuses the Go backend on `127.0.0.1:8080` and Vite. Build the dev backend first with `pnpm backend:build:dev` when you want the `backend/runtime` binary; otherwise Electron runs `go run`. Packaged releases install `Curated.exe` as the Electron shell and run the bundled Go backend from `resources/app/curated.exe` on `http://127.0.0.1:8081`.

---

<a id="library-upgrade"></a>

## Logical library upgrade (development branch)

This branch adds one compatibility library for all existing movie folders. You do not need to move media, rescan or recreate your collection. Optional local libraries have a separate index in the same database. Use isolated test data until upgrade validation is complete. [Architecture and acceptance plan](plan/2026-07-18-curated-compliance-and-metadata-source-decoupling.md#architecture-plan).

When an existing database needs migration, Server estimates snapshot space on the same volume and rehearses the upgrade on a copy. It keeps the pre-upgrade SQLite snapshot in `curated-before-upgrade-*/database.sqlite` beside the database. Allow additional room for temporary files. The snapshot contains private library data. Protect it as carefully as the original. The same private directory now retains copies of the explicitly selected Server configuration, library settings and existing Server identity when present. These may contain private credentials. Keep them on the original host. The upgrade snapshot excludes media, sidecar files and Desktop profiles. Keep a separate backup of those files and a verified `.curated-backup` package. The raw SQLite snapshot cannot be imported through the package restore screen.

If a preflight fails, check the selected data root, available space and version history. Stop Server before any recovery, preserve the original database and its WAL files as a set, and retry after resolving the failure. Do not overwrite a newer database with the retained snapshot. This would discard edits made after the upgrade. Restore preflight blocks an older or divergent schema over an existing database. Use a separate empty database and isolated configuration root to inspect old backups. Same-schema manual restores still replace data and retain rollback files. A missing explicit configuration, invalid Server identity or missing database with existing identity or journal files blocks startup. Reconnect the original volume and verify paths before retrying. Recovery after application startup failure still requires separate validation.

<a id="library-views"></a>

### All library and custom libraries (development branch)

On the Server computer, open the Web API interface. **All library** at the top of the sidebar shows all available sources, including folders added later. A new window or refresh starts here. On a phone, open the navigation drawer first.

1. Open **Settings → Media Manager → Storage Directories**. Choose **Add path** and select one media type per directory. Video covers movies and ordinary videos. Anime and Series use the same episode grouping. Comic and Photo use the image readers. Adding the first folder makes that type available in All library. Register as many distinct folders of each type as you need. New registrations cannot nest different media types inside one another. Existing registrations are retained on upgrade.
2. Open **Settings → Media Manager → Library Manager** or use the icon at the top right of the sidebar library menu. Choose **New library**, enter a name, select folders by category and choose **Save**. The same folder can appear in any number of libraries. Saving keeps you on the management page. The current library is marked there. Deleting it returns the selection to **All library**. Files, scans, favorites, ratings and progress remain shared. Relocating a local folder through Settings preserves its selections.
3. Switch libraries from the sidebar. Home shows a preview of each available media type. Movie search, watch history and book lists follow the current selection. Use the local movie page for series, local search and per-file resume. A movie with parts in two folders appears in either selection as one title.

These selections control browsing. Anyone able to browse the original sources can still see them in All library. Global settings, direct media links and background tasks retain their existing access rules. Global actor, trash, wishlist, capture and insights navigation remains in All library. Remote and Mock clients retain their original navigation. The active selection is local to the window. The saved definitions live in SQLite and survive a restart. [API](../API.md#library-views)

<a id="local-movie-libraries"></a>

### Local movie and series sources on the Server host

1. In Web API mode on the Server computer, open **Settings → Media Manager → Storage Directories**. Add a directory of type **Anime** or **Series**, or choose **Video** and select **Use a read-only local index by filename**. Leaving this option off uses the existing movie scanner.
2. Enter an absolute directory path and an optional name. Under **Scan settings**, choose **Keep filename** for home videos or **Title (Year)** for names like `Holiday (2020).webm`. New local directories must exist and cannot overlap registered scan folders. Use the directory menu to edit settings. Older sources with several directories share scan actions, names and policies. Each directory can have its own Video, Anime or Series type and can be selected independently in Library Manager. Changing the type keeps folder references and playback progress intact.
3. Optionally enable **Read matching NFO files** or **Read matching posters and subtitles** for this source. Save, then choose **Scan**. Scan again after changing the identification rule, changing only a companion file or reconnecting storage.
4. Open the source in the sidebar or choose **Browse** in Settings. With two or more local sources, **All local videos** shows the source of each movie and excludes the original movie library. Search by title or external ID, filter by **Favorites** or **Continue watching**, and edit a title or rating in the player. Changes live in SQLite. Files remain untouched.

**NFO files.** For `Holiday (2020).webm`, place `Holiday (2020).nfo` in the same folder. Curated reads regular files up to 1 MiB with a `movie` XML root. It uses `title`, `year` and the first valid `uniqueid` with type `imdb`, `tmdb` or `tvdb`. It ignores linked files and does not fetch URLs. A title you edit takes precedence. Turning the option off and saving immediately removes imported fields from the current library, even if storage is offline and the configured paths stay the same. Your edits and watch history remain.

**Posters and subtitles.** Place `Holiday (2020).jpg` and `Holiday (2020).srt` beside the video. Scan to index them. The first matching poster extension wins in the order `.jpg`, `.jpeg`, `.png`. For subtitles, you can also add `Holiday (2020).en.vtt` or `Holiday (2020).zh-CN.srt`. Unlabelled tracks come first, followed by language tags in alphabetical order. For the same tag, `.vtt` precedes `.srt`. The player accepts up to eight tracks and 8 MiB of subtitle text in total. Use regular files, up to 10 MiB for a poster or 2 MiB for a UTF-8 subtitle. Select a language or turn subtitles off in the video controls. Revoking access clears the index and blocks new requests. Content already loaded in a player may remain visible until closed.

**Parts and episodes.** Keep `Forest.CD1.webm` and `Forest.CD2.webm` together, or use `Forest - Part 1.webm` and `Forest - Part 2.webm`. For a series, use `Trip.S01E01.webm` and `Trip.S02E03.webm` in one folder, or `Trip/Season 01/Trip.S01E01.webm` and `Trip/Season 02/Trip.S02E03.webm` under one library root. Season numbers in folder and file names must agree. Matching uses the exact title prefix and the same parent folder. Repeated numbers disable grouping. Choose **Series** and expand a title to see progress by season and episode. **Continue watching** inside a series opens the first partially watched episode in sequence. You can also switch files below the video. Each file keeps its own progress. Finishing a video records its duration as its position.

**External player.** With native playback enabled in playback settings, expand **External player** and choose **Open player**. Curated pauses the browser and opens the verified original on the Server computer. A supported preset such as mpv can resume from the saved position. External applications control their own subtitle discovery and history, can access adjacent files and do not report progress back to this library. Only use a trusted player.

**Optional online lookup.** Enable **Allow manual Wikidata lookups** for the library and save. In the player, expand **Link a Wikidata item**, enter a public item ID such as `Q25188`, and choose **Look up online and save**. The Server sends that ID, language preferences and fixed API parameters to [Wikidata](https://www.wikidata.org/wiki/Wikidata:Data_access). The service can see the connection address. No filename, library path, stored movie ID or watch history is sent. Scans and directory watching stay offline. Titles use your edit first, then NFO, Wikidata and finally the filename. **Unlink item** removes one association. Disabling the library option cancels pending requests and clears its Wikidata titles, descriptions and IDs in the current database. Older backups retain their original contents.

**Moving files.** If you indexed files on development migration `0075`, scan them at their original paths once after upgrading, before renaming them. A scan can keep the same entry, favorites, edits and progress after a move within the same library and volume when the file identity matches uniquely. Cross-volume copies, changes to file size or modification time, and ambiguous hard links can produce separate entries. Missing files retain their records. If a move would overwrite an offline entry, the scan rolls back. Resolve the path conflict and scan again.

**Unexpected replacements.** If the stored file identity changes, Curated blocks the original stream and companion files. During a scan, an entry with a title edit, favorite, rating, playback data or Wikidata link stays intact and the scan reports partial completion. Rename the replacement and restore the original or relink the missing original. An untouched scan result can receive a new ID. Identity checks use filesystem metadata and cannot detect every in-place edit.

**Relocate whole folders.** First copy or move the files yourself, preserving all relative paths. Keep the old paths configured but disconnect the original folders. Before adding or scanning the replacements, choose **Relocate folders** next to the library in Settings. Fill in one or more new absolute paths, leaving unchanged folders blank. Choose **Preview relocation**, verify the files independently and check the paths and count. Matching sizes do not establish identical content. Choose **Confirm relocation**, then scan again to refresh local metadata. If a required video is missing, has unknown identity or changes after preview, the batch is rejected. A successful change keeps the existing IDs, permissions and personal data. To reverse it, disconnect the new folders and repeat with the original locations.

**Recover a single move to another drive.** Add the new folder to the same library, keeping the old folder configured. Scan before playing or editing the replacement. A missing root produces a partial scan and keeps its entries. Open the unavailable original, expand **Relink a moved video**, enter the full path to the new file, and choose **Review paths**. Check that both paths refer to the same video before confirming. The size check alone cannot prove that. The original ID, edits, favorites and progress survive. The newly scanned index entry is merged. Curated refuses to merge a target with edits, a Wikidata link, a rating, a favorite or playback data. To return to the original location, move the file back outside Curated, rescan and repeat in reverse. Rescan after reconnecting a drive to restart watching.

In-page playback supports formats your browser can play directly. It does not use the legacy provider, uploader, AI tools or file organizer. Only empty libraries and unindexed roots can be removed. Portable backups include all library indexes and preferences together. Protect these packages and back up the original media separately. See [HTTP contracts](../API.md#local-library-api).

## 3. Backup, restore, and path migration

In Web API mode on the Server machine, open Settings → Maintenance & backup. The page starts with backup, followed by library health checks and manual rescanning. Enter a destination folder and choose **Back up now**: Curated generates a timestamped filename, creates the package, checks it automatically and shows the saved file path. After successful creation, the directory is remembered as `backupDirectory`. Desktop offers its native folder picker; browsers can paste a different full Server-local path. Without a saved preference, Server supplies a default: Windows release `%LOCALAPPDATA%\Curated\backups`, macOS release `~/Library/Application Support/Curated/backups`, Linux release `$XDG_DATA_HOME/curated/backups` (fallback `~/.local/share/curated/backups`). `CURATED_DATA_DIR` redirects the release default to `<data-root>/backups`; development uses the absolute `backend/runtime/backups` path. Existing custom preferences win. Reading settings does not create a directory or persist the default; creating the first backup creates the directory. Clearing the stored `backupDirectory` restores default resolution.

Expand **Restore from a backup**. Its read-only file field defaults to the last created or successfully inspected package remembered by this client (scoped to Server origin). Without that record, Server finds the newest `.curated-backup` in the configured backup directory and its `imports` subfolder. Nothing is selected if neither exists. Click **Choose file** to open the normal file picker, then **Check backup and continue**. Selecting or cancelling alone does not upload or run a check. Creating a backup automatically selects its path for recovery.

Browsers cannot expose a selected file's original absolute path: before checking, the field shows its filename. On checking, the selected file is streamed to Server (up to 8 GiB); packages passing verification are retained under `<backupDirectory>/imports/import-*.curated-backup`, and the field changes to that Server path. Invalid and failed uploads are removed. A valid package blocked by compatibility or disk capacity is retained so it can be checked again. Imports are deliberate retained copies, not temporary files scheduled for deletion; repeated imports create separate copies. Existing Server paths use the JSON preflight endpoint directly without reuploading.

The destination field, native folder picker when available and **Back up now** share a row. The recovery file field, **Choose file** and **Check backup and continue** also share a row on desktop and wrap on narrow screens. Checking verifies the package and restore requirements; changing files or retrying clears previous results. A passed check shows the target database and offline steps, and does **not** mean data has been restored. Open this guide before quitting Server. See the [maintenance workflow record](plan/2026-09-06-maintenance-ui-alignment.md).

API: `GET /api/maintenance/backups/latest` returns `{ backupPath }` (empty when absent). `POST /api/maintenance/backups/inspect-file` accepts exactly one multipart field `file`, returning `{ backupPath, preflight }`; `backupPath` is empty when verification fails. Both endpoints require the existing PIN/session protection and direct Server-local management access. No upload filename is used as a Server path and no online database replacement is exposed.

Run maintenance from `backend/`. Add `-config path/to/config.json` when the database path comes from a custom main config.

```powershell
go run ./cmd/curated -maintenance backup-create -backup-path C:\Backups\curated.curated-backup
go run ./cmd/curated -maintenance backup-verify -backup-path C:\Backups\curated.curated-backup
go run ./cmd/curated -maintenance backup-preflight -backup-path C:\Backups\curated.curated-backup
```

Restore is offline: keep the backup path, consider backing up the current library, pause playback/tasks, and fully quit **Curated Server from its tray**. Closing the Desktop window alone does not stop Server. Review a successful preflight, then confirm:

```powershell
go run ./cmd/curated -maintenance backup-restore -backup-path C:\Backups\curated.curated-backup -confirm-restore
```

For an installed Windows Server, run the equivalent command from its installation directory in PowerShell:

```powershell
.\curated.exe -maintenance backup-restore -backup-path 'C:\Backups\curated.curated-backup' -confirm-restore
```

Use the same data directory, environment and custom `-config` as the running Server. Confirm that the preflight target matches the database you intend to restore; do not assume a different working directory or configuration uses the same database. Restart Server after the command succeeds.

A backup is **one `.curated-backup` file**, internally a ZIP archive (current format version 2). It contains `manifest.json`, `database/curated.db`, optional `config/library-config.cfg` and managed `assets/wishlist/` originals/thumbnails. The manifest records the application version, database migrations, file sizes and SHA-256 checksums. It is not just a loose database file.

| Content | Included in the current package? |
| --- | --- |
| Movie metadata, favorites, ratings, comments, viewing history and playback progress | Yes, in the database snapshot. External media/asset paths are records, not copies of those files. |
| Static curated frames | Yes: original image BLOB, thumbnail BLOB, capture time, tags and associated metadata. |
| Curated-frame GIF / MP4 / WebM motion files and separately exported captures | No. Motion metadata is in the database, but external artifacts/exports are not collected. |
| Wishlist | Yes: records, metadata and managed originals/thumbnails; an arbitrary external file or remote URL alone is not archived. |
| Movie posters, previews/screenshots and actor-avatar files | No. Database references are preserved, but files outside the database/wishlist asset set are not copied. |
| Comic / photo library | Indexes, tags, favorites, ratings, comments and reading/viewing progress are included. Comic ZIP/CBZ archives, photo originals and page/cover caches are not. |
| Movie / audio / other media originals | No. |
| Settings | `library-config.cfg` when present. This is not a whole-machine export of custom main config JSON, Desktop connection profiles, browser localStorage or browser IndexedDB. |

This describes real Server / Web API storage. Static captures saved only in Mock-mode browser IndexedDB are not part of a Server backup. External files must still exist at their recorded locations, or be separately restored/rebound; a valid package does not imply every referenced media or image file is inside it. Verification runs SHA-256 checks plus SQLite `quick_check` / `foreign_key_check`. Restore rejects future migrations and insufficient disk space, replaces files atomically, and keeps `.pre-restore-*` rollback copies.

When a drive letter or library root changes, plan first:

```powershell
go run ./cmd/curated -maintenance path-migrate-plan -path-from D:\Media -path-to E:\Media
```

Apply requires a new backup destination and explicit confirmation:

```powershell
go run ./cmd/curated -maintenance path-migrate-apply -path-from D:\Media -path-to E:\Media -backup-path D:\Backups\before-path-migration.curated-backup -confirm-path-migration
```

Matching is path-segment aware. The whitelist is `library_paths.path`, `movies.location`, `scan_items.path`, `media_assets.local_path`, `actors.avatar_local_path`, `library_path_storage_bindings.root_path`, and `app_update_status.downloaded_file_path`. Conflicts, wrong target types, and missing targets block apply unless `-allow-missing-paths` is used as an explicit override.

---

## 4. Configuration

Runtime config is split between frontend environment variables and backend JSON.

Movie library paths are stored in SQLite and managed in Settings → Media Manager → Storage Directories. The main runtime config's `libraryPaths` only seeds a fresh database once; it does not refill a list emptied by the user. Migration `0056` preserves existing installations' path lists, including empty lists. Scans without explicit paths use only the stored list. If an older version already restored deleted paths, remove those paths again after starting the updated backend; subsequent restarts keep them removed.

Library-level settings live in `config/library-config.cfg` and are merged on startup. `PATCH /api/settings` writes them atomically. Release packaging copies only the tracked `config/library-config.example.cfg`; the machine-specific file is never shipped.

Common keys:

- `organizeLibrary`
- `metadataMovieProvider` / `metadataMovieStrategy`
- `defaultImportLibraryPathId`
- `backupDirectory` (directory only)
- `autoLibraryWatch`
- `autoActorProfileScrape`
- `autoDownloadUpdates`
- `launchAtLogin`
- `lanEnabled` (Settings → Network & devices; PIN optional; full quit to rebind)
- `curatedFrameExportFormat` (`jpg` / `webp` / `png`)
- `curatedFrameExportMode` (`raw` / `watermarked`)
- `proxy`
- backend log directory, retention, and level

Server logs always use the application default directory: release uses `LOCALAPPDATA\Curated\logs`, development uses `backend/runtime/logs`. Legacy `logDir` overrides are ignored; existing files stay in their old locations. See [Server logging](#server-logging).

Development and release builds default to loopback `127.0.0.1:8080` and `127.0.0.1:8081`. Settings → Network & devices can persist `"lanEnabled": true` in `library-config.cfg`; the next full restart binds `0.0.0.0` on the same port. A non-loopback `httpAddr` in the main runtime JSON still requires `"lanEnabled": true`. PIN lock is independent of LAN access. CORS allows same-origin, loopback development origins, and exact `corsAllowedOrigins`.

Library organization details: [docs/reference/2026-03-21-library-organize.md](reference/2026-03-21-library-organize.md).

---

## 5. Features (summary)

The complete shipped/target catalog is [docs/features/2026-05-03-feature-inventory.md](features/2026-05-03-feature-inventory.md). Short groups:

| Area | What is in the current app |
| --- | --- |
| Library | Virtualized poster grid, search, multi-select tags (user + INFO, AND), multi-select actors (AND) and studios (OR), Saved Views, favorites, trash/restore, comments, multi-root paths, fsnotify auto-scan |
| Scan / metadata | Manual and watched scans, metatube scraping, provider strategies and health, auto actor-profile scrape, Library Health and bounded repairs |
| Import | Drag/drop and folder import, resumable chunked upload, restart recovery, storage-presence checks |
| Playback | HTML5 Range streaming, resume, HLS remux/transcode sessions, bundled `hls.js/light`, optional native-player handoff, daily watch-time |
| Actors | Browse, profile, tags, links, avatar cache, scrape, canonical aliases, audited merge |
| Curated frames | Queued captures with preview/retry/undo, source-file frames, cursor browsing, JPG/WebP/PNG/ZIP export and GIF/MP4/WebM motion |
| Homepage / insights | Daily recommendations with reason codes and local feedback; Personal Insights ranges and actor/studio/tag breakdowns |
| Security | Optional PIN App Lock, HTTP-only sessions, trusted-forever devices, idle lock, Settings LAN access toggle |
| Desktop | Electron tray shell, Windows installer/portable, FFmpeg bundle, GitHub update check |

On the homepage, the “Continue to Movies” button below the recent, recommendation, and continue-watching sections opens the Movies library. The library slides up over the homepage and starts at the top; the sidebar selection follows the Movies route. The button supports mouse, touch, and keyboard use. Scrolling at page boundaries keeps the current page open. The former Taste Radar section is no longer shown.

In the web player, **D** steps backward and **F** steps forward while pausing playback. Use the fullscreen button to toggle fullscreen. Frame duration comes from stream metadata or media-timestamp measurements; when neither is available, the player uses a 30fps estimate.

### Actor details and captured frames

The actor profile card, filmography heading, movies, and **Curated Frames** share one scroll area; the profile card scrolls with the content. **Curated Frames** appears after the filmography as a flat responsive grid matching the frame library, without an enclosing card. Choose **Curated Frames** on the actor profile card to jump to that section. It filters by the resolved actor name, loads 12 frames per page, and uses the same cards and full detail dialog as the frame library, including actor-specific export context. The section remains available when the filmography is empty. See [actor-page implementation](plan/2026-07-04-actor-page-and-tag-visibility-plan.md).

### Automatically fill missing actor photos

Turn on **Settings → Metadata → Auto-scrape actor profiles** to look up missing photos. The switch is off by default. Curated checks actors after a successful movie scrape and checks the existing library as soon as you enable the switch. If it is already on when Server starts, the first check runs after about 20 seconds. Subsequent checks run every 15 minutes for up to 50 actors, starting with those in the most movies.

A biography alone does not prevent a lookup. Curated skips actors with a saved photo URL or local photo path and keeps existing profile details when it fills gaps. A provider may have no photo available. In the same Server session, background checks wait 24 hours before retrying that actor. A new movie scrape or manual refresh can retry sooner.

### Merging duplicate actors

Open an actor’s detail page and choose **Merge actors**. Search an existing actor by name or alias, select which actor to keep, then preview the result. The preview shows the final display name, aliases, movie union, tags and profile values. Choose a photo and profile source as complete groups when they conflict; other differing profile values are selected individually. Changing the actor or retained identity clears the previous preview and choices.

Confirming preserves movie files and migrates associations to the retained actor. Old names continue to resolve to that actor. If data changes, preview again before confirming. More than 16 merged links requires removing unnecessary links in the actor profiles first. A successful merge with a failed movie-list refresh shows a warning: reload the page instead of repeating the merge. Web API mode persists to SQLite; Mock mode uses localStorage. Individual undo, standalone name/alias editing, and a merge-history screen are not yet provided.

### Curated capture and inspection

Use the capture shortcut or the visible Capture button to save the current displayed frame. A small preview shows the captured media time, saving state and final receipt; successive captures share a bounded queue (four retained jobs, 128 MiB admission budget, one upload at a time). A failed item remains available for retry or original download for up to three minutes; successful receipts expire after twelve seconds. Undo removes the library entry, not an already downloaded external file. Directory export failure is reported separately and can be retried.

4K PNG encoding uses a Worker when supported, with a frozen-canvas fallback. Original images remain PNG by default. If an image exceeds the 12 MiB upload limit, explicitly choose a JPEG copy or download the original. Source frame is available in Web API mode and reads the original file at the absolute media time; HLS/browser color conversion and variable frame rates may produce a different image from the displayed stream. It uses the same save receipt after extraction.

Hold the shortcut to record a clip, or use the visible GIF/MP4/WebM action and press it again to finish. Choose the format in the adjacent menu. Media time determines duration; pause ends recording and seek cancels it. Clips are 0.4–6 seconds; the processing panel supports cancellation. If task status cannot be retrieved or processing times out, the panel shows an error and closes automatically; check Curated Frames later because the server task may still finish. GIF uses a palette, while MP4/WebM offer smaller playable files. Cancelling a clip preserves its static frame.

The frame library loads originals only for the current and adjacent detail slides. Use 100% to inspect pixels and Fit image to return. Time-nearby badges can still help locate captures from the same movie for manual review. Offscreen card rows unload while retaining layout placeholders and keyboard entry points.

Movie details also show a **Curated Frames** section below the preview gallery, scoped to that movie and ordered by capture time (newest first). It loads 12 thumbnails at a time; **Load more** appends the next page. Cards and the complete frame detail dialog are shared with the frame library: inspect originals at 100%, navigate with buttons or arrow keys, edit tags, preview motion, export, play from the captured time, or delete with confirmation. Navigation in movie details stays within that movie's loaded frames. Tag autosave keeps the dialog open; the list refreshes after closing. Empty and failed states appear in the section, with retry preserving already loaded frames. This works with both Server storage and Mock IndexedDB, subject to the same export availability as the frame library; metadata-only wishlist details omit the section. See [implementation and checks](plan/2026-10-01-movie-detail-curated-frames.md).

Web frames remain in SQLite; migration 0045 adds stable ordering indexes. Mock IndexedDB upgrades to version 2 and moves full image blobs into a separate store transactionally; frame metadata and directory handles remain available. Measurements and implementation decisions are in [the curated-frame review](plan/2026-04-11-curated-frames-review.md#12-2026-09-06-实施记录与验证).

### Picture-in-picture across pages

Open picture-in-picture after the video has loaded, using the player button or **P**. Unsupported browsers hide the entry; native failures give a short reason and retry guidance. Requests are serialized and holding P does not repeatedly toggle the window.

While the native window is open, browsing other Curated pages retains the same video and HLS session. The existing sidebar playback card shows picture-in-picture status, progress, return, play/pause and stop controls; there is no separate floating status panel. The collapsed sidebar keeps icon controls, and narrow screens expose them in the navigation drawer. The header orders play/pause, stop, then return. Returning from the sidebar closes PiP after reaching the player page and reuses the active player at its current position and playing/paused state; an explicit frame-time link can seek within that same instance. Playback hotkeys are disabled on other pages, and the playlist keeps its original browsing context.

Closing PiP while browsing, pressing Stop, locking the app, switching to another movie, or replacing the server renderer stops and releases the old player. Without PiP, leaving the player stops playback as before. A background movie ending does not navigate away from your current page or automatically open the next movie. Browser/desktop native-window capabilities still vary by platform. See [implementation and verification](plan/2026-10-01-picture-in-picture-audit-and-optimization.md).

### Playback recovery

Settings → Playback shows hardware acceleration, encoder selection, HLS enablement, test-only forced HLS, and the FFmpeg command only for a verified Server-local Web or Desktop connection (and Mock). Remote or unverified connections keep the everyday native-player and seek-step preferences. Saving from that reduced view omits the hidden infrastructure fields and backend native-player command. Existing preference storage remains unchanged; this is a UI/save-payload boundary, not a new HTTP authorization rule. Locality requires both the request-local health signal and the actual API/Desktop target; older or unreachable servers default to the reduced view.

Opening a curated frame passes its requested position into the first playback request. Each HLS playback session is independent, so opening the same movie on another device keeps the first device's session intact. A failed replacement can return to the previous stream until the replacement's first frame data arrives.

HLS network and media failures get bounded recovery attempts before reporting an error; use the play button to retry after recovery is exhausted. An expired session is recreated at the current position. Short seeks wait at most four seconds for encoding to catch up, with the decision based on encoder speed. Hardware HLS startup (AMF/NVENC/QSV/VideoToolbox) returns once the initialization file and first complete, published segment are available, so browser downloads overlap subsequent encoding. The player targets four seconds of contiguous downloaded playback ahead, waiting at most two additional seconds. Software transcode retains its four-segment server prebuffer (up to twelve additional seconds); software, remux and unknown profiles retain the eight-second / four-second client buffer policy. Both client targets account for playback speed and remaining movie duration. Smaller hardware startup buffers reduce waiting but provide less protection against slow encoders or network stalls; sustained encoding below playback speed still requires fixing the encoding or I/O bottleneck.

FFmpeg is paced and suspended/resumed when it runs far ahead of requested segments. Windows controls the actual FFmpeg child (including resolving Scoop shims); supported Unix builds use stop/continue signals. Unsupported process control falls back to paced input. Long event playlists still retain generated segments until session cleanup; per-byte cache quotas and on-demand VOD remain future work. Review and implementation evidence: [playback audit](plan/2026-08-16-playback-pipeline-capability-and-performance-audit.md).

---

## 6. API

Curated exposes a Go HTTP API under `/api`. The full public reference is [`API.md`](../API.md).

Contract and task design:

- [Backend contract constraints](reference/2026-03-21-backend-contract-constraints.md)
- [Go coding standards](reference/2026-03-21-backend-go-standards.md)
- [Task constraints](reference/2026-03-21-backend-task-constraints.md)

Frontend types live in `src/api/types.ts`; HTTP wrappers in `src/api/endpoints.ts`. Views should go through `useLibraryService()`, not concrete Web/Mock adapters.

---

## 7. Repository layout

```text
.
├── src/                    # Vue SPA
├── backend/                # Go module curated-backend
│   ├── cmd/curated/
│   └── internal/
├── config/                 # Library-level runtime config (stays at repo root)
├── docs/                   # This handbook, plus reference / product / ops / plan / prd
├── electron/               # Desktop shell MVP
├── icon/                   # Brand source assets (wordmark / appicon / mark)
└── package.json
```

Root-directory policy:

- `videos_test/` stays at the repo root as local test fixtures.
- `config/` stays at the repo root; do not merge it into `backend/internal/config`.
- `backend/runtime/` is the allowed development runtime output.
- Prefer `.workspace/` for new local scratch.
- Do not create Go build caches inside the repository.

---

## 8. Release and packaging

New releases use one batch titled **Curated YYYYMMDD**, then **Curated YYYYMMDD-2**, **-3**, etc. for later batches on the same Beijing date. A batch contains Server, Desktop, or both independent packages; no new Full is built. Component SemVer and installation identities remain independent.

**Prepare from committed source:** run `pnpm release:prepare` to inspect the proposed batch, then `pnpm release:prepare --write` to write the component versions, `scripts/release/batches/<tag>.json` and `docs/release-notes/<tag>.md`. Review the proposed component scope and edit the generated commit-summary notes into user-facing changes before committing. The planner compares each module with its own last published `sourceCommit`, defaults to patch increments, and supports explicit `--server-bump minor` / `--desktop-bump major`. Documentation, tests and CI-only changes do not allocate versions. Shared/unknown runtime or packaging inputs conservatively affect both modules; review their scope. No changes produces no batch. Preparation requires a clean checkout, reads remote tags/channels, and never creates a tag or publishes.

Source versions remain `backend/internal/version/server.json` and `scripts/release/versions/desktop.json`. Only changed components advance; unchanged components keep their version, original packages and channel. The manifest pins both baselines, selected modules, before/after versions and input digests. CD rejects changed source inputs, stale channel baselines, missing platforms and inconsistent Notes. Both rows must be present in Notes; both may now be Updated. See [the notes format](release-notes/README.md).

After reviewing and committing the prepared files, explicitly create/push the printed immutable tag to trigger `.github/workflows/cd-release.yml` (**CD - Curated release batch**). Ordinary tags are `release-YYYYMMDD[-N]`; the first Server bridge uses `server-v<version>` so already-installed Servers can download it. Its visible title still uses the date, and it can include Desktop in the same Release. Tags are never moved. A rerun of the same source reuses the same batch/version. Changed source requires a new batch; unshipped versions can be proposed again, but already published package versions cannot be replaced. The initial bridge tag still reserves its Server version; a failed bridge tag must not be moved or reused for different source.

| Package | Contents |
| --- | --- |
| `Curated-Server-Setup-<version>-windows-x64.exe` | Independent Server installer, hosted Web UI and FFmpeg |
| `Curated-Desktop-Setup-<version>-windows-x64.exe` | Independent Desktop client installer |
| `Curated-Server-<version>-windows-x64.zip` | Server standalone runtime |
| `Curated-Desktop-<version>-windows-x64.zip` | Desktop standalone runtime |
| `Curated-Desktop-<version>-macos-arm64.dmg` / `.zip` | Apple Silicon Desktop client; ad-hoc signed, not Apple notarized |

Independent installers retain `Curated.Server` / `Curated.Desktop` identities, per-user directories and separate uninstall entries. Server runs in the signed-in user's tray; launch **Curated Server** to manage it and **Curated Desktop** for the client. Exiting Desktop leaves Server running. Uninstalling programs preserves Server data and Desktop connections. A new local setup installs both independent packages; remote clients need only Desktop.

CD runs CI on the immutable tag commit, Windows installer/lifecycle/upgrade checks and, when Desktop is selected, macOS packaging/startup/upgrade checks. It packages only selected components and requires every selected platform before exposing one public Release. Manual runs default to draft. Public assets are immutable; failed builds leave channels unchanged.

**Downloads, Latest and legacy migration:** once a dated batch has been published, Latest selects the greatest date/sequence (numeric suffix ordering). Until then it retains the historical Full fallback. Each Release links unchanged components to their preceding packages. Old all-in-one users still use the explicit [Full 1.7.3 migration package](https://github.com/yepHiu/Curated/releases/tag/full-v1.7.3), then update independent components. Latest is not an update feed.

**About & Updates:** Desktop reads `release-channels/desktop.json`; the new Server reads `release-channels/server-v2.json`. Each compares its own numeric version and selects its exact platform/architecture installer, regardless of Release title or which component appears in the newest batch. A Server-only batch leaves Desktop's feed pointing to its last package. Local checks retain independent results; remote Server update actions remain blocked. Desktop still opens the official download for manual installation.

**Server upgrade bridge:** before the first Server v2 feed exists, the planner uses a Server-prefixed bridge tag. Publication advances both `server.json` and `server-v2.json` to that verified Server installer in one channel commit. Later batches update only `server-v2.json`; `server.json` stays permanently pinned to the bridge, so old users can upgrade even after missing several releases. The bridge binary reads the v2 feed and accepts date tags while still validating the official repository, component, filename, SemVer and digest. This source change does not itself publish the bridge or change live feeds.

Only the publish job has `contents:write`. It verifies uploaded GitHub digests, publishes the release, then advances component manifests with a fast-forward Git Data API update. The initial channel branch is an orphan commit containing only manifests, so it does not require workflow-writing permission. If channel advancement fails after publication, the recovery workflow recognizes the public release and updates only channels; it never modifies public assets. Alternatively, download the preserved `component-release-<tag>-<attempt>` Actions artifact into `.workspace/component-cd`, check out the exact tag, and run `python scripts/release/component_cd.py channels --tag <tag>` with `GH_TOKEN` and `GITHUB_REPOSITORY` configured. This recovery verifies public assets and never rebuilds or overwrites the release. Normal failed draft builds may be retried from the same immutable tag. If the build gates succeeded but final publication failed, **CD - Recover verified release** accepts the original failed run ID and draft/publish mode, checks those gates again, downloads the original artifacts, and uses the exact tag checkout for versions/notes. It does not rebuild or move the tag. A committed `scripts/release/recovery-request.json` can trigger the same explicit recovery on master; unrelated pushes do not retry it. A GitHub `Resource not accessible by integration` rejection is a publishing-permission failure, not evidence of invalid packages.

Legacy `v*` tag automation is disabled; the retained legacy workflow only reports retirement. Old all-in-one `release_cli.py publish/package-portable/package-installer/set-version-base` and `cd_release.py publish` commands fail before mutations. `pnpm release:publish --tag <tag> --mode draft|publish` now publishes already staged batch assets; it does not build an all-in-one package. Prefer the verified CD workflow. Historical Full helpers remain for source history and public channel recovery, not new builds.

### Windows installation flow

The next independent Windows installers (Server 1.7.4 / Desktop 0.2.2 source) use this sequence: **Welcome and versions → Destination → Ready/overwrite confirmation → Close running application, if needed → Install → Finish and launch choice**. Both installers support Simplified Chinese and English.

- **Fresh installation:** the separate destination page defaults to `%LOCALAPPDATA%\Programs\Curated\Server` or `%LOCALAPPDATA%\Programs\Curated\Desktop`. Browse to a dedicated empty local folder to change it. Library/media directories and client settings are configured separately in the application. The native page shows required disk space; setup checks writability/space before copying.
- **Upgrade:** welcome and ready pages show the installed and target versions; the directory page still appears and retains the registered location. Confirm overwrite on the ready page. Relocation is not implemented: a changed path is rejected with instructions to restore the original path. Same-version packages offer reinstallation; an older package is rejected before closing anything.
- **Running instance:** only the selected directory, user and session may be stopped. A read-only check shows the additional page only when needed; choose Close app to close it and continue installation, or exit from the tray and Check again. Stop failures block replacement; retry or cancel. Server shutdown temporarily interrupts clients and work; Desktop shutdown keeps Server running. No forced termination. Cancelling after a shutdown request may leave the old application stopped; reopen it from the Start menu.
- **Before replacement:** setup checks that registration and directory still match and rechecks running state. Linked folders, nonempty fresh destinations, and recognized database/library configuration inside an existing program tree are rejected. Do not place user data inside managed program resources. This does not provide an atomic application-start lock during the entire copy.
- **Finish:** launch is optional. Fresh installs and upgrades that encountered a running instance offer a checked launch choice; previously stopped upgrades leave it unchecked. Server first launch opens the management page after its runtime becomes ready; upgrade launch restores it quietly. The installer itself does not report Server health or provide automatic rollback of database migrations.
- **Unattended use:** `/SILENT` or `/VERYSILENT` requires `/CLOSECURATED=1` to allow graceful shutdown; otherwise a running target blocks installation. Silent setup never launches afterward; `/NOLAUNCH=1` also suppresses the interactive finish launch option. Setup logs are created in the current user's temporary directory; `/LOG="C:\path\setup.log"` chooses a file. The application update API's explicitly requested silent modes supply shutdown consent; its default interactive mode uses the wizard.

The new flow does not change uninstall behavior, data locations, signing, or legacy migration. Old all-in-one installations use the already published Full 1.7.3 migration once, then independent installers. Local tests compile actual Inno installers with disposable identities and run fresh install/upgrade/reinstall/downgrade/directory/consent branches for both modules; Windows CD also runs these tests before production packaging. Full production-package validation and publication remain separate steps.

### Migrating an old all-in-one installation

Full **1.7.3** source adds Simplified Chinese / English setup and scoped automatic shutdown to the migration helper introduced in 1.7.2. It requests exit, verifies a backup, runs the old uninstaller, then installs Server 1.7.3 and Desktop 0.2.1. Full 1.7.3 passed all Windows/Mac CD build and upgrade gates and was published on 2026-09-27; historical installers remain unchanged.

**Windows installer language and upgrade:** setup follows the Windows UI language and offers a language selector; `/LANG=chinesesimp` or `/LANG=english` selects it explicitly. Full passes the language to its child installers. Standard install/uninstall screens and custom setup prompts are translated; low-level diagnostic details may remain English. Independent Server/Desktop keep their AppId and upgrade in place, without removing data. Full removes the legacy all-in-one program only after a verified backup. The helper matches exact executable paths, process creation times, user SID and session, requests graceful exit with Windows Restart Manager, then waits up to 30 seconds after the shutdown request. A busy, inaccessible or other-session process blocks upgrade; there is no forced termination. Source versions must advance when installer behavior changes because the packager reuses immutable published component artifacts at the same version.

1. Sign in as the same Windows user that owns the original library. Setup attempts to close the target Curated automatically; if it reports a shutdown error, quit from the tray and retry. Run the Full EXE normally; do not use “Run as different user”. Only removal of an old machine-wide program may request UAC; the Full process and new components remain under the original user.
2. When Full finds the old uninstall identity, confirm the original data root (the directory containing `data` and `config`). It defaults to `CURATED_DATA_DIR`, or `%LOCALAPPDATA%\Curated`. If the old Server used `-config`, select that exact JSON runtime configuration on the next page. A missing database is an error, never a reason to create a new empty library.
3. Full locks the original database and creates a verified `.curated-backup` under `%LOCALAPPDATA%\Curated\installer-migrations\backup-*`. It also saves custom runtime configuration and an existing Server identity file. It does not change the live database schema during backup. Media stays at its original location and is not included in the backup archive.
4. After backup, Full invokes the registered old uninstaller, replaces the old Server login entry when appropriate, and installs both independent components. Partial failure returns an error; keep the journal/backups and run Full again. Cancelling UAC leaves the old startup entry intact; retrying takes a fresh backup. The old program may already have been removed if a later component fails, so retry Full rather than deleting the migration records.
5. Confirm your original library/settings and Desktop connection after installation. Saved `servers.json` is copied from the old `curated-desktop` profile only if the new `Curated Desktop` profile has no connection file. Original profiles remain. Chromium authentication/session databases are not merged; unlock again if prompted.

**Persistent custom startup:** `%LOCALAPPDATA%\Curated\server-startup.json` records the original data root, database and optional saved runtime configuration. Standalone Server loads it for ordinary shortcuts and login startup. An explicit `-config` or a different `CURATED_DATA_DIR` overrides it. A matching inherited data-root environment still uses the saved custom configuration. Do not delete the migration backup directory: a migrated custom configuration is retained there and referenced by the startup profile. To change the active custom configuration later, use its recorded `configPath` or launch explicitly with `-config`. Missing/corrupt profiles or missing referenced files stop automatic migrated startup instead of creating an empty database.

**Supported layouts and limits:** the automatic path recognizes the registered 1.0–1.5 all-in-one identity, including non-default program directories. Data, cache/log destinations and registered media roots must be absolute and outside the old program directory; linked program trees and program-local database/library configuration are blocked before removal. Simultaneous legacy and split Server installations, multiple legacy registrations and uninspectable Curated processes or processes remaining after the shutdown attempt are also blocked. A portable installation, another account's data, relative-path configuration or a nonstandard old uninstall command still requires the explicit migration procedure below. Recognition of the identity is not a claim that every historical package has passed testing: CD pins real 1.4.13 and 1.5.8 packages and checks their hashes and actual upgrades. Split 1.6/1.7 upgrades keep their existing component identities and never downgrade a newer component.

For unattended same-user installations, supply `/LEGACYDATADIR="D:\CuratedData"` and, if required, `/LEGACYCONFIG="D:\Config\server.json"`. `/NOLAUNCH=1` suppresses final app launch but still performs backup/migration. It does not suppress required Windows UAC. Old all-in-one update checks may fail on Full tags; download and run Full explicitly once to migrate.

**Nonstandard layouts / recovery:** create and verify a backup with the old app, record its data root/configuration and turn off old login startup. Fully exit it, relocate any data inside its program directory using the documented path-migration workflow, then retry Full or uninstall only the old program and install the components as the same user. Preserve `%LOCALAPPDATA%\Curated`, external data, media and backups. Never delete runtime lock files to bypass a running process. After a newer Server has opened/migrated the database, restoring the old application requires the verified pre-upgrade database/configuration backup; never point an old Server directly at that newer database. Automatic program rollback after schema migration is not provided.

On Apple Silicon macOS, install the pinned Python packaging dependencies first (see [DMG build instructions](../scripts/release/macos/README.md)), prepare the pinned Mac native bundle as described above and set `CURATED_NATIVE_MAC_BUNDLE`, then `pnpm release:macos-desktop` produces DMG/ZIP in `release/macos-desktop/`. Desktop 0.2.1 adds a branded Retina drag-to-Applications window with Chinese/English instructions; each new build mounts and verifies its actual Finder layout and app signature. The background is static light artwork.  Use `python3 scripts/release/release_cli.py package-macos-desktop --output-dir <new-directory>` for another validation build; existing files are not overwritten. Windows component builds use `python scripts/release/component_cd.py windows --tag <existing-component-tag>` from the exact tag checkout, with `VITE_USE_WEB_API=true`, Go, Inno Setup, FFmpeg and the locked Electron runtime installed.

The packaged frontend includes local HarmonyOS Sans SC, Noto Sans, and Noto Sans JP assets. The full `dist` directory must be shipped so Chinese, English, and Japanese typography remains available offline. Settings → About & updates → Open-source project licenses links to the app's GNU GPL v3.0 license (GPL-3.0-only), all three font licenses, and a local notice file for selected frontend, backend, and desktop components. The [license inventory](plan/2026-09-25-open-source-license-inventory.md) records its scope and FFmpeg build-specific terms.

Deeper packaging writing:

- [Production packaging and config strategy](plan/2026-03-31-production-packaging-and-config-strategy.md)
- [Package build history](ops/2026-04-02-package-build-history.md)
- [Package build ledger CSV](ops/package-build-history.csv)
- [Release notes](release-notes/README.md)

---

## 9. Documentation index

Use this table as the citation hub. Dated `docs/plan/*.md` files are working papers; their status rules are in [docs/plan/README.md](plan/README.md). Current requirement status lives in [docs/prd/requirements.csv](prd/requirements.csv).

### Start here

| Document | Use it for |
| --- | --- |
| [README.md](../README.md) | Short public entry |
| [docs/guide.md](guide.md) | This handbook and index |
| [docs/README.md](README.md) | Where new docs belong |
| [API.md](../API.md) | Public HTTP API |
| [Feature inventory](features/2026-05-03-feature-inventory.md) | Shipped vs target feature catalog |
| [Agent build and test](ops/2026-04-08-agent-build-and-test.md) | Install, run, test, and cache rules |

### Product and UX

| Document | Use it for |
| --- | --- |
| [Product design](product/2026-03-20-jav-libary.md) | Domain model, current vs target desktop product |
| [Actor library design](product/2026-03-24-actor-libary.md) | Actor browsing and profile |
| [Frontend UI spec](reference/2026-03-24-frontend-ui-spec.md) | Tokens, surfaces, component rules |
| [Display scaling checklist](reference/frontend-display-scaling-checklist.md) | Desktop density / scaling |

### Architecture and current facts

| Document | Use it for |
| --- | --- |
| [Project memory](reference/2026-03-20-project-memory.md) | Durable implementation facts |
| [Architecture HTML](reference/architecture-and-implementation.html) | Implementation map and feature table |
| [Library organize](reference/2026-03-21-library-organize.md) | `library-config.cfg` and folder organization |
| [Backend Go standards](reference/2026-03-21-backend-go-standards.md) | Backend layout and Go conventions |
| [Backend contracts](reference/2026-03-21-backend-contract-constraints.md) | DTO / error-code / event constraints |
| [Backend tasks](reference/2026-03-21-backend-task-constraints.md) | Async task model |

### Operations

| Document | Use it for |
| --- | --- |
| [Settings page UI notes](ops/2026-03-31-settings-page-uiux-improvements.md) | Settings UX history |
| [Settings information architecture](plan/2026-09-25-settings-information-architecture.md) | Current setting groups, item locations and legacy links |
| [Package build history](ops/2026-04-02-package-build-history.md) | How packaging history is recorded |
| [Release notes index](release-notes/README.md) | Published release bodies |

### Requirements and active plans

| Document | Use it for |
| --- | --- |
| [PRD ledger](prd/requirements.csv) | Stable `REQ-xxxx` status |
| [Project overview dashboard](../project-overview-dashboard.html) | Static snapshot of current delivery, active requirements, Git branches, and worktrees |
| [PRD workflow](prd/README.md) | How to add or update requirements |
| [Plan status rules](plan/README.md) | How to read `docs/plan/` |
| [Offline transcoding tool — proposed](plan/2026-10-05-offline-video-transcoding-tool.md) | Confirmed SSD work-only storage with copies published into a separate library directory, source retention, and proposed per-file renditions/detail hints; no runtime implementation yet |
| [Public repository and distribution research](plan/2026-07-18-curated-compliance-and-metadata-source-decoupling.md#本轮研究2026-12-05) | December 5 research covers public documentation, sample assets and compatibility with existing workflows. The October Film/TV separation and extension proposals remain paused. |
| [Multipart movies and dedicated FC2 browsing](plan/2026-10-04-multipart-movies-and-fc2-library.md) | Locally verified support for same-code video parts, separate Movies/FC2 browsing and shared Watch History; storage and tags remain shared |
| [FC2 metadata reliability](plan/2026-10-06-fc2-metadata-reliability.md) | Dedicated sources, bounded field enrichment, access errors and image provenance; sample metadata and cover verification |
| [Wishlist design and implementation plan](plan/2026-09-22-wishlist.md) | Implemented code-only intake, server enrichment, persistent images, import reuse and backup; includes local verification evidence and remaining live-site acceptance |
| [September code review and fixes](plan/2026-09-05-project-code-review.md) | Installer lifetime, Agent proxy/session isolation, frame stepping, and regression evidence |
| [Agent charter](plan/2026-08-18-agent-charter.md) | Constitutional rules for all Agent/AI features (principles, architecture, tool registry, roadmap) |
| [Agent user-facing PRD](plan/2026-08-19-agent-user-prd.md) | Initial user-side Agent requirements (REQ-0029 through REQ-0043) |
| [Agent milestone plan](plan/2026-08-19-agent-milestone-plan.md) | Execution milestones E1-E4 with AI governance and the docked Agent panel |
| [Library filter strengthening](plan/2026-08-14-library-filter-strengthening.md) | Current library filter work (REQ-0026) |
| [Scrape governance](plan/2026-08-14-scrape-governance-implementation-plan.md) | Current scrape-governance work (REQ-0023) |
| [Actor missing-profile auto-scrape](plan/2026-08-16-actor-missing-profile-auto-scrape.md) | Actor backfill scrape (REQ-0027) |
| [README short entry and guide](plan/2026-08-16-readme-short-entry-and-guide.md) | Current public-docs layout (short README + this handbook) |

Do not treat an undated or status-less plan file as approved work. Prefer the PRD ledger and `docs/plan/README.md` when choosing what is current.

---

## 10. Notes

- `docs/film-scanner/` is reference/experimental material, not the production module tree.
- `docs/review/` holds one-off audits; they are snapshots, not living specs.
- Cursor/agent rules in `.cursor/rules/` are operational memory for agents; this handbook is the human-readable map of the same project.

<a id="comic-and-photo-library-beta"></a>

## Comic and photo directories

在运行 Server 的电脑上，打开 **设置 → 媒体管理 → 存储路径管理**。旧的漫画、写真设置链接也会打开此页。

1. 选择「添加路径」，将目录类型设为「漫画」或「写真」，填写绝对路径并保存。每类可以登记多个目录。
2. 通过目录行的「更多操作」扫描 ZIP/CBZ。在 All library 中可以直接从侧栏打开漫画或写真。自建 Library 只显示勾选的目录。
3. 目录列表下的「图片媒体」直接显示自动扫描、阅读模式、页面适配和阅读方向。修改任一项会同时更新漫画和写真的对应默认值。已有设置不同时，该项显示「按类型」和各自的值，修改其他项不会覆盖它。关闭自动扫描后仍可手动扫描、导入和浏览。
4. 「清理缓存」一次清理漫画的磁盘缩略图和写真的内存缩略图，保留原始文件和阅读进度。只有登记了漫画目录时才显示磁盘缓存上限。
5. 移除某类最后一条路径后，该类型的导航和导入入口会收起。没有漫画或写真路径时隐藏「图片媒体」。若只想调整当前 Library 展示的内容，请在「库管理」修改勾选。

升级后，已有路径直接生效，旧的启用开关值会被忽略。写真暂未实现单册进度和偏好 API。写真缩略图使用最长边 420px 的 JPEG，进程内缓存最多 32 MiB。支持 ZIP/CBZ，不支持 RAR/CBR/7z。

旧实验 worktree 和数据保留，合并不会搬移其运行数据库或真实媒体。迁移使用 `0046_comic_library.sql`、`0047_photo_library.sql`、`0048_photo_books.sql`、`0049_comic_photo_comments.sql`。详情见 [Beta 整合与验收记录](plan/2026-09-10-comic-photo-beta-integration.md)、[配置说明](reference/2026-03-21-library-organize.md) 与 [API](../API.md#comic-and-photo-directories)。

### AI Agent scope for comics and photos

配置漫画或写真路径后，Agent 可以查询、展示该库内容，并预览/润色个人笔记。未配置路径的类型不参与查询。个人洞察、Saved Views、源站检索、萃取帧和评分写工具仍只服务影片，不能把影片统计说成全部媒体。在漫画/写真页面打开 Agent 会附带该页的图册与筛选上下文。详见 [漫画 / 写真接入 Agent](plan/2026-09-12-comic-photo-agent.md)。

## 搜索与顶栏（2026-12-15）

点击侧栏开关旁的放大镜，或按 `⌘ K` / `Ctrl K` 打开搜索。输入时预览建议，使用 ↑ ↓ 选择，按 Enter 或点击结果确认。末行可按原关键词筛选列表。按 Esc、点击外侧空白或搜索栏与结果面板之间的空隙可取消，原列表保持不变。

- 演员页只搜索演员，选择姓名打开演员详情。漫画、写真和愿望单页可直接打开对应的条目详情。萃取帧页按来源影片汇总建议，选择影片即可筛选该片的萃取帧。这些页面保留已有的筛选和排序。点击已应用的关键词即可单独清除搜索。
- 首页同时搜索普通影片与 FC2，影片和 FC2 页只搜当前类别，收藏页只搜已收藏的普通影片。
- 输入 `CAWD` 或 `SONE` 等已有番号前缀，选择系列即可浏览全部匹配影片。继续输入数字可打开影片详情。番号忽略大小写、空格、连字符与下划线，FC2 流水号可省略 `PPV`。
- 片名、演员和标签支持按顺序输入部分字符。选择演员可直接查看其作品，完整资料可在演员详情页查看。选择标签可筛选同名元数据标签或用户标签。每组最多显示六条建议。
- 选择系列、演员、标签或全文搜索会保留列表排序并替换之前的筛选。点击顶栏条件可逐项清除，也可用书签保存当前列表。「添加媒体」是顶栏右侧的独立胶囊按钮。在影片、FC2 和收藏列表中，旁边的工具栏用短竖线分组。左侧依次是筛选、排序、批量管理和书签，右侧是助手（启用时）、通知和主题。将鼠标悬停在图标上可查看提示。

## 添加媒体（2026-09-11）

点击顶栏「添加媒体」，在同一个弹窗内选择「添加影片 / 添加漫画 / 添加写真」。影片 Tab 始终显示；漫画、写真 Tab 在配置对应类型的路径后显示。首次打开默认选择影片。

影片库默认导入目录通过「设置 → 媒体管理 → 存储路径管理」中目录行右侧的三点菜单设置。选择「设置为默认导入目录」后，该行显示绿色边框；默认目录始终只有一个，改选其它目录会自动取消原目录的标记。目录列表使用单行布局，长路径可悬停查看完整内容；目录批量管理已移除，打开、重命名、重新扫描、移除及需要时的磁盘重新绑定通过各行菜单操作。

为对应类型设置默认导入目录，再选择文件并开始导入。影片保留断点续传与番号重复提示；漫画和写真支持 ZIP/CBZ，复制后自动扫描各自的库。原始文件保留，重名文件不会覆盖。切换 Tab 保留已选文件；上传中暂时无法切换或关闭弹窗。写真部分失败会保留结果提示，不会显示成功并关闭。

## 漫画与写真浏览（2026-09-11）

写真详情页的标签区提供「添加」：输入后点击添加或按 Enter 保存，Esc 取消；保存失败会保留草稿。标签去除首尾空白并去重，最多 64 个，每个最多 64 个 Unicode 字符。Web 模式保存到独立写真 SQLite 表，刷新后仍保留；Mock 模式保存在 `curated-mock-photo-tags` localStorage。保存后同步更新写真库缓存，便于按标签搜索；Agent 没有写真标签写工具。

漫画库和写真库的筛选、排序和批量管理在顶栏「添加媒体」右侧。筛选和排序菜单会显示当前结果册数。两个库都能按个人标签筛选，漫画还可选已确认的作者，写真可选已确认的模特。标签旁的数字为全库册数，每次选择一个标签，选择「全部」可取消。写真库没有标签时隐藏筛选按钮。漫画可叠加收藏和阅读状态。点击顶栏的任一条件可单独清除，当前排序保持不变。

进入批量管理后，点击封面或标题即可选中，再次点击取消。也可聚焦卡片后按空格键切换选择。全选当前可见和退出按钮在顶栏，已选数量和批量操作在底部浮条。

加载失败可以重新加载。漫画墙和写真墙用与影片墙相同的分块虚拟滚动，封面按焦点块决定 eager/lazy。Web 模式会把列表按 500 本一批拉完，因此写真不会停在默认的 100 本。再次进入已加载的漫画/写真页不会重复拉列表；扫描、导入或目录监听完成后仍会刷新。详情封面可直接打开第一页；主按钮显示阅读或从上次页码继续，主区保留页数和添加日期。漫画和写真均可通过右上角三点菜单的“媒体信息”查看源文件名、完整存储位置、文件格式、页数、添加时间及更新时间，并在同一弹窗里修改展示标题；Agent 开启时可预览翻译。路径与页数保持只读。扫描会更新来源文件名标题，但不会清掉已保存的展示标题。漫画保留编辑、打开文件位置、单册删除操作；写真详情仍不显示未接通的单册操作。写真库页提供批量管理：选择可见写真集（最多 100 本），可批量收藏、取消收藏、追加标签或删除索引。删除前需确认，仅移除索引及其附属数据，不删除源 ZIP/CBZ；失败项保留选择以便重试。

图片预览参考影片详情，以图片实际比例决定卡片宽度并自动换行，卡片不再固定为 2:3。每批数量根据实际容器宽度调整，窄屏通常 4 张，桌面自动增加，最多 20 张。使用「上一批 / 下一批」及数字分页查看全书；数字代表预览批次，当前批次高亮，批次较多时显示省略号并保留首末批入口。点击缩略图进入对应页阅读；不再显示页码输入框、定位或打开此页按钮。横图保留完整画面。每批替换旧节点，只加载接近可见区域的图片，失败时点击重试。

写真预览与封面现在使用缩略图，阅读器仍读取原图。过大的或不可解码的图片可能无法生成预览，但不会自动改为下载大原图；可通过主阅读按钮进入阅读器查看原图。漫画封面缓存会按设置的 `maxBytes` 淘汰最久未访问的缩略图；阅读器和写真查看器会预取当前页前后各一页原图。

## 漫画与写真个人评论（2026-09-12）

漫画详情和写真详情在页面预览下方提供与影片页相同的「我的评论」卡片：自动保存，最多 10000 个字符。Web 模式分别写入 `comic_book_comments` / `photo_book_comments`；Mock 模式分别保存在 `curated-mock-comic-comments-v1` 与 `curated-mock-photo-comments-v1`。删除漫画时备注一并清除。AI Agent 仍不能读取、修改或润色这两类备注。

## 漫画与写真本地评分（2026-09-12）

影片、漫画、写真详情都把评分卡放在信息列标签下方，固定 250px 宽。漫画和写真复用同一张本地评分卡：半星步进、综合分、清除；封面比例不固定，所以不放在封面列。只有本地用户分，没有站点分。漫画走已有 `PATCH /api/library/comics/{id}`；写真走 `PATCH /api/library/photos/{id}`。Mock 写真评分保存在 `curated-mock-photo-ratings-v1`。AI Agent 不能读写这两类评分。

## Wishlist

The browser plugin sends a catalog code and, when added from a supported movie page or card, its source page URL. Curated saves the request immediately, then uses the configured metadata provider and proxy to fetch metadata and images in the background. No local video or library path is required.

1. Restart Curated with the updated backend and frontend. Development requires `VITE_USE_WEB_API=true`; Mock mode does not support plugin intake.
2. On the computer running Curated, open **Settings → Network & devices → Browser plugin integration** and turn it on. It defaults to off, persists across restarts, and applies immediately. No token or pairing is required.
3. Reload the extension from `<path-to-curated-plugin>/dist` in Chrome. In its settings, set the Curated server address. Development commonly uses port 8080; packaged builds commonly use 8081. Use the actual running address.
4. Click **加入愿望单** on a supported JAVDB, Jable or MissAV page. If extraction is unavailable, enter the code in the extension popup. When integration is off, Curated returns `403 BROWSER_PLUGIN_DISABLED` for wishlist intake/status and identified plugin API requests; the plugin prompts you to enable it. Existing wishlist entries remain intact.

The updated plugin reads current-page membership through `POST /api/integrations/wishlist/status` (strict 1–100 `codes`, returning only a `statusMap` of `added` flags, no metadata or notes). Existing entries show a green **已加入** button; missing entries show gray **加入愿望单**. Completed or library-linked entries still count as added while retained. Adding succeeds immediately in the page UI. Initial load, **重新扫描**, returning to the page and every 15 seconds while visible refresh membership, including removals in Curated. Failed reads display an unknown-state hover explanation and allow retry; they do not claim the entry is missing. This requires restarting a Server built from the updated code and reloading the plugin/website; older installed Server binaries require an update. Both integration POST routes use the plugin switch without a token; ordinary wishlist details, images and application APIs retain their existing PIN/Origin protection.
5. Open **Wishlist** in the sidebar. The default view shows pending imports. Details show a site-name link such as **JAVDB** or **Jable** after the metadata provider; clicking opens that movie’s original page in a new tab. The full URL is not displayed. Older entries and manually entered codes without a source remain unchanged; add an older entry again from its source page to fill in the missing link. Repeated submissions preserve the first saved source and completion status, and metadata refreshes do not replace the source.

Later imports are linked by a unique normalized catalog identity, disappear from the pending view and remain in **In library**. Saved metadata and images are reused before automatic scraping. A periodic background reconciliation recovers delayed changes; unavailable sources or ambiguous matches stay visible for correction. Manual library-link confirmation/exclusion is available through the API; a selection UI is not yet included.

The wishlist uses the movie library's poster grid and shared `DetailPage`/`DetailPanel`, including the existing poster viewer and preview gallery. The sidebar label has no count. Wishlist details display metadata without the old wishlist-specific forms or action blocks; local playback, rating, editing and movie comments are hidden. The shared header returns to the original wishlist filters. The plugin indicator shows a gray dot and **Integration off** when disabled, and stops polling. When enabled, it shows a compact red/green dot with **Offline / Online** text and refreshes through the connected-clients API every 15 seconds while visible. Online means a `Curated-Plugin` request within five minutes, not a persistent socket. Failed checks and Mock mode display offline. Restart the updated backend once to load this implementation; subsequent switch changes apply immediately.

On a wishlist detail page, click **查询** to check Jable and MISSAV for the saved code. The request runs through `GET /api/wishlist/items/{id}/playback` with the normal application session. A confirmed match displays a watch link; a missing match displays **未找到**. Sites that reject automated requests (403/429 or a Cloudflare challenge) display **站点限制自动查询** with a **手动查看** link to that code's page, without claiming the title is available. Timeouts and changed page layouts display **暂时无法确认**. Results are queried on demand and are not saved to the wishlist. Mock mode requires a connected Curated backend for this feature.

Wishlist images live at `<actual database parent>/assets/wishlist`, outside disposable cache. With the default Windows release layout this is `%LOCALAPPDATA%/Curated/data/assets/wishlist`; development defaults to `backend/runtime/assets/wishlist`. Database references are relative. Move this directory together with the database when manually relocating data. New format-v2 backups include wishlist images and accept older format-v1 packages; video files and other user assets still require separate backup. Restore uses the existing offline restore workflow.

The implementation and local test evidence are recorded in the [wishlist plan](plan/2026-09-22-wishlist.md#14-实施结果2026-09-22). Actual live-site extension integration remains to be verified; synthetic fixtures are not live-site evidence.

### Browser plugin developer setting

The plugin has one name (**Curated Plugin**) and one output directory (**dist**). Run `npm run dev` to watch source changes or `npm run build` for a single optimized build from `<path-to-curated-plugin>`. Both commands use the same runtime settings.

In plugin settings, enable **开发者模式**, enter **默认服务端地址** such as `http://127.0.0.1:8080`, and save. Disabling the switch uses local port 8081 while retaining the custom address for next time. Existing custom addresses remain valid. No wishlist credential field or saved-token lookup is needed.

Load `dist` in Chrome and reload the extension and source website after code changes. If a previous Dev extension was loaded from `dist-dev`, disable that old entry and use the unified directory. Watch logs are under `.workspace/dev-logs/plugin.out.log` and `plugin.err.log`.


### Desktop version and component release planning

This section records the initial split implementation. Current versions and publishing commands are governed by §8 above.

About & Updates shows the local Desktop component version from [`scripts/release/versions/desktop.json`](../reference/component-versions.md), with a separate development badge and UTC build timestamp, via the trusted main-process bridge. Desktop and Server appear side by side; both headings use their product names. The Desktop timestamp is captured during `build:electron:main` and persisted in local build metadata, so restarting the app does not change it. Browsers omit this section. One shared Check updates button checks the local legacy installation package and Desktop in parallel only when local updates are allowed. Remote or unverified Desktop connections check Desktop only; Server version information stays visible. `pnpm build:electron:main` generates `electron-dist/desktop-release.json` from the component source and `electron/release-config.json`; restart Electron after changing it. The old npm/app package version remains the legacy installation identity, not the displayed Desktop component version.

Preview a future package name without building, publishing or incrementing versions:

```sh
python3 scripts/release/release_cli.py plan-component --component desktop --platform macos --arch arm64 --format dmg
python3 scripts/release/release_cli.py plan-component --component full --platform windows --arch x64 --format exe
```

Plans carry `status: planned`; Full includes exact component versions. Unsupported combinations and prerelease version suffixes are rejected. That initial legacy `release:publish` path is now retired; use the batch preparation/CD procedure in §8.

Desktop checks run in the main process. Development builds return a development status; legacy bundles update through their existing installer. Standalone Server and Desktop installers, and legacy all-in-one migration, are implemented. Current version files are [component versions](../reference/component-versions.md). The checked-in `electron/release-config.json` is still `distribution: legacy` with `updateFeed: null`, so a default Electron build does not call a production Desktop feed. A separately deployed HTTPS feed can use this schema:

```json
{
  "schema": 1,
  "artifacts": [{
    "component": "desktop", "variant": "standalone", "channel": "stable",
    "version": "0.2.0", "platform": "macos", "arch": "arm64", "format": "dmg",
    "url": "https://downloads.example.com/Curated-Desktop-0.2.0-macos-arm64.dmg",
    "sha256": "<64 hexadecimal characters from the actual artifact>"
  }]
}
```

This is a format example, not an active feed. The checker rejects redirects, limits the feed to 1 MiB with a 15-second timeout, and matches component, variant, channel, platform, architecture and installer format before numerical version comparison. No matching artifact, no configured feed, and network errors have distinct statuses. Available updates offer a manual installer link; automatic download, file hash verification, installation and restart are not implemented. Keep split feeds isolated from the legacy GitHub latest endpoint.


### Update target and remote connections

About & Updates allows the legacy Server installer only for a confirmed direct local connection. The actual API target and page must be loopback; Desktop additionally supplies its actual `serverOrigin` through `getDesktopInfo()`, which must match the API origin, and must be a legacy distribution. Standalone Desktop always uses its own update channel. Missing fields in older bridges/servers, bridge errors, LAN addresses and ambiguous proxy setups do not grant local update access. To update Server locally, open its loopback address on that computer with the updated Server and frontend.

All HTTP app-update responses include a request-specific `localUpdateAllowed` boolean and `Cache-Control: no-store`. Server checks the socket peer, Host, optional Origin and proxy headers; download, install and downloaded-installer deletion reject nonlocal requests with HTTP 403 `APP_UPDATE_REMOTE_DISABLED`. Reverse proxies must preserve the external Host or forwarding headers; a proxy that erases all client evidence cannot be distinguished from a direct local process. Do not expose these mutation routes through such a proxy. No remote Server update feature is added.

Remote Desktop hides Server installer actions, the Server auto-download preference, legacy release links/notes and Server update badges. Client-triggered automatic installer downloads use the same restriction, and each mutation rechecks permission. A matching independent Desktop artifact appears as **Download Desktop installer**, with manual installation instructions; it does not close or update Server. Current legacy distributions explicitly state that independent Desktop updates are unavailable. No Full/legacy installer fallback, production Desktop feed or automatic Desktop installer was added.

Restart Server and Desktop after updating their code to enable the new capability fields. The frontend treats older versions as unverified and keeps Server update actions unavailable.

### Server version and build timestamp

`GET /api/health` and stdio `system.health` return `version` (independent Server SemVer), `buildStamp` (`YYYYMMDD.HHMMSS`, UTC), and `channel` separately. The numeric value is whatever [`backend/internal/version/server.json`](../reference/component-versions.md) currently contains. About shows that version, a separate development badge, and the timestamp below it. The sidebar uses the product version; logs and export metadata retain both identities. `installerVersion` remains the legacy installer version used by its updater.

Go embeds `backend/internal/version/server.json` during ordinary `go run` / `go build`. The component release planner reads that same file. Desktop version stays in `scripts/release/versions/desktop.json`. Bump each component only for its own releases. Do not copy older numbers from this handbook.

Release tooling continues injecting `-X curated-backend/internal/version.BuildStamp=<UTC timestamp>`. For direct Go builds without that flag, the existing fallback is Git commit time, then revision / unknown; that fallback is not the actual compilation time. Older clients still receive a string in `version`; consumers that used it as a timestamp must switch to `buildStamp`.


### Remote storage directory access

Storage directories are configured on the Server computer. When Desktop or a browser connects remotely, the Storage Directories page shows directory names, full Server paths and the default import directory as read-only information. Existing movie storage status is also shown. Add/remove/rename, default target selection, disk rebind, directory pickers, reveal and the path management toolbar are absent. To configure them, open Curated through `localhost` / loopback on the Server computer.

HTTP health now returns request-specific `canManageLibraryPaths` with `Cache-Control: no-store`. Desktop checks its main-process `serverOrigin` against the actual API origin; missing capability fields, old bridges, unreachable servers and ambiguous LAN/proxy connections stay read-only. Both legacy and standalone Desktop can manage a verified local Server. Mock directory settings remain editable. Run the updated Server and restart Desktop after upgrading.

The three root CRUD APIs and movie reveal/rebind reject remote requests with `403 LIBRARY_PATHS_READ_ONLY`. All PATCH settings writes now return `403 SERVER_SETTINGS_READ_ONLY` remotely. Changing `defaultImportLibraryPathId`, `defaultComicImportLibraryPathId` or `defaultPhotoImportLibraryPathId` through PATCH settings requires the same direct-local access; a mixed request is rejected before any fields are saved. No new configuration fields or migration are required. Reverse proxies must preserve external Host or forwarding headers; do not forward these management routes through a proxy that strips all client evidence.

Remote uploads continue to use the configured Server destination. Directory reads, storage checks and other business actions retain their existing API behavior; this change does not make every scan or metadata operation local-only.


### Server logging

「设置 → 维护与备份」不再显示日志绝对路径或目录选择器。Server 日志固定写入默认目录：Windows release 为 `%LOCALAPPDATA%\Curated\logs`，开发版为仓库的 `backend/runtime/logs`。旧主配置和 `library-config.cfg` 中的 `logDir` 不再生效；保存日志策略时会移除库配置中的该键。旧目录的日志不搬移、不删除，新版 Server 启动后写入默认目录。

- **Server 本机 Desktop**：通过 loopback 连接且确认本机权限后，可点击「打开日志目录」。Server 在自己的系统文件管理器中打开目录，不接受前端指定路径。
- **Server 本机 Desktop / Web**：可修改日志保留时间和等级；自动保存，重启 Server 后应用。默认保留 7 天，等级 `info`。
- **远端 Desktop / Web**：隐藏服务端日志控制项；服务端接口也拒绝远端和转发请求，不因 Desktop 标记而放行。
- **前端日志**：保留现有设置与默认值，开发 `debug`、正式 `warn`；已有设备偏好仍生效。

`POST /api/settings/logs/reveal` 无请求参数，成功返回 `204`，远端返回 `403 SERVER_SETTINGS_READ_ONLY`，系统目录打开失败返回 `500`；本机判定复用 `isDirectLocalRequest`，依赖实际连接地址而非客户端声称的来源。本机 Web 仅提供策略设置，不显示打开目录按钮。

#### 从一次操作追到写入结果

在网络面板找到响应头 `X-Request-ID`，在当天的 Server 日志中搜索这个值。异步操作再用 `task.created` 中的 `taskId` 继续查。HTTP `202` 只说明请求已受理。后台任务可能在 HTTP 响应前启动，也可能在响应之后继续执行。

- **导入与扫描**。沿导入任务的 `scanTaskId` 找到扫描。查看 `scan.library completed` 的 `skipReasons` 区分已入库、无法识别、整理失败和写入失败。用 `parentScanTaskId` 找关联刮削，用 `parentTaskId` 找后续资源下载。命中愿望资料会记录 `scrape.wishlist.reused`。
- **删除与回滚**。`movie.records_deleted` 表示数据库删除已提交，文件删除数量与失败数另见 `movie.file_cleanup`。设置批量保存失败时，查看 `settings.apply_failed` 和随后是否有 `settings.rolled_back` 或 `settings.rollback_failed`。
- **迁移与合并**。启动升级查 `db.migration.committed` 和 `db.migration.failed`。离线路径迁移按 `operationId` 查预检、备份验证和事务提交。路径迁移及演员合并的 `auditId` 可关联各自的审计记录。

默认 `info` 可查看这些业务结果。成功的常规读取、播放进度上报和分块上传请求降至 `debug`，HTTP 失败保留在 `warn`。访问日志的 `path` 使用路由模板，路由匹配前被拒的请求显示 `unmatched`。分享前仍要检查媒体标识、设备地址、既有路径和错误信息。详见[业务日志与验证范围](plan/2026-09-29-default-server-logging.md#业务操作追踪)。

### Remote settings access

Server administration must be performed through `localhost` / loopback on the Server computer. Remote clients hide metadata, AI administration, maintenance/backup, server networking/proxy/plugin controls, startup and automatic updates, PIN administration and trusted devices, server logs, library automation, Beta toggles/cache controls, and server-wide playback/reader/capture-export defaults. Existing directory and installer protections still apply. The network page remains available in Desktop for local connection management; a remote browser has no network tab. Unavailable settings deep links return to Overview after connection verification.

Language/theme, current-session lock/unlock, local capture saving/directory/shortcuts/sound, the local native-player protocol template, Desktop connections/updates, and read-only library/version information remain available. Playback, per-book reading preferences, uploads, favorites/ratings and AI chat retain their existing APIs. Global reader and playback defaults cannot currently be edited per device from Settings.

`PATCH /api/settings`, PIN setup/change and auth settings/session administration, connected clients, backup and library-health administration, comic cache cleanup, provider/proxy diagnostics, AI provider tests, governance writes, usage/audit and cleanup require direct local access (`403 SERVER_SETTINGS_READ_ONLY`). `GET /api/settings` is `no-store` and removes AI API keys/Base URL and proxy URL/credentials remotely. Normal runtime configuration is still readable. These are host-management restrictions, not a new user-role system. Restart the updated Server and refresh clients to apply both API and UI changes. Review: [remote settings audit](plan/2026-09-25-settings-information-architecture.md#2026-09-27-远程设置审查与屏蔽已实施).


## Desktop server connections

- macOS 关闭主窗口会隐藏窗口，应用仍保留在 Dock；点击 Dock 图标恢复已有主窗口及当前页面，最小化时先恢复再聚焦。尚未连接服务器时打开本地服务器管理窗口；已最小化的管理窗口也会恢复。此行为修复需要更新 Desktop，更新 Server 不会改变旧 Desktop 的窗口逻辑。退出应用使用 **⌘Q** 或托盘退出。

If a page such as Wishlist or Curated frames stops opening after a Server upgrade, refresh the Desktop window with **⌘R** on macOS or **Ctrl+R** on Windows, or reconnect to the same Server. An already open page can still refer to scripts removed by the upgrade. New source shows a persistent page-load error with **Reload app**; that explicit action fetches the current entry document and retries the intended page, including its filters. It does not automatically interrupt playback/uploads or clear login/storage. Missing `/assets/` files return an uncached 404 instead of the SPA document. The recovery UI requires an updated Server-hosted frontend; it cannot patch an older page already loaded in Desktop. See [diagnosis and verification](plan/2026-10-02-remote-page-navigation-recovery.md).

- **Settings → Network & devices → Server connections** shows the current server name/address and health status, plus saved servers with a current-connection badge. **Add server** opens an in-page dialog with name/address fields; saving closes it and refreshes the list without switching servers. Invalid/duplicate addresses show inline errors; save failures preserve the draft. **Manage servers** opens the local manager; returning to settings refreshes the list. Other saved rows can request a switch, using the same native confirmation. The card requires the new Desktop bridge and is hidden in browsers/older Desktop versions.
- Open **服务器 / Servers** in the tray; macOS also provides an application-menu entry. Older Server UIs can use the tray even without the settings card. The bundled management window works while disconnected or PIN-locked.
- Add a name and HTTP/HTTPS root address, for example `http://192.0.2.10:8081` or `https://nas.example.com`. Bare `host:port` defaults to HTTP; an omitted port uses the protocol default. Subpaths, URL credentials, queries and fragments are rejected. Saving does not require the server to be online.
- Select **连接** to validate Curated health and load its UI. A switch confirmation explains that playback, uploads and unsaved edits will stop; tasks already accepted by Server continue. Failed health/page loading preserves the current page. Unlock with the target Server's PIN when requested.
- Edit names/addresses or delete saved records. The current connection can be renamed, but switch away before changing its address or deleting it. Removing a record never deletes Server data.
- Desktop stores records and the last successful target in `app.getPath("userData")/servers.json` (development and installed app identities can have different directories). Authentication is stored separately in Electron persistent sessions partitioned by normalized origin, including port. Upgrading from the old shared session can require a fresh PIN unlock; old cookies are not copied between targets. Deleted records do not erase the partition's cached session.
- Startup restores the last successful target. The legacy bundle still starts/reuses its default local Server (and Vite in development); remote targets and explicit environment addresses do not start a local backend on failure. No-record standalone Desktop opens the list. A failed connection remains recoverable from the local window. Health timeout is 8 seconds; page loading is capped at 15 seconds.
- Connections load the Server-hosted business UI. Run `pnpm build:electron:main` to include local assets, then fully quit and reopen Desktop to activate new IPC handlers (including in-page add); rebuild Server Web UI for the settings card. This change does not deliver SSDP, independent installers, automatic Desktop installation, or the final Server lifecycle split. Legacy-owned local processes still follow legacy quit behavior.

## Development debug tools

开发环境右下角 `DEBUG` 打开调试弹窗，包含配置重新读取、使用服务器已保存代理的连通检测、首页每日推荐刷新，以及确认同机后可用的强制 HLS 测试开关。强制 HLS 需先启用推流，保存立即生效；普通播放设置不会覆盖该调试值，关闭推流仍同步关闭强制 HLS。

`性能监控` 分区复用当前采样器，支持暂停/恢复、清空和复制摘要，统一从 DEBUG 进入；页面底部不再显示 Perf 条或恢复入口。`日志` 分区提供服务端日志配置与当前客户端日志级别，读取配置失败时可重试。打开弹窗只读取配置，不会自动执行检测或刷新推荐。正式构建没有 DEBUG。普通日志配置在开发与正式构建中都保留在「设置 → 维护与备份」；Server 本机的 Desktop 通过 loopback 连接并确认本机管理权限后，可以打开服务端默认日志目录、修改保留天数与日志级别，配置自动保存，重启 Server 后完全应用到文件日志。开发环境同时保留 Debug 的日志快捷入口。

实现决定与验证记录：[Debug 工具弹窗](plan/2026-09-26-debug-tools-dialog.md)。

Desktop 开发版连接页也在右下角提供 `DEBUG`，不依赖 Server 在线。状态分区显示 Desktop 版本/构建时间/平台、当前运行代理模式与当前/上次连接；检查分区可对填写的地址进行无会话身份探测，并打开连接页 DevTools。探测不保存记录、不建立连接。随包 launcher 虽然由 Vite build 生成，入口仍以主进程的实际开发状态决定；正式 Desktop 隐藏入口并拒绝调试 IPC。更新后需完全退出并重开 Desktop。

Debug 的「模拟远程端」开关可在本机预览远端限制：三库路径只读，服务器播放高级选项、强制 HLS 与服务器更新操作隐藏。开启后标签显示 `DEBUG · REMOTE`；关闭恢复真实连接判断，切换路由或关闭弹窗不重置，刷新页面重置。仅开发模式有效，不改实际连接、服务端配置或权限。


## Media collection empty states

Movie, actor, comic, photo, wishlist, homepage, captured-frame and history pages share the same empty-state layout. A genuinely empty collection shows “Nothing here yet” with a short page-specific hint; searches and filters show “No matching content.” Loading and failures remain separate. An empty default wishlist tab checks for items in other states and offers clearing filters when needed. Device/server ownership and import permissions are unchanged. The shared implementation is `MediaEmptyState.vue`; see the [UI specification](reference/2026-03-24-frontend-ui-spec.md).

## Desktop discovery and upgrade (Full/Server 1.7.0, Desktop 0.2.0)

Desktop now uses a bundled Vue connection window with recent connections, IPv4 SSDP discovery, local theme, system/direct/manual proxy and OS login startup. It never starts a Server in development or standalone distributions. `pnpm dev:electron` builds the launcher and opens a branded desktop app; run the Server separately. `pnpm build:electron:main` also builds the launcher assets. The packaged legacy distribution retains its old backend lifecycle.

For a local development Server at `http://127.0.0.1:8080`, start `go run ./cmd/curated` from `backend/` and `pnpm dev` from the repository root with `VITE_USE_WEB_API=true`, then connect Desktop to `8080`. Development Desktop loads the running Vite UI at `5173` while API requests target `8080`; it does not use a possibly stale `backend/frontend-dist/`. If Vite is absent, the connection window reports that dependency instead of opening an empty page. Packaged Desktop and other Server targets continue to load the Server-hosted UI.

`GET /api/server-info` is public even while PIN-locked and returns the persistent Server UUID, product version and protocol/bridge version 1. `<databasePath>.server-id` stores the UUID separately from SQLite. Preserve it when moving the same Server; a corrupt identity is an explicit startup error, not silently replaced. Discovery exposes the Server name and address to the local network. `discoveryEnabled` defaults true but only advertises when LAN access is enabled and listening; changing it requires a Server restart. `/discovery/description.xml` is only available with discovery enabled. UDP multicast may be blocked by firewalls/VLANs; manual HTTP/HTTPS root-address connections still work.

Released Desktop `userData/servers.json`, saved IDs/names/last connection and existing origin partitions are preserved. First UUID binding, including a previously recorded legacy Server, retains the existing session. A later UUID change requires confirmation and uses an isolated identity partition. Initial binding cannot prove the old endpoint was not already replaced. Development-only `connections.json` is imported only if `servers.json` is absent, validated completely before writing and retained as a backup. Corrupt configuration is not silently reset. Desktop 0.2.0 supports older health-only Servers, including PIN-locked 1.5.x/1.6.x; unsupported future protocols fail explicitly. Old Desktop's health endpoint and preload API remain available.

Desktop device settings live only in `userData/desktop-settings.json`; proxy changes require Desktop restart and never change Server proxy credentials. Settings → Network on the Server retains its existing local-only administrative restrictions. Native server actions also require a direct local request. A split 1.6.0 install upgrades using the same component IDs and install locations; no new SQLite migration is added here. Back up and verify before upgrading. Legacy all-in-one ≤1.5.8 still requires the manual migration in §8; cross-account/custom-config migration is not automatic. Preserve the original user/data/config/port. Mac is Apple Silicon only and remains ad-hoc signed, without Apple notarization.

CD uses independent versions and immutable component tags. `package.yml` delegates to the canonical CD with draft mode, so manual builds have the same names and checks. Full provides Windows Full/Server/Desktop EXE+ZIP and macOS Desktop DMG+ZIP. Windows smoke installs the pinned previously published 1.6.0/0.1.0 EXEs, checks their SHA-256, upgrades and validates install identities and a real old database before exercising clean install/lifecycle checks. Real Desktop upgrade smoke verifies records, localStorage and cookies across the old/new shells and Server identity transition.

### Release display names (2026-09-29)

New releases display `Curated YYYYMMDD` with `-2`, `-3`, etc. for later same-day batches. One Release can contain either or both components; package versions remain independent. Notes synchronization preserves the immutable batch identity and prior download links for unchanged components. See §8 for preparation, Server bridge and Latest behavior.

### 字幕设置逐项排列与密钥显示（2026-10-16）

启用云识别、固定识别模型、百炼密钥、翻译模型改为四个独立纵向设置行，取消桌面双列。密钥默认password，眼睛切换显示/隐藏；已保存密钥仅在点击显示时通过新增本机限定POST /api/subtitles/provider/key按需读取，响应no-store，普通GET仍脱敏。隐藏时释放读取的密钥，保存后重置显示状态；远端不可调用。沿用现有认证/本机管理边界，不在Mock保存密钥。

### 可选字幕识别模型（2026-10-16）

字幕识别模型改为右侧下拉：千问3.1文件转写 `qwen-audio-3.1-asr-flash-filetrans`（默认）和千问3文件转写 `qwen3-asr-flash-filetrans`。`subtitleProvider.recognitionModel`随设置保存；旧配置缺失默认3.1。任务创建时冻结recognitionModel，重试/恢复继续使用原模型，旧任务缺失仍按3.1处理。上传授权使用对应模型；3.1提交file_urls/language_hints并解析results，3提交file_url/language并解析result。测试密钥按当前已保存的识别模型检查上传授权。无新增端点/数据表，识别模型进入任务JSON元数据。

配置校验、两代协议分支（含千问3单结果）、字幕/Server测试通过；38项相关前端测试、typecheck、定向ESLint通过。浏览器确认两个选项及切换；未进行本轮付费云调用，两代模型既有真实demo记录见2026-10-15调研。

字幕设置现采用自动保存：开关/模型变更立即保存，API Key输入结束稍后或失焦保存。按钮“测试”会先保存当前输入，再测试所选识别模型的上传权限；完整识别与翻译以任务结果为准。关闭功能保留配置。


2026-10-16：字幕弹窗成品复用 AI 整理的可展开历史列表；选择器统一胶囊样式，底部取消关闭按钮，重新生成文案简化。AppShell 观察 GET /api/subtitle-jobs 的持久任务快照；侧栏与播放/AI整理相同区域显示进度，点击按 movieId/fileId 恢复弹窗，关闭弹窗不停止观察。断线保留最后快照；无新增配置或迁移。

AI 用量统计的时间范围支持「今天」及近 7／30／90 天。「今天」按客户端本地当天零点起算；用量汇总、执行记录、审计记录和翻页共用该起点。`GET /api/ai/usage` 与 `GET /api/ai/audit` 可传 RFC3339 `since`，优先于 `days`。


<a id="task-center"></a>
## 任务中心

侧栏底部的“任务中心”显示 AI 字幕与 AI 整理的执行中数量，点击进入任务列表。可按进行中、需处理、历史和类型筛选，任务列表按页展示，默认每页 20 条，可在底部选择 20、50 或 100 条并使用上一页/下一页；切换筛选或条数回到第一页，每页条数随当前页面 URL 保留。自动刷新只更新当前页。点击列表中的任务在当前页打开详情弹窗，查看当前阶段、真实计数、创建及最近更新时间，不切换路由。弹窗内容独立滚动，关闭后保留列表筛选、当前页和滚动位置，键盘焦点回到原任务。关闭详情不取消任务。已有 `/tasks/:taskKey` 深链接仍可直接打开兼容详情页。

字幕仍从影片详情发起，整理仍从资料库发起。字幕入口与任务中心共用详情弹窗：无执行中任务时先选择文件、音轨及翻译模型，提交后在同一弹窗内切换到统一任务详情；已有执行中任务则直接打开详情。“发起与历史”可返回配置并选择该文件的任意历史任务，包括失败记录。进度、取消确认、重试、成果预览/下载和本机定位均复用任务中心，关闭不取消后台执行。完成/问题消息仍可进入对应任务。整理详情可查看逐片结果、失败原因和整理依据。“只看已加载的问题项”不会搜索尚未翻页的记录。

取消保留已有成果；重试由原业务检查点和有效期决定；整理撤销保留后续人工修改并报告冲突。上述操作均需确认，远端连接只读，AI 整理另受 AI 写入开关限制。断线保留最近快照并禁用写操作，恢复连接后重新查询。历史阶段耗时没有记录时不推算；各阶段计数单位可能不同。

部署需更新并重启 Server，并更新 Web/Desktop 前端。新增 `/api/task-center/summary`、`/api/task-center/tasks` 和任务详情三个只读接口，无新增配置或数据库迁移；旧 Server 不支持时显示读取失败，不将其伪装为空历史。历史来自当前 Server 既有持久记录，删除过的整理历史不会恢复。

首版不包含扫描、批量刮削或导入。源码、相关前端/Go测试及生产前端构建已验证，安装包跨平台/跨 Server 场景仍需后续验收；本轮未发布。完整证据见 [实施记录](plan/2026-10-16-ai-task-center-requirements.md#14-首版实现与验证2026-10-17)。


## Book AI metadata

漫画库与写真库沿用影片的 AI 整理入口：单本从详情页「更多 → AI 整理」或列表卡片右键「AI 整理」发起；多本先进入「批量管理」，勾选作品后点击底部「AI 整理」。先在设置 → AI 配置模型、开启 AI 并允许写入；需 Web API 模式和新版 Server。在 Server 本机连接中核对本次范围，再点击「确认并开始」。普通列表工具栏没有独立 AI 整理按钮；批量模式未选作品时按钮不可用，只提交已选作品，每任务 1–600 本。提交后可继续浏览，或进入任务中心查看。

后台识别完成后，任务进入「待确认」，显示在任务中心的 AI 整理分类和「需要处理」列表。打开任务详情，核对原值、译文主标题、人物/社团及标题中的证据，勾选后「确认应用」或「忽略」。每页 25 本，可选择本页待确认项批量处理。漫画区分作者和社团，写真区分模特与摄影师；名字保留原文，资料不足时显示待核对说明，不读取图片、不联网补全身份。

识别固定使用发起时的库类型：写真只提取模特/摄影师，漫画只提取作者/社团；标题疑似属于其他类型时保留说明，不擅自把人物换成另一种角色。模型结果不符合格式、角色或标题证据规则时，后台最多自动纠正一次，共用原请求超时并计入 AI 用量。仍不合规时，任务详情显示结果校验失败；连接失败和输出截断分别提示原因。历史任务未记录具体原因时只提示重试，不一概归因于 AI 设置。书库识别及校正不再设置固定的 4,096 tokens 输出上限，输出额度由模型服务决定，以兼容需要推理额度的模型；仍保留两分钟请求期限、结果长度和证据校验。模型服务自身截断时仍报告失败，不应用不完整结果。

批量确认应用共用全局 AI 写入额度，默认每分钟 10,000 次；设置 → AI 支持 1–1,000,000 次。已有显式配置会保留，升级后仍为旧额度时可直接调高。达到限额时，任务详情显示 60 秒倒计时，随后用同一条结果和版本继续应用，不重新识别、不重复提交已成功项。可点击「停止等待」；关闭详情、切换任务或失去写权限也会停止后续应用。每条最多等待重试 3 次，持续限流时暂停并保留剩余选择，稍后可继续确认。

提案持久保存，关闭页面或重启 Server 后仍可继续确认。确认不会重新调用模型，也不会因为识别时的票据过期要求重跑。原资料若发生变化，会拒绝该项写入并标记冲突；使用任务的「重试未完成部分」重新识别。取消会停止尚未完成的识别并保留已有结果；重试不会重新处理已应用或已忽略项。写入频控仍遵循设置 → AI，失败项保留以便稍后处理。

确认后译文作为展示标题，原文主标题和角色保存为独立资料，支持详情查看和自由文本搜索。漫画卡片底部优先显示已确认作者，写真卡片底部优先显示已确认模特，与个人标签合并去重、最多显示 3 个，其余显示 +N；长名称可悬停查看完整内容。详情中的漫画作者与写真模特以可点击标签展示，点击沿用当前库的精确标签筛选，也可叠加关键词。已确认的历史资料立即支持此操作，无需再次识别；待确认提案不参与标签筛选。人物标签随已确认资料更新，不复制进个人标签；手动添加的同名标签独立保留。详情和任务确认预览不展示社团、摄影师字段，已有资料仍保留。原始标题、文件名、个人标签和媒体文件不变，重新扫描保留确认资料。来源快照和提案版本在应用时检查，作品资料、应用回执和任务状态原子提交；网络重试不会覆盖后续人工修改。

任务复用现有后台整理 worker、任务中心及 AI Action/确认网关。接口为 `POST /api/ai/book-organizations`、`GET /api/ai/book-organizations/{jobId}/items`、`POST /api/ai/book-organizations/{jobId}/{cancel|retry|review}`；review 提交 `bookId`、`revision`、`decision: apply|discard`，写操作仅允许 Server 本机连接。任务中心键为 `book-organize:{id}`，分类仍为 `organize`。迁移 0068 保存资料，0069 保存任务/提案，无新 library-config 字段。更新后需重编译并重启 Server。

Mock 立即提供明确标记的模拟任务和提案，结果保存在当前浏览器 localStorage，不调用真实模型。真实识别质量尚需实际标题验收。实施与验证记录见 [写真与漫画 AI 资料整理](plan/2026-10-17-book-ai-metadata.md)。

## Movie AI organization confirmation

2026-10-17：影片详情／右键和批量已选的「AI 整理」先显示确认弹窗，逐部展示标题与番号；默认勾选标签，可独立或组合勾选标题、简介翻译。至少选择一项，点击「确认并开始」后创建任务并关闭弹窗，状态和记录在任务中心查看。取消不创建任务；提交失败保留选择供重试。全库题材整理入口继续使用原有范围管理。

翻译目标为提交时的界面语言。译文替换用户展示标题／简介，保留刮削原文；原文或用户字段在模型执行期间发生变化时，该项报告冲突而不覆盖。每个字段独立保存检查点，重启恢复和失败重试保留成功字段。空原文跳过并报告问题。任务中心的「撤销标签整理」仅撤销标签，保留译文。Mock 使用明确标记的模拟文本，不调用模型。

需更新并重启 Server（自动执行0067迁移）及重新构建前端。既有 POST /api/ai/tag-organizations 新增 tasks 数组（tags/title/summary）；省略保持旧标签行为。无新增端点或 library-config 配置。


## Book storage directory removal

漫画库和写真库移除存储目录后，不再被其他已配置目录覆盖的作品会立即退出列表与搜索；旧详情也不可继续访问。移除操作保留磁盘文件及作品的标题、AI 资料、收藏、评分、标签、备注和阅读进度，重新添加目录并扫描相同文件可恢复显示。若父子目录同时存在，仍由另一个目录覆盖的作品继续显示。

新版 Server 的迁移 0070 会修复旧版本移除目录后遗留的无关联作品；需更新并重启 Server，同时更新前端。迁移不删除源文件或作品资料，无新增配置项。详见 [实现与验证记录](plan/2026-10-17-book-path-removal.md)。


## Android 媒体加载优化（2026-11-23 第一批源码）

新 Android 首页请求 `/api/homepage/recommendations?include=cards`，新 Server 一次返回所需卡片摘要；旧 Server 不返回 cards 时，手机继续最多 4 路详情请求并渐进显示。`cards: []` 表示有效空结果，不触发旧协议补请求。单条影片缺失跳过，鉴权失效仍中止并清空私有内容。

影片卡片和详情预览条按实际显示像素从 320/640/960 档派生图中选择；全屏图片和原始封面 URL 不变。Server 在浏览到本地资产时后台生成，完成后后续列表/详情响应才包含变体 URL；首访未生成时仍取原图，不承诺首次打开全部图片已变小。缓存位于配置 cacheDir 下的 `movie-images-v1`，限额 1 GiB，按访问更新淘汰顺序；源图片不删除。损坏/超大源保留原图能力，失败一分钟内不重复生成。远端预览代理缓存、扫描时预热和更大规模回填仍待后续。

媒体 API 新增只读 `POST /api/library/movies/summaries`，Body `{ "movieIds": ["id"] }`，1–50 个输入 ID、16 KiB body，响应 `{items, missingIds}`，不返回完整详情。Server-info 的 capabilities 声明 `movie-cards-v1`、`movie-image-variants-v1`。既有资产 GET 可带 `width=320|640|960`；变体过期或未就绪时 307 到原图，重定向 no-store。

诊断：影片列表响应的 Server-Timing 区分 sql/assets；首页与摘要批量请求分别返回 homepage/cards 处理耗时；派生图响应 X-Curated-Image-Cache 为 hit 或 pending。这些不包含手机解码、渲染和首帧时间。Android 已将协程取消连接到 Call.cancel，媒体流不再沿用 JSON 30 秒整体超时，保留连接/读超时。

源码完成不等于运行实例升级。先构建并验证新 Server，再与新 Android 联调；旧 Web/Electron 和旧 Android 字段保持兼容。本轮不自动覆盖正式包、安装或重启当前服务。前台 release 等价包 P50/P95 仍需实测，见 [详细计划与进度](plan/2026-11-23-android-media-loading-performance.md)。


## Android 播放启动协商（2026-11-23）

当前源码提供 `native-playback-v1`（`GET /api/server-info` 的 capabilities）。手机先用既有 `POST /api/library/movies/{movieId}/playback-session` 的 `mode: "plan"` 获取准确片源格式，再用 `mode: "auto"` 与版本化的 `nativePlayback` 选择播放方式；旧 GET/POST 行为保留。plan 不启动 FFmpeg 转码，返回的 token 绑定选中文件、size/mtime 和探测信息，auto 校验后再次检查文件访问权限并保留强制推流、时间戳保护和续播。

Android 首轮对单视频/单音频、8-bit H.264 或 HEVC Main、AAC-LC/MP3 的 MP4/MKV 做实际 MediaCodec 格式检查（含 profile/level、尺寸、帧率、码率和声道/采样率）。支持则请求 direct；明确不支持则请求转码；未知格式、10-bit/HDR 或多轨保留旧决策，发生明确解码错误时最多一次转码恢复。旧 Server 不声明能力时走旧 GET；鉴权/网络失败不伪装成旧版本。客户端固定原 Server/fileId 写回进度并在退出时有界关闭 session；HLS 本地位置与原文件时间分别换算。

诊断：Android Debug 日志记录 descriptor 与点击到 `onRenderedFirstFrame` 的耗时；新 POST 返回 `Server-Timing` 的 file/probe/playback 及 HLS queue/first_segment/prebuffer 阶段。详细 native 探测使用已有 size/mtime 内存缓存，尚未写入旧 SQLite 探测缓存；Server 重启后首次 native plan 可能重新探测。首次播放多出能力/计划请求，净收益需真机对照。没有降低现有软件转码预缓冲，未新增数据库迁移或 library-config 字段。

两端必须使用包含此改动的构建才能启用新协商；源码、测试与合成媒体通过不代表已安装、已发布或首帧达标。操作与待验收项见 `docs/plan/2026-11-23-android-media-loading-performance.md`。


### Android 大 MP4 索引起播（2026-11-23）

native-playback-v1 的支持源若 MP4 moov >4 MiB、推流可用、时间戳正常且可无损复制，则优先 remux-hls，reasonCode=native_large_mp4_index，避免手机先下载大索引。保持原文件与音视频编码；旧客户端、小索引、HEVC 不因此转码。只读扫描最多64个顶层box头；无新端点、配置或数据库迁移。大索引样本 的 moov 为16,650,985字节，无损封装服务端准备约1秒；手机首帧需另测。证据见媒体性能计划。

Android HLS 播放必须按 descriptor.mode 使用 Media3 的 application/x-mpegURL；直接透传服务端 application/vnd.apple.mpegurl 会错误进入 progressive extractor。本次已修正、构建并覆盖安装测试 APK；首帧结论以真机日志为准。

<a id="server-outbound-proxy-modes"></a>

## 网络与设备中的服务器连接与代理

### 服务器列表

首次连接、上次连接不可用或需要局域网发现时，可以使用独立的连接窗口。进入主界面后，在「设置 → 网络与设备 → 服务器列表」直接添加服务器，点击已保存条目旁的「连接」切换。确认切换后，Desktop 会先检查目标并加载新页面。取消或连接失败时保留原窗口。点击「打开连接窗口」仍可手动唤出引导页。

可在任一窗口确认忘记未连接的服务器。此操作移除本机记录，并清除此服务器在 Desktop 中的本地会话和缓存，服务器数据保持不变。当前连接需先切换到其他服务器才能忘记。

### 桌面端代理设置

在「设置 → 网络与设备 → 桌面端代理设置」直接选择「跟随系统」「不使用代理」或「手动代理」，点击「保存代理设置」。无法连接时也可在连接窗口打开「此设备设置」。两个入口共用同一份本机配置，保存后同步显示。实际连接和 Desktop 更新检查会在完全退出并重新打开 Desktop 后使用新设置。

连接远程 Server 时也能编辑本机代理，保存更改需在 Desktop 确认。主界面可读取已保存的代理模式和不含账号密码的手动地址。开机自启动仍由本机连接窗口单独管理。新功能需更新 Desktop 和 Server 提供的 Web 界面，浏览器和缺少对应接口的旧 Desktop 隐藏桌面代理卡片。

### 服务端代理设置

「设置 → 网络与设备 → 服务端代理设置」提供「系统代理」「手动配置」「不使用代理」。选择后点击「保存代理设置」；系统/手动模式保存后会测试连通性，也可单独测试 Google / JavBus。设置影响 Server 的刮削、图片下载、AI 请求及更新检查，与 Desktop 的本机代理设置独立。需要升级 Server 与前端；保存后后续请求生效，已建立的下载或流式连接继续使用原连接。

- 系统代理：读取运行 Server 的账户，而不是浏览器或远程 Desktop 所在机器。Windows 使用 Internet Options，支持 HTTP/HTTPS 分协议地址、SOCKS、绕过列表、PAC 与 WPAD；未配置代理时直连，显式 PAC 解析失败时报告错误，不自动绕过。作为服务运行时应配置服务账户的代理。
- macOS 系统模式读取活动网络服务的 HTTP/HTTPS/SOCKS 与绕过设置；自动配置脚本/自动发现暂不支持，会明确报错，可改用手动配置。
- Linux 等无统一桌面代理接口的平台使用 Server 启动时的 HTTP_PROXY / HTTPS_PROXY / ALL_PROXY / NO_PROXY（含小写形式）；修改启动环境后需重启 Server。系统模式没有配置代理时直连。
- 手动配置：填写 HTTP 或 SOCKS5 地址、端口和可选认证。模式不借用系统代理；不使用代理模式直接连接。回环地址保持直连。
- 旧配置未包含 mode 时，enabled=true 对应手动配置，false/缺省对应直连；升级不会自行开启系统代理。新配置以 mode 为准，enabled 继续返回给旧客户端。切换到系统/直连并保存会移除手动地址和认证字段。

现有 GET/PATCH /api/settings 与 POST /api/proxy/ping-google、/api/proxy/ping-javbus 的 proxy 对象增加可选 mode（system/manual/direct）；不新增公共端点。仅在确认直连本机 Server 时显示「服务端代理设置」。远程连接无法更改或探测服务端代理。
