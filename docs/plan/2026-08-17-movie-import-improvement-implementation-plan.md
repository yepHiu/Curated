# 「添加影片」保留并完善 — 实施计划

- 日期：2026-08-17
- 决策来源：`2026-08-17-movie-import-optimization-research.md` §8（保留功能 C2 路线 + 入口弱化；LAN 远程上传真实但低优先级）。
- 原则：不新增大块架构；让既有断点续传后端（4 张表、janitor、恢复机制）第一次产出真实用户价值；顺手修掉调研发现的缺陷。
- **进度（2026-08-17）：M1、M2、M3 已完成并通过全量测试**（后端 `go test ./...` / `go vet`，前端 typecheck / lint / Vitest 全绿）。实现比计划更省的两处：分块明细直接来自内存 session 的 chunks 映射（恢复流程会重建），未新增 repository 查询；空间探测抽为共享包 `internal/diskutil`，backup preflight 同步改用。
- **M3 落地摘要**：会话账本 `src/lib/movie-import-upload-ledger.ts`（localStorage `curated-movie-import-uploads-v1`，24h TTL 修剪、损坏载荷自清理、`relativePath+size+lastModified` 指纹精确集合匹配）；`endpoints.ts` 的 `importMovies` 新增 `resumeUploadId`（GET 状态 → 校验 `uploading` → 按 `chunks` 明细跳块 + 从 `bytesReceived` 起算进度 → commit）与 `onUploadSessionCreated` 回调，并暴露 `getMovieImportUpload` / `deleteMovieImportUpload`；服务层契约新增 `listResumableMovieImports()` / `abandonMovieImportUpload()`（Web 适配器实现账本对账与 404/终态清理，Mock 恒空）；`MovieImportDialog` 打开时加载"可继续的上传"（文件数/大小/已接收百分比/有效期），选中文件与会话指纹完全匹配时展示提示并把提交切到续传，放弃采用两次点击确认。跳块前校验本地文件 size 与会话记录一致、已存分片 offset/size 与本地切块布局一致，不一致时明确报错引导新建导入。M4（并发分块、统一进度视图）未开始。

## 里程碑总览

| 里程碑 | 内容 | 规模 | 价值 |
|---|---|---|---|
| M1 | 入口弱化（按钮样式） | 极小（1 文件 + 快照更新） | 降低入口存在感 |
| M2 | 后端第一批：session 状态暴露分块明细 + 磁盘空间预检 + 扩展名统一 | 中（3 个后端改动点） | 修复静默失败缺陷；为续传铺路 |
| M3 | 前端续传完整实现（会话账本 + 恢复 UI + 精确跳块） | 大（前端核心工作） | 断点续传兑现价值 |
| M4 | 可选增强：并发分块上传；导入→扫描→刮削统一进度视图 | 中 | 性能与体验 |

依赖关系：M3 的"精确跳块"依赖 M2 的分块明细接口；M1、M2 相互独立可并行。

---

## M1 入口弱化

现状：`src/components/jav-library/MovieImportDialog.vue:233-239` 触发按钮为 `variant="default"`（`bg-primary` 主题色），是顶栏右侧按钮组（`AppShell.vue:887-905`）里唯一非 ghost 的按钮。

方案：与旁边主题切换按钮同一视觉语言——

```vue
<Button
  data-import-trigger
  type="button"
  variant="ghost"
  class="min-h-11 rounded-full text-muted-foreground hover:bg-muted/70 hover:text-foreground lg:min-h-9"
  :aria-label="t('import.trigger')"
>
```

- 忙碌态进度环同步调整：`text-primary-foreground` → `text-foreground`、轨道 `text-primary-foreground/35` → `text-foreground/35`（ghost 底上 primary-foreground 不可见）。
- 备选：`variant="secondary"`（`bg-secondary`，弱化但仍为填充按钮）——若 ghost 在实际视觉中过弱再切换，改动同样只有一行。
- 验收：亮/暗主题下按钮不抢视觉焦点；hover 有反馈；`MovieImportDialog.test.ts` 断言 `variant` 的用例同步更新。

