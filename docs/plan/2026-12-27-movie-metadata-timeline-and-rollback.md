# REQ-0091 · 影片元数据统一变更时间线与整片节点回退

> 2026-12-27 · P1 · `planned` · 0% · 方案修订，尚未实施
>
> [需求台账](../prd/requirements.csv) · 关联需求 REQ-0038、REQ-0066、REQ-0071、REQ-0072

用户可在影片详情的「数据来源与保护」中查看谁改了哪些内容，预览回退的实际结果，确认后恢复整部影片的资料。例如，当前是 #12，回退到 #5 后生成 #13。用户仍能选择 #12 恢复回退前的状态，直至该节点超出保留范围。

## 1. 产品范围与已确认决策

| 范围 | 记录和恢复的内容 |
| --- | --- |
| 9 个元数据字段 | 标题、片商、简介、发行日期、时长、导演、元数据评分、元数据标签、演员。前五项分别保存原值与用户覆盖值，发行日期连同原始年份一起恢复。 |
| 来源与保护 | 每个字段的来源、来源详情、保护、显式清空状态均严格恢复到目标节点。内部并发修订号继续递增。 |
| 个人整理 | 个人标签与题材关联、收藏、个人评分、影评正文、用户自定义封面。 |
| 保持不变 | 播放进度与观看历史、媒体文件与分片、失联状态、LTX、萃取帧本体、字幕、刮削图片资产、全库标签和演员字典。 |

首期仅支持**整片回退**，不提供按字段勾选。每片保留**最近 20 个节点**，含基线和回退记录。回退不删除中间历史，也不撤销全库的题材改名、演员合并或原来的任务。已有刮削、AI、MCP 撤销机制继续独立工作，其实际写入也进入时间线。

**历史数据的可见范围**

清空影评、移除用户封面后，保留期内的历史版本仍可查看和恢复。没有自定义封面的目标节点恢复为使用当前刮削图。历史图片与影评沿用资料库的读取范围，远程只读客户端也可查看，执行回退只允许本机管理端。

## 2. 从查看到确认

1. **查看记录。** `MovieProvenanceDialog.vue` 保留「字段保护」中的来源、锁定、解锁、清空操作，新增「变更时间线」。首次进入该页签时加载，按版本倒序展示序号、本地时间、来源、摘要。无记录时说明「首次修改后会在这里保留修改前后的版本」。加载失败可重试。
2. **展开差异。** 展示该次提交前后的原值、覆盖值、保护与来源变化，封面用缩略图对比。最早保留节点没有前序时只展示该节点状态，并标明「初始状态」或「更早记录已清理」。最新节点显示「当前状态」，其余节点可查看回退预览。
3. **预览整片影响。** 用当前资料与目标节点解析后的实际结果比较，列出所有将改变的内容，突出当前锁定字段、将恢复的保护态、收藏、评分、影评和封面。题材改名和演员合并单列「历史名称 → 当前名称」。明确提示会恢复整片资料并新增记录。执行回退前，未保存的影评草稿须先保存或明确放弃，保存后重新预览。
4. **确认或取消。** 只读或非本机管理端可预览，无执行按钮。结果相同、关联无法解析或目标损坏时说明原因并禁用确认。取消无写入。确认期间禁止重复提交，冲突后废弃旧预览，刷新并由用户再次确认。
5. **展示结果。** 提交成功即显示新版本号，刷新时间线、详情、字段来源、影评编辑状态、封面、列表与筛选缓存。若刷新失败，保留成功提示和「重新加载」入口。网络中断且提交结果未知时先重读时间线，禁止自动重发回退请求。

### 2.1 界面评审稿（待确认）

沿用影片详情更多菜单中的「元数据来源与保护」入口，复用现有弹窗、分段页签和胶囊按钮。标题下显示番号与片名，旁边显示当前封面，方便确认正在修改的作品。正式入口默认保留「字段保护」，评审示例直接展示「变更时间线」。

