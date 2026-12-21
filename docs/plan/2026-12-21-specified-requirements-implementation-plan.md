# 已明确规格 5 项需求详细实施计划（REQ-0068 / REQ-0071～0074）

日期：2026-12-21
状态：verified
关联需求：REQ-0068（`implemented` 90%，master 底座已验，多库分支矩阵待合并验收）、REQ-0071、REQ-0072、REQ-0073、REQ-0074（均已 `verified`）
参考决策：[Peach 设计评审](2026-12-20-peach-design-review.md) · [ADR-0002](../reference/adr/2026-12-20-0002-metadata-ownership.md) · [ADR-0003](../reference/adr/2026-12-20-0003-vanished-files.md) · [无损升级 P0 要求](2026-07-18-curated-compliance-and-metadata-source-decoupling.md#legacy-migration-p0)

---

## 0. 已落地的最终决策与实测数据（2026-12-21）

1. **分支范围**：全部在 `master` 落地，未改动 `codex/library-migration`。
2. **REQ-0071 保护字段范围**：按用户要求扩展至全部 **9 个刮削字段**——`title`、`studio`、`summary`、`release_date`、`runtime_minutes`、`director`、`rating`、`metadata_tags`、`actors`。`PATCH` 保留 `userTitle: null` 回退刮削列的兼容语义；显式保护清空走 `POST /api/library/movies/{movieId}/field-protection { action: "clear" }` 或 `clearFields`。
3. **REQ-0072 复核页位置**：按用户要求放在 **设置 → 资料库健康**（`LibraryHealthScrapeReviewCard.vue`），不放入偏重 AI 任务的任务中心。
4. **REQ-0074 抽样哈希实测耗时与策略**（Apple M6，`darwin/arm64`，`go test -bench=BenchmarkComputePartialHash -benchmem ./internal/storagehealth/`）：
   - `1 MiB`：`68,785 ns/op`（**0.069 ms**），`2858.31 MB/s`，`712 B/op`，`8 allocs/op`
   - `10 MiB`：`68,418 ns/op`（**0.068 ms**），`2873.64 MB/s`，`712 B/op`，`8 allocs/op`
   - `100 MiB`：`68,609 ns/op`（**0.069 ms**），`2865.64 MB/s`，`712 B/op`，`8 allocs/op`
   - 因单文件固定最多读取 192 KiB（头/中/尾各 64 KiB + 文件大小），耗时与视频体积无关。当前落地为**缓存优先 + 远程按需**：扫描时若 `(location, size, mtime)` 未变直接复用缓存零读取；本地新/变动文件直接计算；远程挂载（`DriveType == "remote"`）仅在存在同大小 `vanished` 文件时按需懒计算。
5. **REQ-0073/0074 唯一路径约束处理**：未 `DROP TABLE movie_files`，避免触发 `movie_file_progress` / `subtitle_jobs` 级联删除；新增 `original_location` 列，当失联路径被不同内容替换时，旧失联记录归档为 `vanished://<id>/<path>` 并保留原路径显示。
6. **REQ-0068 无损升级护栏**：`backend/internal/upgrade/` 已完成 6 项故意破坏反例测试、7 项故障注入与写后回滚锁测试及 `0074 → 0076` 端到端副本升级验证；多库分支升级矩阵留待 `codex/library-migration` 合并时复用该引擎验收。

---

## 1. 全局定位与推进策略

当前 PRD 台账中处于 `specified (0%)` 的 5 条需求，实际分属**两条性质不同的工作线**：

| 工作线 | 包含需求 | 性质与依赖 | 落地分支 |
| --- | --- | --- | --- |
| **A 线：借鉴 Peach 的两项数据可靠性能力** | **REQ-0071 + REQ-0072**（元数据字段出处保护 & 刮削复核撤销）<br>**REQ-0073 + REQ-0074**（文件级失联状态 & 身份核验找回） | 彼此解耦，不依赖多库重构，直接落在当前主线即可产生立竿见影的用户价值 | `master` |
| **B 线：无损升级与全量数据对账护栏** | **REQ-0068**（多资料库升级老用户数据无损迁移） | P0 安全基础设施。多库本体仍在独立分支 `codex/library-migration`（且两分支存在 `0074_*.sql` 迁移号冲突）；可先在主线建成通用的「副本迁移 + 全量对账 + 反例验证 + 原子切换」底座，再作为多库合入与发布的硬门禁 | `master` 建底座 → 接入 `codex/library-migration` 验收 |

### 建议执行顺序

1. **第一阶段：REQ-0071 → REQ-0072**（元数据字段保护与复核撤销）——范围清晰、不涉跨平台文件系统探测，最快交付闭环。
2. **第二阶段：REQ-0073 → REQ-0074**（文件失联状态与身份找回）——保护核心资产（分片进度、字幕、萃取帧），同步补强 macOS/Linux 挂载卷探测。
3. **第三阶段：REQ-0068**（通用无损升级引擎与全量对账校验器）——复用既有 `portable` 原子切换思路，为常规升级与后续多库重构提供可验证护栏。

> 若希望优先把升级底座稳固再加新表，也可将阶段 3 提前到阶段 1；需在开工前确认顺序。

---

## 2. 借鉴 Peach 的边界：在 Curated 上“要做什么”与“不照搬什么”

### 2.1 明确吸收的 Peach 核心设计

1. **按单字段保护而非整片锁定**：每个字段独立记录来源、更新时间、保护态和单调递增 `revision`，严格区分「用户主动清空」与「从未获取」。
2. **基于修订号的冲突感知撤销**：撤销按批次展示前后差异，提交时比对 `current_revision == change.after_revision`（即使人工改完又改回原值也能识别冲突），冲突项跳过并列明原因，重复撤销幂等。
3. **文件级 `vanished` 与严格身份重连**：按文件而非按作品判定失联；健康检查保持只读；仅在确认存储在线、卷一致、扫描完整、原路径明确 `NotExist` 时标记失联；找回绝不仅凭番号或路径自动接回，存在歧义时并排展示证据交由人工确认。

### 2.2 结合 Curated 现状必须本土化改造的地方（不照搬 Peach）

1. **兼容 Curated 既有的 `user_*` 覆盖列、AI 翻译与 MCP 快照**：
   - `movies` 表已存在 `title/studio/release_date`（刮削列）与 `user_title/user_studio/user_release_date`（覆盖列），且 AI 翻译与 MCP 行快照均直接操作 `user_*`。
   - **现状缺陷**：`src/components/jav-library/MovieEditDialog.vue` 的 `buildMovieDisplayPatchBody()` 目前每次保存会**一次性提交全部 5 个 `user_*` 字段**（只改标题也会意外冻结厂牌与发行日），且清空输入框会发送 `null` 直接回退到刮削值，无法表达「有意清空」。
   - **Curated 方案**：保留 `user_*` 列与既有查询兼容，新增 `movie_field_ownership` 与 `metadata_scrape_changes` 两张正交表，并把编辑弹窗改为**按脏字段提交 + 显式清空 / 确认保护 / 解除保护**。
2. **稳定 `movie_files.id` 并补强非 Windows 卷探测**：
   - `backend/internal/storage/movie_files.go` 的 `saveScanMovieFileTx` 当前按 `sha256(movieID + path)` 生成 `file_id`，外部改名重扫会直接新建重复分片行，导致原 `file_id` 上的进度（`movie_file_progress`）、萃取帧（`curated_frames.file_id`）和字幕（`subtitle_jobs.file_id`）脱节。
   - `backend/internal/storagehealth/probe_other.go` 在 macOS/Linux 上目前未读取 `Stat_t.Dev`，返回 `IdentityConfidence: "unknown"`，存在空挂载目录误判风险。
   - **Curated 方案**：给 `movie_files` 增加 `status`、平台文件 ID 与抽样哈希；扫描发现文件时先做身份匹配再建新行，找回时只改 `location`、绝不换 `file_id`；补齐 POSIX 设备号/挂载点检查。
3. **明确本轮不做的范围**：
   - 不纳入 Peach 的演员订阅、网盘挂载、愿望单「想换版本」、多值关联（演员/NFO 标签）细粒度撤销及磁盘 NFO 自动写回。

---

## 3. 模块一实施计划：REQ-0071 & REQ-0072（元数据字段保护 + 刮削复核撤销）

### 3.1 目标产品形态

- **首批覆盖字段**：`title`（标题）、`studio`（厂牌）、`release_date`（发行日，联动 `year` 投影）。仅覆盖 SQLite 内元数据，界面明确提示不含磁盘 NFO、海报图片与演员/标签多值关联。
- **详情页与编辑弹窗（REQ-0071）**：
  - 每个字段显示来源标签与更新时间，例如：`刮削 · javbus · 2026-12-21`、`手动修改`、`主动清空`、`AI 翻译`、`MCP 写入`；无历史证据时如实显示 `来源未知`。
  - 保护规则：手动修改、主动清空、点击「确认保留」均自动锁定该字段；解除保护（「恢复跟随刮削来源」）仅解除该字段，不影响其他字段；重启后保持不变。
  - 清空语义：用户主动清空标题后，显示为空（不回落到刮削标题），后续重刮跳过标题、照常补齐未锁定的厂牌/发行日。
- **刮削复核与撤销（REQ-0072）**：
  - 按刮削批次展示汇总：涉及影片数、实际变更字段数、受保护跳过数、已撤销数。
  - 批次详情逐行展示：影片、字段、旧值 → 新值、前后来源与时间、跳过原因（如 `protected_manual` / `protected_cleared`）。
  - 支持勾选部分变更或整批撤销；提交时逐条返回 `reverted` / `conflict_skipped` / `already_reverted` 结果，冲突项保留用户后续修改。

### 3.2 数据模型设计（迁移 `0075_movie_field_ownership_and_scrape_changes.sql`）

1. **`movie_field_ownership`**
   - 主键：`(movie_id, field_name)`，`movie_id REFERENCES movies(id) ON DELETE CASCADE`，`field_name IN ('title','studio','release_date')`
   - 列：`source_kind TEXT NOT NULL`（`unknown|scraper|nfo|wishlist|manual|ai_translation|mcp`）、`source_detail TEXT NOT NULL DEFAULT ''`（如 provider 名称）、`protected INTEGER NOT NULL DEFAULT 0`、`value_cleared INTEGER NOT NULL DEFAULT 0`、`revision INTEGER NOT NULL DEFAULT 0`、`updated_at TEXT NOT NULL DEFAULT ''`
   - **存量回填原则**：仅对已有非空 `user_title` / `user_studio` / `user_release_date` 的老数据回填 `source_kind='manual', protected=1, revision=1`（保护老用户既有手改）；其余历史字段不伪造来源，查无行即视为 `unknown / protected=0 / revision=0`。
2. **`metadata_scrape_batches`**
   - 列：`id TEXT PRIMARY KEY`、`trigger_kind TEXT NOT NULL`（`scan|manual_refresh|health_repair|wishlist_reuse`）、`task_id TEXT NOT NULL DEFAULT ''`、`provider TEXT NOT NULL DEFAULT ''`、`movie_count INTEGER`、`applied_count INTEGER`、`skipped_count INTEGER`、`created_at TEXT`、`finished_at TEXT`
3. **`metadata_scrape_changes`**
   - 列：`id TEXT PRIMARY KEY`、`batch_id TEXT NOT NULL REFERENCES metadata_scrape_batches(id) ON DELETE CASCADE`、`movie_id TEXT NOT NULL REFERENCES movies(id) ON DELETE CASCADE`、`field_name TEXT NOT NULL`、`action TEXT NOT NULL`（`applied|skipped_protected|unchanged`）、`before_value TEXT`、`after_value TEXT`、`before_source_kind TEXT`、`before_source_detail TEXT`、`before_protected INTEGER`、`before_cleared INTEGER`、`before_revision INTEGER`、`after_source_kind TEXT`、`after_source_detail TEXT`、`after_revision INTEGER`、`skip_reason TEXT`、`reverted_at TEXT NOT NULL DEFAULT ''`、`revert_batch_id TEXT NOT NULL DEFAULT ''`、`created_at TEXT NOT NULL`
   - 索引：`(batch_id, created_at)`、`(movie_id, field_name, created_at DESC)`。

### 3.3 后端改动清单

| 文件 / 模块 | 具体改动 |
| --- | --- |
| `backend/internal/storage/metadata_repository.go` | 新增 `SaveMovieMetadataWithBatch(ctx, opts, metadata)`：单事务内逐字段查 `movie_field_ownership`；`protected=1` 跳过并记 `skipped_protected`；`protected=0` 更新刮削列（`release_date` 同步更新 `year`）、清掉残余覆盖、`revision+1`、写 `applied` 变更记录。原 `SaveMovieMetadata` 委托到此方法，确保**所有刮削路径无遗漏**。 |
| `backend/internal/storage/movie_user_prefs_repository.go` | 扩展 `PatchMovieInput` 支持字段动作（`edit` / `clear` / `confirm` / `unlock`）；所有手动写入、AI 标题翻译与 `mcp_snapshots.go` 写入同事务更新 `movie_field_ownership` 并递增 `revision`。 |
| `backend/internal/storage/library_repository.go` | 有效字段投影增加 `value_cleared` 判断：当字段受保护且 `value_cleared=1` 时返回空串，不再回落刮削列。详情 DTO 附带 `fieldProvenance`。 |
| `backend/internal/storage/metadata_review.go`（新建） | 实现批次列表/详情分页查询，以及事务级 `RevertMetadataScrapeChanges(ctx, batchID, changeIDs)`：逐条比对 `current.revision == change.after_revision`，已撤回的幂等跳过，冲突项跳过并记录原因，未冲突项恢复旧值、旧来源、旧保护与清空状态并生成 `revision+1`。 |
| `backend/internal/app/scrape_pipeline.go` & `library_health_repair_handlers.go` & `wishlist.go` | 为自动刮削、手动刷新、健康页批量修复、愿望单复用传递稳定 `batchID` 与 `triggerKind`，批次汇总持久化。 |
| `backend/internal/server/metadata_review_handlers.go`（新建） | 新增端点（写操作均受 PIN + `isDirectLocalRequest` 保护）：<br>- `POST /api/library/movies/{id}/field-protection`（单字段 confirm / unlock / clear）<br>- `GET /api/metadata/scrape-batches`<br>- `GET /api/metadata/scrape-batches/{batchId}`<br>- `POST /api/metadata/scrape-batches/{batchId}/revert` |

### 3.4 前端改动清单（Web + Mock + 三语 i18n）

- `src/components/jav-library/MovieEditDialog.vue`：改为脏字段跟踪，仅提交用户改动过的字段；为标题/厂牌/发行日增加来源展示、保护状态徽标、「主动清空」「确认保护」「解除保护」操作。
- `src/components/jav-library/DetailPanel.vue`：轻量展示字段出处与保护指示（悬停/副信息，不破坏现有详情层级）。
- `src/views/TaskCenterView.vue` / `src/views/TaskDetailView.vue`（或配套复核抽屉组件 `MetadataScrapeReviewPanel.vue`）：新增刮削批次复核视图，支持按字段查看 Diff、勾选/整批撤销、展示冲突跳过明细。
- `src/api/types.ts`、`src/api/endpoints.ts`、`src/services/contracts/library-service.ts`、`web-library-service.ts`、`mock-library-service.ts`、`src/locales/{zh-CN,en,ja}.json` 同步补齐。

### 3.5 验证计划

- 后端单测 & 集成测：
  1. 手动清空标题后重刮 → 标题保持为空，发行日自动补齐，记录 `skipped_protected` + `applied`。
  2. 解除标题保护后重刮 → 标题更新，仍锁定的厂牌不受影响。
  3. 并发手改 + 重刮事务串行性与重启持久性验证。
  4. 批次改了 2 项、随后人工改动其中 1 项（含「改后又改回原值」场景）→ 撤销只恢复未冲突项、标出冲突项、重复撤销零写入。
- 前端单测：`MovieEditDialog.test.ts`（脏字段提交、清空 vs 解锁）、复核组件测试、三语 locale 测试。

---

## 4. 模块二实施计划：REQ-0073 & REQ-0074（文件失联状态 + 身份找回）

### 4.1 目标产品形态

- **失联判定铁律（REQ-0073）**：
  - 只有写权限的目录扫描或显式修复动作可修改文件状态；`LibraryHealth` 始终保持只读。
  - **拔盘 / 存储离线 / 卷身份不符 / 挂载点异常 / 权限错误 / 目录遍历不完整或超时**：只提示存储异常，**绝不把文件标为失联**。
  - **确认失联**：仅当原存储在线且卷一致、遍历无错、且对原路径二次 `os.Stat` 明确返回 `NotExist`（且影片未入回收站）时，将对应 `movie_files` 行标记为 `status='vanished'`（界面文案「文件失联」）。
  - **失联后行为**：保留 `file_id`、作品信息、评分、收藏、评论、逐文件进度、字幕关联与萃取帧；失联分片暂停播放并明确提示原因，同作品其他在线分片继续正常播放；自动清理与健康批量清理一律跳过失联文件。
- **自动找回与人工确认（REQ-0074）**：
  - **自动找回条件（宁缺毋滥）**：
    1. 原路径文件重新出现，且身份匹配（同卷 `os_file_id` 一致，或 `file_size + partial_hash` 一致）→ 原地恢复 `present`。
    2. 同一在线卷（卷身份已验证）下出现新路径，与某个 `vanished` 文件形成 **1 对 1 唯一匹配**（`same volume + os_file_id`，或 `file_size + partial_hash`）→ 事务前复查存储/路径未占坑/身份有效 → 原位更新 `movie_files.location`，**保留原 `file_id`、进度、萃取帧，并复查关联字幕路径**。
    3. **禁止**仅凭番号或文件名自动重连。
  - **人工确认场景**：原路径被不同内容替换（换版本/换剪辑）、跨盘移动缺少可信身份、同番号存在多个失联或新增候选 → 生成待审候选，在「资料库健康 → 失联文件与找回」及详情分片区并排展示旧文件与候选文件的路径、分片号、文件大小、时长/分辨率、匹配证据等级，用户可「确认关联」或「拒绝（保持独立文件/版本，保留旧失联记录）」。

### 4.2 数据模型设计（迁移 `0076_movie_file_identity_and_vanished.sql`）

1. **扩展 `movie_files` 表**：
   - `status TEXT NOT NULL DEFAULT 'present' CHECK (status IN ('present','vanished'))`
   - `vanished_at TEXT NOT NULL DEFAULT ''`
   - `vanished_reason TEXT NOT NULL DEFAULT ''`
   - `last_seen_at TEXT NOT NULL DEFAULT ''`
   - `file_size INTEGER NOT NULL DEFAULT 0`
   - `os_file_id TEXT NOT NULL DEFAULT ''`（Windows: `volSerial:idxHi:idxLo`；macOS/Linux: `dev:ino`）
   - `partial_hash TEXT NOT NULL DEFAULT ''`（文件大小 + 头 64 KiB + 中 64 KiB + 尾 64 KiB 的 SHA-256，单次最多读 192 KiB）
   - `duration_sec REAL NOT NULL DEFAULT 0`、`resolution TEXT NOT NULL DEFAULT ''`
   - 索引：`idx_movie_files_status(status, movie_id)`、`idx_movie_files_identity(file_size, os_file_id)`、`idx_movie_files_hash(file_size, partial_hash)`。
2. **新建 `movie_file_recovery_candidates` 表**：
   - 列：`id TEXT PRIMARY KEY`、`vanished_file_id TEXT NOT NULL REFERENCES movie_files(id) ON DELETE CASCADE`、`candidate_path TEXT NOT NULL`、`candidate_file_id TEXT NOT NULL DEFAULT ''`（若已作为独立文件入库）、`candidate_size INTEGER`、`candidate_os_file_id TEXT`、`candidate_partial_hash TEXT`、`candidate_duration_sec REAL`、`candidate_resolution TEXT`、`match_kind TEXT NOT NULL`（`same_path_changed|cross_volume_hash|code_candidate|ambiguous_multi`）、`status TEXT NOT NULL DEFAULT 'pending'`（`pending|accepted|rejected|expired`）、`created_at TEXT`、`updated_at TEXT`、`resolved_at TEXT`。

### 4.3 后端改动清单

| 文件 / 模块 | 具体改动 |
| --- | --- |
| `backend/internal/storagehealth/probe_other.go` | 补齐 POSIX 卷/挂载点探测：读取 `syscall.Stat_t.Dev` 及挂载边界（如对比父目录 `Dev` 或 `statfs` fsid），填充 `VolumeID` 与 `IdentityConfidence`，防止 Linux/Docker/macOS 空挂载目录误判在线。 |
| `backend/internal/storagehealth/fileid_windows.go` & `fileid_unix.go` & `partial_hash.go`（新建） | 实现跨平台 `ReadFileIdentity(path, computeHash)`：Windows 通过 `GetFileInformationByHandle` 获取 `VolumeSerialNumber` + `FileIndexHigh/Low`；Unix 通过 `Stat_t.Dev/Ino`；抽样哈希固定读取头/中/尾各 64 KiB + `size`（小文件读全文）。 |
| `backend/internal/storage/movie_files.go` | - `ListMovieFiles` 返回 `status`、`vanishedAt`、`fileSize` 等字段。<br>- `GetMoviePlaybackDetail` 拒绝 `vanished` 文件并返回稳定错误 `ErrMovieFileVanished`（映射 `MOVIE_FILE_VANISHED`），未指定分片时自动跳过失联分片选首个 `present` 分片。<br>- `movies.location` 投影优先选首个 `present` 分片。<br>- `RelocateMovieFileByID(ctx, fileID, newPath, identity)`：保持 `file_id` 不变更新路径与身份，同步更新 `subtitles` 源路径/存在性复查，失效 `StreamPathCache`。 |
| `backend/internal/app/library_scan.go` & `backend/internal/scanner/` | - 扫描前先用 `storagehealth` 核验每个根；`WalkDir` 追踪 `hadWalkError` / `unreadableDirs`。<br>- 发现视频文件时：先查已有路径（若原路径为 `vanished` 则核验身份决定原地恢复还是标为 `same_path_changed`），再尝试匹配唯一 `vanished` 文件身份自动重连，无法唯一确认时入库/记录待审候选。<br>- 根目录遍历完整且 `online && volumeMatched && !hadWalkError` 后，对未见到的活跃 `present` 文件二次 `os.Stat` 确认 `os.ErrNotExist` 后标 `vanished`。<br>- 回收站影片显式排除在自动失联与自动找回之外。 |
| `backend/internal/server/library_health_handlers.go` & `library_health_action_handlers.go` | - `scanLibraryHealth` 保持**只读**：新增 `vanished_file` 分类及关联的 `recoveryCandidates` 只读视图；确保 `cleanup` 动作严格排除 `vanished` 文件。<br>- 新增本机管理写接口（`isDirectLocalRequest`）：<br>  - `POST /api/maintenance/file-recovery/candidates/{id}/confirm`（实时复查存储在线、目标文件存在、身份未变、路径未被他用后，单事务合并迁移进度/留帧/字幕或更新路径，保持原 `file_id`）<br>  - `POST /api/maintenance/file-recovery/candidates/{id}/reject`（记录拒绝，保留原失联记录与独立新版本）。 |
| `backend/internal/storage/subtitles.go` / `backend/internal/subtitles/` | 找回成功时复查 `subtitle_jobs` / `sub/` 旁路字幕文件是否仍可达并记录状态，不修改源视频。 |

### 4.4 前端改动清单（Web + Mock + 三语 i18n）

- `src/components/jav-library/DetailPanel.vue` & `MoviePartSelect.vue`：失联分片显示「文件失联」标签并禁用播放，其他在线分片照常切换播放；提供跳转到健康页找回的入口。
- `src/components/jav-library/settings/SettingsLibraryHealthSection.vue`：新增「失联文件与恢复确认」卡片，并排对比旧文件与候选文件的路径、分片、大小、时长/分辨率及证据类型，提供「确认关联」与「拒绝」按钮（含二次确认与错误处理）。
- 同步更新 `src/api/types.ts`、`endpoints.ts`、Web/Mock 服务与三语词条。

### 4.5 验证计划（对应 ADR-0003 4 组必测样本）

1. **拔盘重连**：模拟 `offline` / `volume_mismatch` / 目录无权限 → 扫描后零新增 `vanished`，存储恢复后恢复正常。
2. **同卷外部改名**：改名后扫描 → 自动找回、原 `file_id` 不变、进度/留帧/字幕完整保留；连续再扫 2 次零重复行。
3. **CD1 + CD2 仅删 CD2**：仅 CD2 标为 `vanished`，CD1 正常播放；重启 Server 后 CD2 的进度、字幕记录、萃取帧仍可查。
4. **同路径换片 / 整片替换分片 / 多候选歧义 / 确认前候选消失**：不自动误连；进入人工对比确认流；拒绝后原失联记录与新版本各自保留；确认前若目标已被移走则事务中止并报错。

---

## 5. 模块三实施计划：REQ-0068（老用户无损升级与全量数据对账护栏）

### 5.1 定位与分步策略

- REQ-0068 是多库重构的 **P0 阻断门禁**，但它所依赖的「启动前安全升级框架 + 全量数据对账器 + 反例验证」对 `master` 日常跨版本升级同样有极高价值。
- 复用 2026-12-21 已落地的 `backend/internal/portable/`（候选目录、`base.migration.json` 状态机、`MoveDatabaseFiles`）经验，分两步实施：
  - **Step 1（在 `master` 落地通用安全升级底座）**：启动期副本迁移、一致性快照、全表对账校验器、反例测试、故障注入恢复、放开写入后回滚保护。
  - **Step 2（多库分支 `codex/library-migration` 集成与发布门禁）**：解决 `0074_*.sql` 迁移号对齐，声明多库兼容转换规则（`legacy-movies` 归属），跑通历史版本升级矩阵（老一体包 / 独立 Server / 分片前后 / 空库 / 大库 / 离线卷 / 自定义数据根）及真实 Web/Desktop 回归。

### 5.2 目标安全升级状态机

每次 Server 启动检测到**存在未应用的 SQL 迁移**（且数据库非全新空库）时，替代当前直接原地调用 `MigrateForStartup` 的高风险路径：

1. **锁与预检（`preflight`）**：校验数据根、DB、`library-config.cfg` 存在且可识别（源库不明时硬失败停止，绝不回落新建空库）；取得进程独占锁；校验目标磁盘剩余空间 ≥ `2.5 × (db + wal + config)`。
2. **一致性原件快照（`snapshot`）**：对源 DB 执行 SQLite `VACUUM INTO`（确保 WAL 已合并为单文件一致快照），复制 `library-config.cfg` 等受影响配置文件至 `<dataRoot>/upgrade-staging/<upgradeId>/backup/`，记录源清单（表清单、逐行摘要、SHA-256），并在隔离临时路径试开校验 `PRAGMA integrity_check` 与 `foreign_key_check`。
3. **副本迁移（`migrate_copy`）**：从已校验快照复制出 `candidate/curated.db`，仅在副本上依次执行待应用迁移，每步写入 `journal.json`；失败或中途崩溃时下次启动自动识别未完成状态并从干净快照重试，重复运行幂等。
4. **全量对账校验（`reconcile`）**：
   - 运行 `PRAGMA quick_check` + `PRAGMA foreign_key_check`。
   - 对照源清单与候选库生成全量对比报告（脱敏，不含原始媒体名/密钥）：
     - **核心实体与关系逐条核对**：`movies`、`movie_files`、`library_paths`、`library_path_storage_bindings`、`movie_file_progress`、`playback_progress`、`playback_daily_watch_time`、`library_played_movies`、`library_movie_comments`、`actors`、`movie_actors`、`actor_aliases`、`tags`、`movie_tags`、`library_saved_views`、`homepage_recommendation_feedback`、`wishlist_items`、`subtitle_jobs`、`media_assets`、`comic_books`、`photo_books`、AI/MCP 审计与任务记录。
     - **二进制摘要核对**：`movie_user_covers`、`curated_frames` BLOB 逐条比对 SHA-256；原地外部资产（海报/头像/字幕/动态片段）核对路径引用不变且区分“原本缺失”与“升级导致缺失”。
     - **显式转换白名单**：允许版本升级声明合法新增表/字段或等价转换（如多库增加 `legacy-movies`）；白名单外任何行数、ID、关联错位、内容摘要差异直接判失败。
5. **原子切换与写后保护（`commit` / `post_write_guard`）**：
   - 对账通过后，原子替换生效库并写入 `upgrade-state.json`（记录生效代际、原件备份路径、`postUpgradeWrites: false`）。
   - 开放写入前任意一步失败 → 自动保持原库与原配置生效并输出清晰诊断，不丢原数据。
   - 一旦新版开放写入并产生首笔业务写入 → 将 `postUpgradeWrites` 置 `true`；此后禁止用旧快照直接覆盖回滚，避免覆盖升级后新增的评分/进度。

### 5.3 后端新增与改动清单

| 文件 / 模块 | 具体改动 |
| --- | --- |
| `backend/internal/upgrade/manifest.go`（新建） | 只读提取 SQLite 各核心表的稳定 ID、关键列规范化哈希、BLOB 内容 SHA-256 与配置快照清单。 |
| `backend/internal/upgrade/reconcile.go`（新建） | 对比前后清单、应用声明式白名单规则、检测孤儿/漏项/关联错位/值篡改，输出脱敏 `ReconcileReport`。 |
| `backend/internal/upgrade/runner.go`（新建） | 编排 `preflight → snapshot → migrate_copy → reconcile → atomic_commit`，含磁盘空间检查、崩溃续跑/清理与 `postUpgradeWrites` 保护锁。 |
| `backend/internal/storage/sqlite.go` | 暴露只读检测 `PendingMigrations(ctx)`，供升级引擎在原地迁移前决定是否触发副本升级流程。 |
| `backend/cmd/curated/main.go` & `upgrade.go`（新建） | 启动阶段在 `MigrateForStartup` 前接入 `upgrade.RunIfPending`；新增离线维护子命令 `curated upgrade status / verify / rollback-check` 供测试与运维排障。 |
| `backend/internal/upgrade/reconcile_negative_test.go`（新建） | **反例测试（Anti-tests）**：构造 5 类故意破坏（对调两部影片的 `movie_file_progress`、删除 1 张 `movie_user_covers`、篡改 1 条 `user_rating`、丢弃 1 个 `movie_files` 分片、注入孤儿外键），验证对账器 100% 报错拦截。 |
| `backend/internal/upgrade/fault_injection_test.go`（新建） | 故障注入测试：空间不足、快照损坏、迁移中断、切换前崩溃、重复启动升级、开放写入后拒绝盲目回滚覆盖。 |

---

## 6. 迁移号与分支协调注意事项

- 当前 `master` 最新迁移为 `0074_capture_preferences.sql`；独立分支 `codex/library-migration` 上已有 `0074_movie_libraries.sql` 与 `0075_local_movie_libraries.sql`。
- 在 `master` 上继续开发时，本计划的新增迁移依次编号为 `0075_movie_field_ownership_and_scrape_changes.sql`、`0076_movie_file_identity_and_vanished.sql`；后续合入 `codex/library-migration` 时统一顺延多库迁移编号并通过 REQ-0068 对账器验证双路径升级。

---

## 7. 开工前待确认的 5 个决策点

1. **今晚的推进顺序与范围**：是按「**REQ-0071/0072 → REQ-0073/0074 → REQ-0068**」推进，还是先做 **REQ-0068**？今晚计划推进其中哪一组？
2. **REQ-0071 首批字段与“主动清空”展示**：首批只做 **标题 / 厂牌 / 发行日**（演员与标签后续另议）是否确认？主动清空后界面直接显示为空并附「已手动清空（受保护）」标签是否符合预期？
3. **REQ-0072 复核页入口位置**：是否整合进现有「**任务中心**（`TaskCenterView`）」作为刮削批次类型（并允许从刮削完成提示直达），还是放在「设置 → 资料库健康」下？
4. **REQ-0074 抽样哈希（`partial_hash`）计算时机**：采用「头+中+尾各 64 KiB + 文件大小」的抽样 SHA-256 时，对本地硬盘在扫描时自动计算并缓存；对网络挂载（SMB/NAS）是同步计算，还是仅在出现失联/候选匹配时按需计算？
5. **REQ-0068 本轮边界**：本轮先在 `master` 落地「通用无损升级引擎 + 全量对账器 + 反例/故障测试」，还是同时切到 `codex/library-migration` 做多库合入与全矩阵演练？
