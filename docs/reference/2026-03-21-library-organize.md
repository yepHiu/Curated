# 库目录整理与周期扫描

## 影片迁移与重新扫描

[本机迁移](../guide.md#transfer-movies-between-storage-directories)与影片扫描串行。迁移将保留原件和已发布但尚未切换的副本按路径、文件身份、大小和修改时间登记。匹配时扫描跳过，不重复入库。已切换目标正常参与在盘检查与失联恢复，自动整理保留其落盘路径。替换文件不继承原身份的保护。无需新增 `library-config.cfg` 配置。

## LTX 版本与整理命名

自动整理在移动前检查视频文件名，忽略目录名和大小写。带有 LTX 字样的文件整理为 `{番号}/{番号}-LTX.ext` 或 `{番号}/{番号}-CDn-LTX.ext`，番号本身已含 LTX 时不重复添加。若目标已被另一个文件占用，保留源路径并登记。手动补标只更新资料库，不改磁盘文件名。无需新增配置。

## FC2 元数据来源与现有配置（2026-10-06）

不新增 `library-config.cfg` 字段。FC2 的 `auto-cn-friendly` / `auto-global` 策略使用 Javten（`fc2hub`）、FC2 官方（`FC2`）、PPVDataBank、JavDB 专用来源；显式单源只用指定来源，自定义链只查询其中的 FC2 兼容来源，没有兼容来源时沿用自动 FC2 来源。JavDB 当前适配仅支持 FC2，不进入普通影片自动链。最多两路并发、45 秒总预算，成功来源按优先级补齐字段，图片保留原来源 Referer。403/验证页进入五分钟自动冷却，单源重试可以重新访问。保存代理后该客户端下一次请求读取新值；源码行为需重新编译并重启/升级 Server。操作与在线验证见 [guide](../guide.md#fc2-metadata-sources)。

## HLS 硬件加速（2026-12-22）

`library-config.cfg` 沿用 `player.streamPushEnabled` 和 `player.hardwareDecode`，两项均开启时才尝试硬件转码。`player.hardwareEncoder` 支持 `qsv`（Windows 和 Linux）及 `vaapi`（Linux Intel），默认 `auto`，`software` 跳过硬件探测。`encoderStatus` 只在运行时返回。渲染节点通过部署环境指定，详见[核显配置](../guide.md#intel-核显转码)。

## Comic library settings keys

The optional comic module uses separate keys in `config/library-config.cfg`; they do not replace or overload movie library settings.

| Field | Default | Meaning |
|------|---------|---------|
| `comicLibraryEnabled` | `false` | Enables comic routes and frontend comic navigation. When false, comic entry points stay hidden. |
| `autoComicLibraryWatch` | `true` | Enables independent fsnotify-driven comic scans when `comicLibraryEnabled=true` and the global `libraryWatchEnabled` gate permits watchers. |
| `defaultComicImportLibraryPathId` | empty | Comic library path id used by `POST /api/import/comics`. |
| `comicReader` | `{ "mode": "page", "fit": "contain", "direction": "ltr" }` | Global comic reader defaults. `mode` is `page` or `scroll`; `fit` is `contain` or `width`; `direction` is `ltr` or `rtl`. |
| `comicCache` | `{ "maxBytes": 2147483648 }` | Separate comic cache limit. `0` normalizes to the default 2GB; negative values mean unlimited. |

Comic archive behavior:

- Supported archive extensions are `.zip` and `.cbz`.
- Supported page image extensions are `.jpg`, `.jpeg`, `.png`, `.webp`, and `.gif`.
- The first naturally sorted image is the cover.
- Comic import copies archives into `defaultComicImportLibraryPathId`, never deletes the source archive, and never overwrites conflicts.
- Comic auto watch scans existing `.zip` / `.cbz` archives placed under configured comic roots. It does not copy files and does not watch movie library paths.
- Comic cache cleanup deletes only comic cache files/index rows and must not delete source `.zip` / `.cbz` archives.

## Photo library settings keys

The optional photo book module uses separate keys in `config/library-config.cfg`; they do not replace or overload movie or comic library settings.

| Field | Default | Meaning |
|------|---------|---------|
| `photoLibraryEnabled` | `false` | Enables photo routes and frontend photo navigation. When false, photo entry points stay hidden. |
| `autoPhotoLibraryWatch` | `true` | Enables independent fsnotify-driven photo scans when `photoLibraryEnabled=true` and the global `libraryWatchEnabled` gate permits watchers. `photowatch` listens to configured photo roots for `.zip` / `.cbz` changes and queues `scan.photos`. |
| `defaultPhotoImportLibraryPathId` | empty | Photo library path id used by `POST /api/import/photos`. |
| `photoViewer` | `{ "mode": "page", "fit": "contain", "direction": "ltr" }` | Global photo viewer defaults. `mode` is `page` or `scroll`; `fit` is `contain` or `width`; `direction` is `ltr` or `rtl`. |
| `photoCache` | `{ "maxBytes": 5368709120 }` | Separate photo cache limit. The cache endpoints and concrete cache cleanup are pending the photo content/backend slice. |

Photo library current slice:

- Configured roots are stored in the independent `photo_library_paths` table.
- Implemented APIs include `GET/POST/PATCH/DELETE /api/library/photos/paths`, `POST /api/library/photos/scans`, `GET /api/library/photos`, `GET /api/library/photos/{photoId}`, and page image/thumbnail routes under `/api/library/photos/books/{photoId}/...`.
- Scanned books/pages are stored in independent `photo_books`, `photo_pages`, `photo_tags`, `photo_book_tags`, `photo_viewing_progress`, `photo_viewing_preferences`, and `photo_cache_entries` tables.
- Photo path changes call independent `ReloadPhotoLibraryWatches`; the photo watcher must not touch comic watchers or queue `scan.comics`.

## 持久化：`config/library-config.cfg`

本机运行配置继续写入 `config/library-config.cfg`，该文件不纳入版本控制，也不得进入正式发布包。
仓库中的 `config/library-config.example.cfg` 是唯一受 Git 管理的脱敏发布示例；release 组装会校验其
内容必须匹配安全基线，再复制为 `resources/app/runtime/config/library-config.example.cfg`。

与 `-config` 指向的服务端主配置（HTTP 地址、数据库路径等）**分开**存放。文件为 **JSON**，用于可持久化的「库行为」开关；后续可把更多设置项合并进同一文件（写入时保留未知键）。

| 字段 | 说明 |
|------|------|
| `aiProvider` | 当前 OpenAI 兼容模型的 name/kind/baseUrl/apiKey/model/contextWindow。可选 alternatives 数组保存相同字段的备用配置，省略保留，传空数组清空。切换时一并写入当前和备用配置。各套密钥均保存在文件中；contextWindow 为总上下文 tokens，省略或旧配置 0 默认 65536，界面与 PATCH 接受 32768–2097152 整数，用于整理与选用该模型的字幕翻译；经 `GET/PATCH /api/settings` 保存，密钥不进入发布样例。 |
| `aiGovernance` | 正式 Settings → AI；`GET/PATCH /api/ai/settings` 保存 enabled（默认 false）、readOnly（默认 false）、privacy（auto/minimal）、stepLimit（保留旧值，专项任务和 MCP 均忽略）、writePerMinute（1–1,000,000，默认 10,000，全局；已有显式值保留，可在设置中调高）、retentionDays（7–365，默认 30）。保存策略停止受控的生成请求，不中断字幕翻译。不自动迁移浏览器启用状态。 |
| `organizeLibrary` | 默认 **`true`**（若文件不存在或省略该字段，启动时也按 `true` 处理）。`true`/`false` 由前端 **Settings → 整理入库** 通过 `PATCH /api/settings` 更新，成功后**原子写回**本文件。 |
| `metadataMovieProvider` | 影片 Metatube 源；空字符串表示自动。由设置页或 `PATCH /api/settings` 更新。 |
| `defaultImportLibraryPathId` | 默认导入目标库路径 id。由设置页「影片存储」或 `PATCH /api/settings` 更新；`POST /api/import/movies` 会把浏览器选择的影片复制到该库根目录下，不移动或删除源文件。 |
| `backupDirectory` | 最近一次通过设置页成功创建备份时使用的绝对目录。只保存目录，不保存自动生成的包文件名；每次创建仍生成新的 UTC 时间戳文件名。空字符串或缺省表示使用默认目录：正式版 `<Curated 用户数据目录>/backups`（Windows 为 `%LOCALAPPDATA%\Curated\backups`，跟随 `CURATED_DATA_DIR`），开发版为绝对 `backend/runtime/backups`。自定义目录优先；`GET /api/settings` 返回实际生效路径，但只读查询不创建目录或写回配置。`PATCH /api/settings` 写空可恢复默认，成功创建备份后仍记住所用目录。 |
| `autoActorProfileScrape` | 默认关闭。在「设置 → 元数据 → 自动刮削演员资料」开启后，影片刮削成功时和后台分批检查时会为缺少头像的演员补刮，保留已有简介等资料。 |
| `autoLibraryWatch` | 默认 **`true`**。为 **`true`** 且主配置允许目录监听时，库根下新文件经 **fsnotify** 防抖后会触发与 **`POST /api/scans`** 同类的扫描链（任务元数据常带 `trigger: fsnotify`），并可能对新增条目排队刮削。为 **`false`** 时**不**因监听排队扫描；**手动扫描、周期 `autoScanIntervalSeconds` 全库扫描**不受影响。由设置页「自动刮削元数据」或 `PATCH /api/settings` 的 `autoLibraryWatch` 更新。 |
| `autoComicLibraryWatch` | 默认 **`true`**。为 **`true`** 且漫画库已启用、主配置允许目录监听时，漫画存储路径下新增或变更的 `.zip` / `.cbz` 会经独立漫画 watcher 防抖后触发 `scan.comics`（任务元数据常带 `trigger: fsnotify`）。为 **`false`** 时不因监听排队漫画扫描；手动漫画扫描与漫画导入后的扫描不受影响。 |
| `autoPhotoLibraryWatch` | 默认 **`true`**。为 **`true`** 且写真库已启用、主配置允许目录监听时，独立写真 watcher 会监听写真存储路径下新增或变更的 `.zip` / `.cbz`，并经防抖后触发 `scan.photos`。 |
| `photoLibraryEnabled` / `defaultPhotoImportLibraryPathId` / `photoViewer` / `photoCache` | 写真库开关、默认导入目标、浏览器默认设置和缓存上限；由设置页「实验性功能 → 写真库 Beta」或 `PATCH /api/settings` 更新。写真路径列表来自独立 SQLite 表 `photo_library_paths`。 |
| `launchAtLogin` | 默认 **`false`**。Windows 独立 Server 首次安装时勾选开机自启，会在当前资料库写入 `true`。升级和重装保留已有设置。后续由设置页「通用」或 `PATCH /api/settings` 更新，在支持的 Windows 运行时中会同步当前用户 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` 项，命令行为 `curated(.exe) -mode tray -autostart`。Windows 登录触发的这次启动会**静默进入托盘**，只拉起本地服务与托盘图标，**不会自动打开浏览器页面**。 |
| `lanEnabled` | 默认 **`false`**。由设置页「网络」或 `PATCH /api/settings` 更新。为 **`true`** 时启动会把 loopback/`0.0.0.0` 监听改成 `0.0.0.0:<port>`；关闭时强制绑回 `127.0.0.1:<port>`。不要求应用 PIN。改绑需**完全退出** Curated 后重新打开，只关窗口不够。 |
| `autoDownloadUpdates` | 默认 **`false`**。由设置页「通用」或 `PATCH /api/settings` 更新；开启后，启动阶段的后台更新检查若发现较新的 installer，会自动下载并完成 SHA256 校验；安装仍须用户在 Settings -> About 显式确认，不会自动静默安装。 |
| `logDir` | 兼容旧配置的字段，现已忽略自定义值，日志固定使用应用默认目录：release 为 `LOCALAPPDATA\Curated\logs`，dev 为 `backend/runtime/logs`。保存日志策略时移除此键；旧目录文件保留原处。设置页仅在本机 Desktop 提供「打开日志目录」，不再提供路径编辑。 |
| `logFilePrefix` | 日志文件名前缀，默认行为见 `internal/logging`（省略或空则使用 `curated`）。设置页不写入该键，需手写本文件或主配置。 |
| `logMaxAgeDays` | 日志文件保留天数；`0` 或省略时由日志模块使用默认（7 天）。 |
| `logLevel` | Zap 级别（如 `debug`/`info`/`warn`/`error`）；非法值会导致启动合并失败。 |

路径解析：在 `backend` 目录下启动时为 `../config/library-config.cfg`，否则为 `config/library-config.cfg`（相对当前工作目录）。

## 目录监听（fsnotify）与主配置

| 主配置字段 | 说明 |
|------------|------|
| `libraryWatchEnabled` | `null`/省略视为**开启**监听；显式 `false` 时**不**启动 fsnotify（与 `autoLibraryWatch` 无关，总闸在 yaml）。 |
| `libraryWatchDebounceMs` | 合并监听事件的防抖毫秒数；`0` 使用默认（约 1500ms）。 |

增删改影片库路径后，HTTP 层会尝试 **`ReloadLibraryWatches`**；增删漫画库路径后会尝试 **`ReloadComicLibraryWatches`**，使监听目录与数据库中的根路径一致。增删写真库路径后会尝试 **`ReloadPhotoLibraryWatches`**，由独立 `photowatch` 重建写真存储路径监听并在新增或变更归档时排队 `scan.photos`。

## 配置（Curated 后端主 JSON，`-config`）

| 字段 | 说明 |
|------|------|
| `organizeLibrary` | 可选。若存在，先被读入主配置；启动时再由 `library-config.cfg` **覆盖**（若库设置文件含该键）。行为：`true` 时将视频整理到 `{父目录}/{番号}/{番号}.扩展名` 并写入 NFO/海报等到该番号目录；`false` 时资产在 `cacheDir/{movieId}/`。 |
| `autoScanIntervalSeconds` | 大于 `0` 时，按该间隔（秒）对库路径自动执行一次与 `POST /api/scans` 相同的全量扫描。`0` 表示关闭。 |

同一时间只允许 **一个** 库扫描在跑：手动 `POST /api/scans`、stdio `scan.start` 与周期扫描共用互斥；若已有扫描进行中再次触发，HTTP 返回 **409 Conflict**（`COMMON_CONFLICT`），stdio 返回对应错误响应。

## 风险

- 会 **移动/重命名磁盘上的视频文件**，请先备份重要数据。
- 若目标路径已存在其他文件，该条目会跳过并记录原因（避免覆盖）。
- 文件被播放器占用时移动可能失败。

## 番号识别

文件名清洗与解析见 `internal/scanner/number.go`（含站点前缀、`-C` 等后缀处理）。

## 漫画与写真 Beta 开关（2026-09-10）

两个库均在「设置 → 实验性功能」提供默认关闭的独立开关。启用后才显示对应路径、自动扫描、阅读/浏览和缓存设置；允许先开启再添加路径。关闭后保留 `library-config.cfg` 设置、SQLite 路径和索引、源文件，但隐藏入口和配置并停止相应 watcher。手动扫描仍要求该库启用且已配置路径。

Web 模式的开关和偏好由 `PATCH /api/settings` 原子持久化。写真缓存上限目前仅保存为预留配置，缩略图由独立有界内存缓存生成 420px JPEG，尚无磁盘缓存清理；默认写真导入路径由「添加媒体 → 添加写真」使用，上传 ZIP/CBZ 后排队独立写真扫描。新表迁移为 0046 / 0047 / 0048。

2026-09-11：写真缩略图内存 LRU 上限固定为 32 MiB，不使用 `photoCache.maxBytes`（该项为未来磁盘缓存配置）；进程重启释放缓存，再访问时按需生成。

## 浏览器插件联动（2026-09-23）

`library-config.cfg` 的 `browserPluginEnabled` 默认为 `false`，在设置 → 网络修改，经 GET/PATCH `/api/settings` 读写。保存后立即控制插件请求，无需重启。开启后无需凭证提交愿望单；关闭保留已有条目并返回 `403 BROWSER_PLUGIN_DISABLED`。该偏好与 `lanEnabled` 独立，不改变 HTTP 监听地址。


### 2026-09-26：默认导入目录的本机管理边界

`library-config.cfg` 中 `defaultImportLibraryPathId`、`defaultComicImportLibraryPathId`、`defaultPhotoImportLibraryPathId` 的格式和持久化位置不变。通过 HTTP 修改这三个字段仅允许服务器所在电脑的 loopback 直连；远程请求返回 `403 LIBRARY_PATHS_READ_ONLY`，混合 PATCH 不部分保存。三个库的路径增删改、影片 reveal/rebind 同样限本机。远程界面只展示存储路径和默认目录，上传仍使用服务端配置的目标。参见操作指南 Remote storage directory access。

## 远程配置边界（2026-09-27）

`library-config.cfg` 中的全局配置经 `PATCH /api/settings` 修改时要求 Server 本机直连；远程端返回 `403 SERVER_SETTINGS_READ_ONLY`，在任何字段写入前拒绝整个请求。整理、监听、刮削、代理、AI、播放/阅读默认值、缓存、日志、导出及更新开关不再在远程设置提供编辑入口。当前设备偏好和常规业务操作保留。配置格式不变，无迁移；详见 [操作手册](../guide.md#remote-settings-access)。


### 1.7.0 discovery preference

`library-config.cfg` additionally persists `discoveryEnabled` (default true). It only advertises when LAN is enabled and actually listening; restart Server after changing. This setting does not grant access or replace PIN authentication. Desktop proxy/login preferences are separate local settings.

## AI subtitle settings and files — 2026-10-16

`library-config.cfg` 新增 `subtitleProvider`：

```json
{"subtitleProvider":{"enabled":false,"apiKey":"","translationModel":"configured-ai"}}
```

`translationModel` 仅支持 configured-ai、qwen-flash、qwen-plus；密钥保存在 Server 配置，读取设置只返回 apiKeyConfigured，不回显。PATCH 省略 apiKey 保留，空字符串清除。配置操作仅 Server 本机可用，与专项操作权限独立。

每个视频的最终字幕与阅读文本在同目录 `sub/` 中，以视频stem命名；冲突使用任务后缀，保留原文件。临时音频和JSON对白在cacheDir/subtitle-jobs，不进入媒体目录。扫描仍仅识别已有媒体扩展名，sub中的SRT/TXT不作为影片导入。普通整理在移动视频后只复制登记且hash匹配的成品并更新索引，旧文件保留；复制失败保留旧资产以便恢复，不删除用户或其他影片字幕。记录删除保留磁盘成品，永久删除只删除已登记且内容未变化的字幕。离线路径迁移同一事务同步字幕源路径，需将sub随媒体搬迁，跨平台真实恢复仍待验收；不要以整目录递归删除sub处理字幕生命周期。

### 可选字幕识别模型（2026-10-16）

字幕识别模型改为右侧下拉：千问3.1文件转写 `qwen-audio-3.1-asr-flash-filetrans`（默认）和千问3文件转写 `qwen3-asr-flash-filetrans`。`subtitleProvider.recognitionModel`随设置保存；旧配置缺失默认3.1。任务创建时冻结recognitionModel，重试/恢复继续使用原模型，旧任务缺失仍按3.1处理。上传授权使用对应模型；3.1提交file_urls/language_hints并解析results，3提交file_url/language并解析result。测试密钥按当前已保存的识别模型检查上传授权。无新增端点/数据表，识别模型进入任务JSON元数据。

配置校验、两代协议分支（含千问3单结果）、字幕/Server测试通过；38项相关前端测试、typecheck、定向ESLint通过。浏览器确认两个选项及切换；未进行本轮付费云调用，两代模型既有真实demo记录见2026-10-15调研。

## Server proxy.mode（2026-11-24）

`library-config.cfg` 的 `proxy` 支持 `mode: "direct" | "system" | "manual"`。缺少 mode 时沿用 enabled：true=manual，false=direct。新安装默认直连，不自动改变旧配置；显式 mode 优先。manual 需要有效 HTTP/HTTPS/SOCKS5 URL，可选 username/password；system/direct 保存时清除这些字段，enabled 同步为 mode != direct。非法模式/地址拒绝保存。

示例：`{"proxy":{"mode":"system","enabled":true}}`；手动：`{"proxy":{"mode":"manual","enabled":true,"url":"http://127.0.0.1:7897"}}`；直连：`{"proxy":{"mode":"direct","enabled":false}}`。

系统设置属于运行 Server 的账户；Windows 支持静态、PAC/WPAD 与绕过规则，macOS 支持静态规则（自动脚本会报错），其它平台使用启动环境。保存后后续请求生效；详情见 [代理操作说明](../guide.md#server-outbound-proxy-modes)。不新增数据库迁移。

## MCP Server (`mcp`) — 2026-11-29

`library-config.cfg` 新增 `mcp` 字段，用于配置外部 Agent 的 MCP 服务，支持本机及开启 `lanEnabled` 并已监听的局域网直连（与专项 AI 开关和 LLM Provider 相互独立）：

```json
{"mcp":{"enabled":false,"writeEnabled":true,"maxWritesPerMinute":60,"maxWritesPerBatch":200,"privacy":"sanitized","tokenHash":"","tokenHint":"","tokenSetAt":""}}
```

- `enabled`：默认 `false`，热生效无需重启。
- `writeEnabled`：省略时默认 `true`。保存为 `false` 后立即进入只读模式，升级与重启保留此值。开启后允许受事务级行快照保护的非破坏性 SQLite 写入（影片个人数据/评论、题材/视图、漫画/写真元数据与评论、演员标签与外链），不触碰磁盘文件、删除/回收站或系统设置。
- `maxWritesPerMinute`（默认 `60`，范围 `1–999`）与 `maxWritesPerBatch`（默认 `200`，范围 `1–999`）：写入速率与单批次数量护栏。
- `privacy`：仅允许 `sanitized`（默认，始终剥离本机路径）或 `minimal`（进一步剥离标题、简介与个人笔记），永不开放 `full`。
- `tokenHash` / `tokenHint` / `tokenSetAt`：仅持久化 Bearer Token 的 SHA-256 十六进制哈希、脱敏尾号和 UTC 签发时间，绝不落盘明文令牌。
- 数据库迁移 `0071_mcp_snapshots.sql` 新增 `mcp_snapshot_batches` 与 `mcp_snapshot_entries`，每次 MCP 写入在同一事务内原子记录前后状态并支持单条/整批/时间点前热回滚与冲突检测。

## 带盘换机时的库设置

迁移包保存漫画与写真库开关、阅读偏好和萃取导出偏好。候选库初始关闭自动整理、各库监听触发的扫描和自动演员刮削，默认导入目录待重新选择。切换时从 B 当前设置继承网络、代理及服务参数，各库保留自己的库级设置。候选库的 `library-config.cfg` 与其数据库同目录。 [换机操作](../guide.md#moving-an-existing-movie-library-to-another-server)