| 布局 | 查看单次变更 | 查看整片回退的影响 |
| --- | --- | --- |
| 原位展开（推荐） | 保留约 672px 的现有弹窗宽度。每行显示版本、来源、摘要和时间。点击整行原位展开，一次只展开一条。 | 在展开内容下方选择「预览回退」，在同一弹窗内进入确认视图，返回时保留原展开位置。 |
| 左右对照 | 左侧选版本，右侧切换「当时的变更」和「与当前对比」，便于连续核对多个版本。 | 选中旧版本时先对比当前状态，点击「预览回退」再进入确认视图。窄屏将版本选择移到差异上方。 |

两种布局共用同一确认视图。顶部标出目标版本和受保护字段，中间并排展示「当前」和「回退后」，底部写明将生成的版本，只有最终确认使用品牌色主按钮。点击遮罩、关闭或返回均不提交。正式弹窗固定标题与确认操作，正文限高滚动。窄屏允许字段内容折行，触控目标至少 44px。只读、无差异、失效和冲突状态沿用第 2 节规则。

评审示例使用虚构影片。#4 修改并锁定标题、更换封面，#5 新增收藏与个人评分。查看 #4 只显示当次变动，预览回退到 #3 则同时展示标题与保护态、封面、收藏和评分。确认后追加 #6，仍可选 #5 恢复。两版仅供交互评审，布局尚未定稿。

## 3. 写入与快照

### 3.1 统一事务规则

- 升级不批量生成历史。新片和旧片均从首次有效修改开始，初始入库本身不生成节点。写入前在同一事务捕获原状态，业务操作完成后读取最终状态。首次有变化时写入修改前的 `#1 baseline` 和修改后的 `#2`。未发生实质变化时，连基线也不写。
- 同一事务、同一影片只追加一次最终变更，多个字段或同片多条 MCP 撤销合并为一个节点。批量操作先取得受影响影片并保存前态，逐片比较，未改变的影片跳过。内层方法共用外层事务，不自行提交。业务写入、既有审计、节点、裁剪和封面引用清理任一失败，整笔事务回滚。
- 以影片当前最大 `seq + 1` 分配新序号，按写事务串行化并用唯一约束兜底。基线和变更可同一时间生成，排序只看序号。影片移入回收站保留历史，永久删除级联清理。重新导入同番号视为新的影片生命周期。
- 比较全部纳入值及保护态，关联按类型和 ID 去重、稳定排序，名称变化可见。空覆盖与空字符串、个人评分为空与零分、显式清空与未设置分别处理。只改时间戳、任务状态、内部修订号或集合顺序不生成节点。

### 3.2 写入通道清单

以下文件均位于 `backend/internal/storage/`。每个入口覆盖有效写入、无变化及失败回滚。批次关联使用已有任务、审计或批次 ID，不写入请求正文、凭据或会话信息。