## M2 后端第一批

### M2.1 session 状态暴露分块明细（M3 的前置）

现状：`GET /api/import/movies/uploads/{uploadId}`（`movie_import_upload_handlers.go`）只返回每文件 `bytesReceived`/`complete`（`contracts.go:972-980`），前端无法得知哪些块已落盘，只能假设"连续前缀"。

改动：
- `MovieImportUploadFileDTO` 增加 `Chunks []MovieImportUploadChunkDTO`（`index/offset/size`），GET 与 create 响应均填充。
- `storage/movie_import_upload_repository.go` 新增 `ListMovieImportUploadChunks(uploadID, fileID)`（表 `movie_import_upload_chunks` 已有 `idx_movie_import_upload_chunks_range`）。
- 量级安全：chunk 数 = ceil(size/32MB)，100GB 文件约 3,200 条，JSON 体积可接受；如担心可在 DTO 上懒加载（仅 GET 时填充）。
- `src/api/types.ts`、`guards.ts` 同步 DTO。

### M2.2 磁盘空间预检

现状：multipart 与 session 两条路径都**没有**事前空间检查，写满后靠错误字符串分类成 `IMPORT_NOT_ENOUGH_SPACE`；`createSizedStagingFile` 的 truncate 预留在 Windows 上不保证分配。

改动：
- 复用 `internal/backup` 的磁盘空间探测（`disk_space_windows.go` / `disk_space_unix.go`）。
- multipart 入口：解析 `totalBytes` 后、写第一个文件前检查目标根剩余空间 > `totalBytes + margin`（margin 建议 512MB），不足直接 400 `IMPORT_NOT_ENOUGH_SPACE`。
- session create：manifest 总量同样预检（现已有 `validateMovieImportUploadRecord` 汇总量，复用其结果）。
- 注意：预检是尽力而为（多任务并发仍可能写满），保留既有事后错误分类。

### M2.3 扩展名白名单统一（缺陷修复）

现状四处三套（详见调研 §3.1）：scanner 5 种（`scanner/service.go:37` 硬编码）、watcher 5 种（`librarywatch/watcher.go:50`）、后端导入 15 种（`server.go:2785`）、前端 16 种（`MovieImportDialog.vue:37`）。

改动：
- 新建单一事实来源：`backend/internal/contracts`（或独立小包）导出 `SupportedVideoExtensions`；scanner `NewService`、watcher `videoExtensions`、`isSupportedImportVideoPath` 全部引用；前端在 `src/api/types.ts` 或独立常量文件镜像同一列表（构建期无法共享 Go 常量，用注释锚点双向标注）。
- **对齐方向：向上对齐到导入的 15 种**。理由：播放管线基于 ffmpeg 探测容器，不依赖扩展名；番号提取只读文件名；导入已向用户承诺这 15 种。`.iso` 保留但需在联调中验证播放（ffmpeg 对 ISO9660/UDF 支持有限），若不可播则从统一列表移除并同步导入文案。
- 安全性确认：staging 文件名 `<fileID>.part`、multipart 临时文件 `.<taskID>.tmp` 均被 watcher 的 `.part/.tmp`/隐藏前缀过滤排除，扩展名扩围不影响这两条防误扫机制。
- 验收：导入 `.rmvb`/`.wmv` 后扫描能入库；手动复制同扩展名进库根能被监听收录；三处来源改动都有单测。

## M3 前端续传完整实现（核心）

### 设计概要

会话账本 + 指纹匹配 + 精确跳块。不引入 File System Access API 作为 v1 依赖（见 M3.5）。

**1) 会话账本（localStorage `curated-movie-import-uploads-v1`）**

结构（仅元数据，KB 级）：

```jsonc
[{
  "uploadId": "upload_ab12...",
  "targetLibraryPathId": "3",
  "chunkSize": 33554432,
  "files": [{ "relativePath": "ABC-123.mp4", "size": 8589934592, "lastModified": 1755400000000 }],
  "createdAt": "...", "lastActiveAt": "..."
}]
```