| # | 写入通道 | 源码位置与入口函数 | `actor_kind` | `actor_detail` | `batch_ref` |
| --- | --- | --- | --- | --- | --- |
| 1 | 自动 / 手动刮削 | `metadata_repository.go` · `SaveMovieMetadataWithBatch` | `scraper` | `<provider>` | `<scrape_batch_id>` |
| 2 | 愿望单回填 | `wishlist_library.go` · `FillMovieFromWishlist` | `wishlist` | `<provider>` | — |
| 3 | 刮削批次撤销 | `metadata_review.go` · `RevertMetadataScrapeChanges` | `scrape_revert` | — | `<revert_batch_id>` |
| 4 | AI 题材整理应用 | `topic_organization.go` · `ApplyMovieTopics` | `ai_topic` | — | `<job_id>` |
| 5 | AI 题材整理撤销 | `topic_organization.go` · `UndoTopicOrganization` | `ai_topic_undo` | — | `<job_id>` |
| 6 | AI 字段翻译应用 | `organization_translations.go` · `CompleteOrganizationTranslation` | `ai_translation` | `<kind>` | `<job_id>` |
| 7 | MCP 更新个人数据 / 标签 | `mcp_snapshot_writes.go` · `MCPSnapshotUpdateMovieUserData` | `mcp` | `<tool_name>` | `<mcp_batch_id>` |
| 8 | MCP 更新影评 | `mcp_snapshot_writes.go` · `MCPSnapshotSetMovieComment` | `mcp` | `<tool_name>` | `<mcp_batch_id>` |
| 9 | MCP 快照回滚（涉及影片） | `mcp_snapshots.go` · `RevertMCPSnapshotBatch` / `RevertMCPSnapshotEntry`（`movie_user_prefs` / `movie_comment` / 题材改名） | `mcp_revert` | — | `<mcp_batch_id>` |
| 10 | 人工编辑 / 影评 / 字段保护 | `movie_user_prefs_repository.go` · `PatchMovieUserPrefs`、`movie_comment_repository.go` · `UpsertMovieComment`、`metadata_ownership.go` · `SetMovieFieldProtection` | `manual`（AI 确认写入按实际工具区分 `ai_translation` 和 `ai_edit`） | 字段 / 操作说明 | — |
| 11 | 用户自定义封面设置与删除 | `movie_user_cover.go` · `UpsertMovieUserCover` / `DeleteMovieUserCover` | `manual` | `user_cover` | — |
| 12 | 节点回退操作本身 | `movie_revisions.go` · `RollbackMovieToRevision` | `rollback` | `to:#<targetSeq>` | — |
| 13 | 题材改名及撤销 | `topic_rename.go` · `RenameLibraryTopic`，`mcp_snapshot_writes.go` · `MCPSnapshotUpsertTopic`，`mcp_snapshots.go` · `restoreTopicSnapshotTx` | `manual` / `mcp` / `mcp_revert` | `topic_rename` | 有则沿用 MCP 批次 |
| 14 | 演员合并 | `actor_merge.go` · `ApplyActorMerge` | `system` | `actor_merge` | 合并审计 ID |
| 15 | 启动时修正旧译文来源 | `metadata_ownership.go` · `ReconcileLegacyAITranslationOwnership` | `system` | `legacy_translation` | — |

题材改名前按标签 ID 收集所有关联影片，只改描述不记账。演员合并覆盖同时关联两位演员的影片。启动修正和封面增删需改为显式事务。启动修正只记录真正变化的影片，重复启动或重放回执不追加。

### 3.3 快照与差异

`snapshot_json` 使用 `schemaVersion = 1`，保留完整可恢复状态。直接读取业务表，避免从已经合并展示值的详情 DTO 反推原值。

| 分组 | 字段与规则 |
| --- | --- |
| 业务原值 | `title, studio, summary, releaseDate, year, runtimeMinutes, director, rating`。直接保存 `movies.year`，即使日期为空也保留独立年份。 |
| 可空覆盖 | `userTitle, userStudio, userSummary, userReleaseDate, userRuntimeMinutes`。回退同时恢复原值和覆盖值，展示年份沿用现有计算规则。 |
| 标签与演员 | `metadataTags, userTags, actors` 分别为 `[{id, name}]`，记录当时的字典 ID 和名称。标签类型由所属数组确定，题材使用关联的 `tags.id`。 |
| 个人数据 | `favorite, userRating, comment`。个人评分可空，未写过影评按空正文比较。 |
| 来源与保护 | `ownership` 按 9 个字段名保存 `sourceKind, sourceDetail, protected, valueCleared`。缺行按 `defaultFieldOwnership` 补齐，修订号和更新时间不参与恢复。 |
| 自定义封面 | `userCover` 为空或包含 `coverHash, sourceKind, frameIds`。哈希与节点外键一致，图片字节在历史记录中只存于封面快照表。 |

`changed_fields_json` 仅存本次变动的字段名和类别，不重复存储旧值、旧影评或前一张图片的哈希。读取历史时由**相邻的保留快照**生成差异。读取预览时由**当前状态和解析后的目标**生成差异。两处共用结构 `{field, kind, before, after}`，类别为 `value / ownership / cover`，封面值只含引用和来源。最早节点始终返回空差异与该节点状态，不向客户端发送已裁剪的前态。

### 3.4 存储结构草案

候选迁移 `backend/internal/storage/migrations/0082_movie_metadata_revisions.sql`，实施时按实际序号顺延。只新增两张表，沿用 `UNIQUE(movie_id, seq)` 支持按片倒序取数。无封面用 SQL `NULL`，有封面则必须引用已保存的快照。

```sql
-- Content-addressed storage for user-cover snapshots referenced by movie_metadata_revisions.
CREATE TABLE IF NOT EXISTS movie_user_cover_blobs (
  cover_hash TEXT PRIMARY KEY,
  source_kind TEXT NOT NULL CHECK (source_kind IN ('single_frame', 'composition')),
  frame_ids_json TEXT NOT NULL,
  layout_json TEXT NOT NULL DEFAULT '',
  crop_json TEXT NOT NULL,
  full_mime TEXT NOT NULL,
  full_blob BLOB NOT NULL,
  wall_mime TEXT NOT NULL,
  wall_blob BLOB NOT NULL,
  created_at TEXT NOT NULL
);

-- Unified per-movie metadata change timeline and whole-movie snapshots (capped at 20 per movie).
CREATE TABLE IF NOT EXISTS movie_metadata_revisions (
  id TEXT PRIMARY KEY,
  movie_id TEXT NOT NULL REFERENCES movies(id) ON DELETE CASCADE,
  seq INTEGER NOT NULL CHECK (seq > 0),
  actor_kind TEXT NOT NULL,
  actor_detail TEXT NOT NULL DEFAULT '',
  batch_ref TEXT NOT NULL DEFAULT '',
  changed_fields_json TEXT NOT NULL,
  snapshot_json TEXT NOT NULL,
  cover_hash TEXT REFERENCES movie_user_cover_blobs(cover_hash) ON DELETE RESTRICT,
  created_at TEXT NOT NULL,
  UNIQUE (movie_id, seq)
);

CREATE INDEX IF NOT EXISTS idx_movie_metadata_revisions_cover_hash
  ON movie_metadata_revisions (cover_hash);
```

## 4. 回退与一致性

### 4.1 解析共享标签与演员

历史展示保留原名。预览和执行使用同一解析逻辑，只替换当前影片的关联，不重新创建旧名称、拆分演员或重命名全库标签。

| 场景 | 预览与执行规则 |
| --- | --- |
| 同一标签改名 | 按标签 ID 和类型定位，使用现名。举例，题材 A 已改名为 B，回退时展示「A → B」，仍关联 B。个人标签与同名元数据标签互不替代。 |
| 演员已合并 | 先查演员 ID。已删除时沿 `actor_merge_audits.source_actor_id → target_actor_id` 追溯到现存演员，支持多次合并，多个旧 ID 对应同一演员时去重并提示。 |
| 字典项缺失或身份不明确 | 标签不存在、类型变化、合并链断裂、分叉或循环时列出受影响项，禁止整片执行。不得仅凭同名猜测、跳过字段或部分恢复。 |
| 映射后与当前完全相同 | 保留历史映射说明，标为「无需回退」，不生成节点，不递增任何修订号。 |

个人标签集合改变时，在替换前用解析后的目标名称调用 `recordManualTopicDecisionsTx` 与当前集合比较并记录人工增删，再按已验证 ID 替换关联。保持后续 AI 整理对人工决定的约束。全库改名本身沿用原有标签修订规则，影片时间线单独记录名称变化。

### 4.2 预览与并发校验

1. 预览用同一个只读事务加载影片、当前头节点、目标节点、关联映射和封面引用。返回当前序号 `currentHeadSeq` 与 `previewKey`。可执行时，后者是对影片 ID、头节点和目标节点唯一 ID、当前业务状态、解析结果和映射说明的稳定摘要，排除时间戳和本地化文案。它用于检测预览变化，授权仍由服务端独立检查。
2. 确认必须带回 `expectedHeadSeq` 和 `previewKey`。在取得写入权的同一 SQLite 事务内，先校验头序号，再读取目标并重新解析和核对摘要。头变更优先报告版本冲突，即使目标刚被裁剪。即便当前影片已不关联旧题材，预览后该题材改名也会使摘要失效。删除后同番号重新入库即使序号相同，也不能复用旧预览。
3. 校验通过且有有效变化时，原子恢复第 3.3 节的全部内容，包括 `release_date` 和 `year`。对 9 个字段逐一恢复目标的四项保护属性，`movie_field_ownership.revision` 和 `movie_tag_revisions.revision` 分别从各自当前值加一，缺行按零起算。新节点写入实际恢复后的状态，保留映射后的现名。任何失败均不得留下部分结果。
4. 原子提交后才处理磁盘缓存。同一预览重复确认时，第二次因头版本改变而失败。数据库繁忙需要重新取得写事务时必须重新校验，不能沿用先前检查的结果。