- 由 `src/lib/movie-import-upload-ledger.ts`（新文件）管理：add / remove / list / touch。
- 写入时机：`shouldUseResumableImport` 命中并成功 create session 后。
- 移除时机：commit 成功、DELETE 中止、GET 到终态（committed/aborted/expired/unrecoverable）、账本条目超过 24h 未活跃（与后端 TTL 对齐）。

**2) 恢复入口 UI（`MovieImportDialog.vue`）**

- 对话框打开时：读账本 → 逐条 `GET /uploads/{uploadId}` → `state === "uploading"` 且未过期的条目展示"可继续的上传"区块：文件数、总大小、目标路径、`expiresAt` 倒计时、已接收百分比（`bytesReceived/totalBytes`）。
- 每条提供两个动作：
  - **继续**：进入文件选择，用户重新选中相同文件（浏览器安全模型决定刷新后无法保留 `File` 引用）。
  - **放弃**：`DELETE /uploads/{uploadId}` + 账本移除（后端会 `Fail(IMPORT_CANCELLED)` 并由 janitor 清 staging）。
- 选中文件后指纹匹配（`relativePath + size + lastModified` 三元组，与后端 manifest 字段一致）：
  - **完全匹配**（文件集合与账本条目一致）→ 复用 session，进入跳块续传。
  - **不匹配** → 正常新建 session（旧 session 留在账本中等 TTL 或用户手动放弃；同一目标的冲突预检由后端 create 时 409 兜底）。
- v1 不做部分匹配复用（同 session 内部分文件重选），账本条目按整体文件集处理。

**3) 跳块续传（`src/api/endpoints.ts`）**

- `uploadMovieFileChunks` 改造：接收服务端 `chunks` 明细（M2.1），跳过已完成的 `(fileId, chunkIndex)`，只 PUT 缺失块；进度基线从 `bytesReceived` 起算，UI 显示"从 X% 处继续"。
- 复用既有幂等与重试（同 chunkIndex 同 range 200 幂等、3 次线性退避）。
- 会话不可恢复（`recoveryStatus: unrecoverable`、404、state 非 uploading）→ 账本移除 + 提示新建。

**4) Mock 适配**

`mock-library-service.ts` 补一个内存版会话账本行为（create/GET/DELETE + 跳块计数），保证 Mock 模式演示链路不回归。

### 已知限制（v1 接受，不处理）

- 刷新后必须重新选择文件才能续传（浏览器安全模型）；仅 Chromium 系可缓解（M3.5）。
- 多标签页同时续传同一 session：PUT 幂等使重复块无害，但计数/进度可能跳变；不做跨 tab 锁。
- 换浏览器/换设备无法恢复（账本是本机 localStorage），过期由 TTL 自然清理。

### M3.5（可选）Chromium 免重选续传

File System Access API 的 handle 可存 IndexedDB，重开对话框时重新授权即可拿到 `File`，无需重新浏览目录。仅在 Electron/Chrome/Edge 生效；作为渐进增强放在 M3 之后单独评估。

## M4 可选增强（单独立项，本计划仅登记）

1. **并发分块**：`uploadMovieFileChunks` 加 2-3 并发窗口（PUT 幂等 + range 寻址天然支持乱序），提高远程大文件吞吐。
2. **导入→扫描→刮削统一进度视图**：利用任务链元数据（import 的 `scanTaskId`、scrape 的 `parentScanTaskId`）在 Dock 中串成单条流水，替代三种独立 toast，顺带移除 `use-library-watch-toasts.ts` 的 15 秒冗余抑制 hack。

## 测试与验收清单