### 4.3 封面引用、裁剪和磁盘缓存

- **去重。** 对来源、按顺序排列的帧 ID、布局、裁切、两份 MIME 和图片字节做规范化、带边界的编码后计算 SHA-256，不含时间戳。相同图片但不同裁切参数须能独立恢复。首次有效修改前保存旧封面，已有历史且封面未变时沿用头节点的哈希。常规编辑和批量整理不重复加载图片字节。
- **裁剪。** 先写新节点，再按影片保留序号最大的 20 个节点。只对本次被裁剪或永久删除涉及的哈希检查全库剩余引用，最后一个引用消失时才删除封面快照。永久删除前先收集候选哈希。回退到即将被裁剪的最早节点时，新节点已持有其封面引用。
- **举例。** #1 用封面 A，#2 换为 B，之后未再更换。写入 #21 后只保留 #2 至 #21。#2 仍能预览和恢复 B，不请求 A。即使另一部影片仍引用 A，本片也不再有权通过历史接口读取 A。
- **事务内。** 目标有封面时从快照表恢复 `movie_user_covers` 的来源、帧、布局、裁切、MIME 与两份图片，无须原帧仍存在。目标无封面时删除当前封面行。快照缺失或损坏时拒绝回退。业务表、封面字节和新节点同事务提交，提交前不删改磁盘文件。
- **提交后。** 对发生变化的封面，由缓存方法统一持有现有文件锁并重读最新封面版本，按当前数据库状态清理或重建缓存。`movie_user_cover.go` 的 `userCoverRevision`、列表与详情图片版本需纳入封面内容哈希，避免同秒等长图片误命中。无历史的旧封面可沿用原版本，首次留痕后切换。异步重建不得用过期版本覆盖更新的图。
- **故障恢复。** 数据库是封面事实源。写盘失败返回已提交及 `cacheStatus = pending`，前端提示「资料已恢复，封面待刷新」。下次读取校验版本并通过 `ensureUserCoverFiles` 重建，失败期间不展示旧缓存。无封面行时直接回落刮削图并重试清理。进程在提交后退出也走同一恢复逻辑，缓存重试只操作文件。

## 5. HTTP 契约草案

时间线、预览与执行响应使用 `Cache-Control: no-store`。读取沿用现有资料库访问规则。执行路由使用 `localServerManagement`，服务端独立校验直接本机管理权限。历史封面使用独立路径，避免 Go `http.ServeMux` 将封面和预览两条模式判为冲突。

| 方法与路径 | 请求和响应 |
| --- | --- |
| `GET /api/library/movies/{movieId}/revisions` | 返回 `{movieId, headSeq, retentionLimit: 20, items}`。空列表时 `headSeq = 0`。条目含 `seq, createdAt, actorKind, actorDetail, batchRef, changedFields, changes, hasPredecessor`，仅最早节点附 `state`，不下发图片字节。 |
| `GET /api/library/movies/{movieId}/revisions/{seq}/rollback-preview` | 返回 `{movieId, currentHeadSeq, targetSeq, targetCreatedAt, targetActorKind, targetActorDetail, changes, affectedProtectedFields, mappings, blockers, hasChanges, previewKey}`。`mappings` 说明历史关联及实际目标，`blockers` 列明无法恢复的字段和原因。有阻断原因或无变化时 `previewKey` 为 `null`。 |
| `POST /api/library/movies/{movieId}/revisions/{seq}/rollback` | 请求体 `{expectedHeadSeq: number, previewKey: string}`，两项均必填。成功返回 `200 {movieId, rolledBackToSeq, newRevision, cacheStatus}`。`cacheStatus` 取 `unchanged / ready / pending`。详情和影评独立重读，避免刷新失败掩盖提交结果。 |
| `GET /api/library/movies/{movieId}/revision-covers/{coverHash}` | 只返回该影片保留节点仍引用的 `wall_blob` 及对应 MIME。按影片 ID 与哈希联合检查，`Cache-Control: private, no-cache`，重用前重新校验归属。 |