- 后端单测：分块明细 DTO 填充；空间预检（mock 磁盘空间）；扩展名统一后 scanner/watcher 收录 `.rmvb`/`.wmv`；`.part/.tmp` 仍被排除。
- 前端单测：账本增删与 TTL 清理；指纹匹配三分支（匹配/不匹配/会话终态）；跳块后进度基线；放弃动作调用 DELETE。
- 手工联调：LAN 场景上传 2GB+ 文件中断网/关页 → 重开对话框 → 重选文件 → 从断点继续 → commit → 扫描 → 刮削全链路。
- i18n：`import.*` 新增恢复相关 key，zh-CN / en / ja 三语言同步。

## 涉及文件清单（预估）

- M1：`MovieImportDialog.vue`、`MovieImportDialog.test.ts`
- M2：`contracts.go`、`movie_import_upload_handlers.go`、`movie_import_upload_repository.go`、`server.go`（导入区段 + 空间预检）、`scanner/service.go`、`librarywatch/watcher.go`、对应 `*_test.go`
- M3：新 `src/lib/movie-import-upload-ledger.ts`、`src/api/endpoints.ts`、`src/api/types.ts`、`src/api/guards.ts`、`MovieImportDialog.vue`、`mock-library-service.ts`、3 个 locale JSON、相关 `*.test.ts`

## 2026-12-18 上传媒体性能优化实施计划

依据 [上传媒体后端复核](2026-08-17-movie-import-optimization-research.md#9-2026-12-18-上传媒体后端复核)，本轮覆盖影片、漫画和写真，保留原有目标库、文件冲突处理和断点续传语义。以下三个阶段与历史 M1～M4 分开跟踪。Stage 1 和 Stage 2 已在本地实现。Stage 3 已完成影片分片调整和图册续传评估，真实 NAS、局域网和断电验收仍待补。

### Stage 1 降低传输开销并记录耗时

| 单元 | 改动 | 验收 |
| --- | --- | --- |
| 1.1 普通上传进度 | 三类 multipart 每次写入均累计字节，每 200 ms 或 8 MiB 更新内存任务。数据库快照独立按 1 秒或 64 MiB 保存 | 阈值边界、频繁小块、文件结束、部分失败和终态均有正确进度 |
| 1.2 精简分片确认 | Web 在 PUT 显式请求 `?ack=minimal`，成功与幂等重试返回 204。默认仍返回完整 JSON | 旧客户端、旧 Server、重复块、错误响应、重试和 GET 续传明细兼容 |
| 1.3 复用缓冲区 | 按原尺寸复用影片、漫画、写真和分片写入缓冲；每次复制独占使用，退出时归还 | 验证并行复制、短读、错误退出、文件字节一致性和分配量；保留同步与关闭顺序 |
| 1.4 阶段耗时 | 使用结构化日志区分普通复制与发布、分片等待与写盘、账本持久化、提交和扫描启动 | 按任务关联，覆盖失败与重复确认，不输出文件名、路径和正文。异步扫描耗时另计 |

每个单元独立提交。后端运行导入相关测试、竞态检测及静态检查，Web 覆盖分片上传与续传测试、类型和 lint 检查。合成样本只用于比较本地处理开销。Stage 1 不改分片大小、并发、扫描范围或提交恢复策略。

#### Stage 1 验收记录（2026-12-18）

四项已完成本地实现和验证。按顺序对应 `4edbe8f7`、`e49a34d2`、`8004bd32`、`cff75081`。日志字段见 [添加媒体操作说明](../guide.md) 的“排查上传耗时”。

- 后端 `go test ./internal/server -count=1`、`go test -race ./internal/server -run 'Import' -count=1`、server、storage、tasks、三类扫描器与 app 的 `Import|Scan|Progress` 相关测试通过。`go vet ./internal/server ./internal/tasks ./internal/storage` 通过。
- Web 的 `pnpm typecheck`、`pnpm lint` 及 5 个文件的 113 项 Vitest 测试通过。使用项目 CI 的 `NODE_OPTIONS=--no-experimental-webstorage`，避免 Node 原生存储干扰 jsdom。覆盖 HTTP 200 与 204、重试、跳过已传块、账本和导入对话框。
- 本机 macOS arm64，Go 1.25.5。对照 `205702ff` 与 `cff75081`，同一 64 MiB 内存 multipart 样本经影片处理器、临时磁盘和 SQLite，关闭扫描，各预热一次再取五次中位数。耗时从 125.13 ms 降到 110.32 ms（约 11.8%）。缓冲池受 GC 和调度影响，优化后单次累计分配约 38 KiB 至 4.06 MiB，原约 15.67 MiB。此次测量独立于调研时的临时试验。
- `go test ./internal/server -run '^$' -bench '^BenchmarkMovieImportChunk$' -benchmem -benchtime=100x -count=2` 使用 256 KiB 测试片并执行文件同步。复用前每次分配约 4 MiB，最终代码两轮分别为 42,278 和 42,266 字节。该样本只测写入函数，生产分片仍为 32 MiB。
- 未在 NAS 或真实局域网压测。后续增量扫描、提交超时恢复与并发策略见下文。

### Stage 2 缩短入库等待并保障提交恢复

1. 成功发布的文件按媒体类型和库 ID 排队，合并同批监听事件。仅索引本批新文件，手动全量扫描继续校准。验证扫描忙、监听关闭、部分失败及同番号多文件，确认旧图册不重建页表。
2. 提交交给可恢复的后台任务。客户端对账 `committing` 和终态，重复提交能找到原任务。模拟慢盘回退复制、超时、重启与响应丢失，验证无需重传和重复扫描。

#### Stage 2 验收记录（2026-12-18）

- 任务元数据更新保留已有快照，避免 HTTP、SSE 与后台更新同时读写同一个映射（`d49b7246`）。
- 三类媒体只对已发布文件排队。每批绑定库 ID 和根目录，同类按序使用现有扫描器，监听关闭也工作。迁移 `0072` 把未完成的文件清单保存在 `scan_jobs`，子任务 ID 由扫描类型和导入任务 ID 确定。重启恢复未完成的清单，重复提交复用原子任务，终态清空清单。监听按文件身份、大小和修改时间合并短时间内的重复事件，手动全扫继续校准（`5f123564`）。
- HTTP 请求中断时，已发布的普通上传文件仍交给扫描队列。队列中的某个文件消失时继续处理其余文件并报告部分失败。全部不可用时任务失败。若整理过程中异常退出、原路径已经变化且未完成索引，手动扫描对应库可校准（`0e7d6644`、`4968d9dd`）。
- Web 使用 `POST .../commit?async=1`，收到 202 后跟踪原任务，再按 `scanTaskId` 跟踪扫描。提交意图持久化后由 Server 继续执行，旧客户端仍可同步提交。文件全部发布后先记录检查点再交给扫描，避免恢复时再次发布。迁移 `0073` 保存 24 小时精简回执，GET 和重复 commit 可取回原任务。响应丢失时 Web 先查状态，`committing` 可免重选继续（`7017a3ec`）。
- 正常关闭时停止启动新扫描，等待本轮后台工作退出。硬链接不可用时的复制会检查服务端取消信号，失败保留暂存文件并清理本次新建的目标（`3642cd15`）。强制断电或强杀可能留下不完整的目标，重启遇到内容或大小冲突会停止自动提交，保留不覆盖策略。
- 临时 SQLite 用例覆盖同类忙时排队、恢复两批同番号不同 CD、禁用监听、首扫标记、重复入队、只处理新增漫画和写真、部分缺失及三类 multipart 中断。模拟发布阻塞、回退复制取消后重试、移动后标记未写、响应丢失和过期回执。耗时基线参见[复核 §9.3](2026-08-17-movie-import-optimization-research.md#93-本机验证与边界)，本轮用扫描数量和旧记录更新数验证范围。

### Stage 3 按测量结果优化大文件传输

1. 比较本机与 NAS 的锁等待、同步落盘和事务耗时，评估消除重复同步。先保证范围互斥和清理安全，再对比串行与有限并发，验收断电恢复、取消和重复块。
2. 依据漫画和写真批量导入的失败率与重传成本，评估复用续传会话。保持各自库根及归档格式校验。

#### Stage 3 本机测量和实施结果（2026-12-18）

macOS arm64、Go 1.25.5。使用临时 Go 测试，经实际路由、临时盘和 SQLite 写入同一会话的 4 个 32 MiB 分片。每组固定 1 或 2 个发送者，取三次总耗时中位数。每个请求进入处理器前分别等待 0 或 40 ms。计时只覆盖分片，不含创建、提交和扫描，也未模拟浏览器的首片探测。

| 每次额外等待 | 发送者 | 改造前 `7017a3ec` | 改造后 `2733586e` | 改造后平均每片等待锁 / 同步 / 账本（μs） |
| --- | --- | --- | --- | --- |
| 0 ms | 1 | 107 ms | 97 ms | 0 / 16,956 / 918 |
| 0 ms | 2 | 123 ms | 109 ms | 409 / 44,704 / 1,016 |
| 40 ms | 1 | 311 ms | 284 ms | 0 / 16,599 / 2,232 |
| 40 ms | 2 | 182 ms | 195 ms | 785 / 44,866 / 1,295 |

- 两路平均锁等待从 23,101 / 15,873 μs 降到 409 / 785 μs，但同时同步文件仍有开销。新版本在零延迟组串行快 12 ms，模拟延迟组两路比串行少 89 ms。相同延迟下固定两路比改造前两路慢 13 ms。原 Web 只串行，不能把这些差值直接当成线上提速。
- Server 每会话最多写两片，写前预留不重叠范围，写盘期间释放会话锁，同片重试和生命周期操作等待写入结束。逐片同步、关闭后才记录范围，提交省去重复暂存同步，回退复制仍同步目标。重启测试验证已同步、尚未登记的范围不计入进度，允许重传覆盖（`2733586e`、`76ef7965`）。
- Web 每个文件先传一个缺失分片。服务端声明支持并行，且首片从最后一次传完进度事件到响应至少 40 ms，才开放两路，其余串行。重试进度不重复累计，失败时停止派发并等在途请求结束（`dff0347d`）。40 ms 是初始经验值，浏览器确认等待可能包含网络、代理和磁盘成本，和上述请求前延时含义不同。

#### 漫画和写真续传评估

现有链路按 ZIP/CBZ 文件发布，重名会跳过写入但仍要读取请求体。以 20 本各 200 MiB、第 11 本传到一半时中断为例，忽略协议开销，重发整批总计 6,100 MiB，比一次成功多 2,100 MiB。仅重选后 10 本总计 4,100 MiB，额外 100 MiB。该示例只估算成本。尚无真实失败率和重传字节分布，因此本轮保持普通上传，不新增图册分片会话。仍沿用各自默认库、ZIP/CBZ 校验和写真根目录限制。后续按媒体类型区分网络中断与重名、格式错误，用可避免的重传量评估是否引入按文件续传。

#### 综合验收和待补项

- `backend/` 的 `go test ./...`、`go vet ./...`、Server 导入、App 队列和监听、任务快照定向竞态检测通过。首次全量中播放测试 `TestEncoderAvailabilitySnapshotCachesPerCommand` 遇到探测提前结束，独立连跑三次和后续全量均通过，未改播放代码。
- 根目录 `NODE_OPTIONS=--no-experimental-webstorage pnpm test` 共 343 个文件、1,900 项通过。`pnpm typecheck` 与 `pnpm lint` 通过。覆盖 39/40 ms 分界、旧服务端、请求失败、任务跟踪和免重选继续提交。
- 本机没有可供测试的 NAS 挂载。真实局域网、NAS 硬链接回退占比、浏览器大文件端到端吞吐和物理断电均未验收。在隔离的测试卷上复测时，分别记录首片确认等待、总传输、提交完成和扫描完成时间，并对比重启前后文件内容与分片账本。上线需更新 Server 和 Web，首次启动由 Server 执行迁移 `0072`、`0073`，无需修改 `library-config.cfg`。操作见[添加媒体](../guide.md#添加媒体2026-09-11)。