| 状态 | 条件与处理 |
| --- | --- |
| 400 | 路径序号非法、哈希格式错误、提交版本缺失或非正整数、预览标识缺失或格式非法。 |
| 403 | 非本机管理端执行回退。 |
| 404 | 影片、目标节点不存在，或该影片无此历史封面引用。已裁剪的目标需刷新列表。 |
| 409 `REVISION_HEAD_CHANGED` | 提交时头版本已改变，保留期间所有修改，刷新后重新预览。 |
| 409 `REVISION_PREVIEW_CHANGED` | 头序号相同但预览摘要变化，例如原来关联的题材又被改名。重新预览并确认。 |
| 409 `REVISION_BLOCKED` / `REVISION_NO_CHANGES` | 提交时无法完整恢复或结果无变化。返回原因，不写入。 |

预览遇到可识别的关联或快照问题时返回阻断原因。执行时先判权限、参数、影片与头版本，再判目标存在性、阻断原因和预览变化，最后判有无变化。未知快照版本禁止按默认值覆盖。所有 4xx 均无业务写入。

## 6. 实施边界与阶段

以下均为后续实施内容，本次方案整理不创建迁移、不注册端点、不修改运行时代码。

| 阶段 | 交付内容 | 对应验收 |
| --- | --- | --- |
| M1 存储核心 | 第 3.4 节迁移、`backend/internal/{storage,contracts}/movie_revisions.go`、快照比较、映射、恢复、留存和封面引用管理。 | A1、A3–A6、A9 |
| M2 写入接入 | 第 3.2 节逐入口接入，覆盖批量事务、启动来源修正、永久删除、封面版本和提交后缓存处理。确保所有通道接入后再启用记录，防止部分接入期间的历史断档。 | A1–A6、A8、A9 |
| M3 HTTP | `backend/internal/server/server.go`、`ports.go`、`movie_revision_handlers.go` 和契约测试，验证完整路由表、权限、错误码与并发。 | A6–A8 |
| M4 前端 | Web、Mock、双页签、预览与确认、刷新、中文/英文/日文文案和组件测试。 | A7、A8、A10 |
| M5 联调 | Playwright 跨渠道回归，核对升级、性能及实际验收证据。实现后同步 `API.md`、`API.zh-CN.md`、`README.md`、`CLAUDE.md`、`docs/guide.md`、`.cursor/rules/project-facts.mdc`、`docs/reference/architecture-and-implementation.html` 与 PRD 台账和看板。 | A1–A10 |

**前端落点**

- 在 `src/api/types.ts`、`src/api/endpoints.ts` 增加 DTO、三个请求方法和历史封面 URL 构造。`src/services/contracts/library/movies-contract.ts` 定义契约，由 `web-library-movies.ts`、`mock-library-movies.ts` 对接。组件不直接调用 HTTP。
- `MovieProvenanceDialog.vue` 复用现有字段保护页，增加 `MovieRevisionTimeline.vue` 与 `MovieRevisionRollbackDialog.vue`。`DetailPanel.vue` 绑定 `@updated`，父容器同步详情与影评，切换影片或关闭弹窗时废弃迟到的请求结果。摘要、来源和错误提示由 `src/locales/{zh-CN,en,ja}.json` 生成。
- Mock 在当前会话内模拟基线、20 条裁剪、差异、冲突、映射及回退，封面不发送后端请求。收藏与个人评分继续通过 `jav-library-movie-prefs` 跨刷新保留，影评沿用本地存储。模拟时间线随页面重载重置，首次改动前从最新本地状态取基线。

## 7. 验收用例

| 编号 | 场景 | 必须观察到的结果 |
| --- | --- | --- |
| A1 | 新旧影片首次同值保存，再只锁定一个字段，随后解锁。 | 同值不写。锁定时生成 #1、#2。解锁生成 #3。锁定与清空独立展示，基线可恢复。 |
| A2 | 对第 3.2 节每个入口测试有效修改、跳过与失败。批量撤销包含同片多字段和未变化影片，注入节点写入失败。 | 每片每事务最多一个实际变更节点，来源准确。失败时业务数据、原审计、时间线和封面引用一起回滚。重复启动不新增记录。 |
| A3 | 刮削、翻译、手改、保护、影评及封面操作交错后回退至 #5，再回到原 #12。 | 依次生成 #13、#14。核对所有原值及覆盖、9 项保护态、个人资料、两份封面和各修订号。旧刮削撤销、AI 缓存和任务按新修订判断。播放进度、LTX 与文件不变。 |
| A4 | 发行日期跨年、仅有年份无日期、同时存在用户日期覆盖。 | 回退后原始日期、独立年份、展示年份和年份筛选一致，不残留新年份。 |
| A5 | 题材改名及 MCP 撤销、演员连续合并、双演员合为一人、标签缺失与合并链异常。 | 受影响影片都留痕。历史原名可查，实际关联与预览一致，不复建旧名称，不改变其他影片。无法唯一解析时零写入。 |
| A6 | 连续写入 21 条、回退到最早节点、两片共享封面、删除最后一个引用、请求其他影片的哈希。 | 始终至多 20 条，序号不复用。最早节点无失效差异，引用存在时保留图片，最后引用删除时回收。跨片无引用返回 404。 |
| A7 | 完整路由注册与分发、远程读写、缺参、预览后另一页只改收藏、仅历史题材改名、重复确认、同番号重建。 | 启动无冲突。远程只读，非法提交返回对应 4xx。头或映射变化均阻止旧确认。并发确认只有一次成功。 |
| A8 | 同一秒替换为同字节数的不同图片、原帧已删、恢复无封面、提交后写盘失败或进程退出。 | 详情与墙卡无旧图。失败时可识别已提交状态，恢复读取后图片正确，无重复节点，删除封面后使用当前刮削图。 |
| A9 | 旧库无损升级、千片批量写入和无变化重跑。 | 升级对账通过，无批量空基线。记录耗时、数据库增量及封面读写次数。重跑不重复保存或读取未变的封面字节。 |
| A10 | Web 与 Mock 三语查看、展开、取消、草稿处理、切换影片、回退、刷新失败重试。 | 无跨影片状态串用。结果与列表、详情、影评和筛选一致。Mock 刷新后收藏与评分仍在。 |

### 方案校验与实施后验证

本次将方案中的 4 条候选路由与当前工作区的 219 条既有路由模式放入临时 Go 路由器，注册和 4 个示例请求的分发均通过。建表草案在内存 SQLite 中验证了唯一约束、可空封面外键、21 条裁剪至 20 条、跨片共享引用及永久删除后的清理。裁剪和清理由验证脚本模拟。以上只验证设计可行性，A1–A10 仍待实施后验收。

**实施后的验证命令**

- 后端（在 `backend/` 下执行）：
  - `go vet ./...`
  - `go test ./internal/storage/... ./internal/server/... ./internal/app/... ./internal/upgrade/...`
- 前端（在仓库根目录执行）：
  - `pnpm typecheck && pnpm lint`
  - `NODE_OPTIONS=--no-experimental-webstorage pnpm test`
  - `pnpm test:contract`
  - `pnpm test:e2e`
  - `VITE_USE_WEB_API=true pnpm build`
- PRD 台账校验（在仓库根目录执行）：
  - `python3 scripts/prd/prd_lint.py docs/prd/requirements.csv`
  - `python3 scripts/prd/render_requirements_html.py --check`
  - `python3 -m unittest discover scripts/prd/tests -v`
