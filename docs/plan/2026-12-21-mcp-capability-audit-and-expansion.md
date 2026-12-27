# Curated MCP 能力盘点、治理体系与前瞻架构重构方案

日期：2026-12-21\
状态：in-progress（M1 核心治理底座 + 7 大 Capability Packs + Tier-2 显式高权限开关 + 愿望单/推荐/字幕/多模态/播放深链/健康复核 + Resource Templates + `structuredContent` 已落地；M2 多 Client Scoped Token 与 M4 SSE/stdio 桥接待推进）\
前置文档：[`2026-11-29-mcp-readonly-interface.md`](2026-11-29-mcp-readonly-interface.md) · [`2026-11-29-mcp-snapshots-and-writes.md`](2026-11-29-mcp-snapshots-and-writes.md)\
范围说明：本文暂不讨论数据脱敏与权限开放边界，聚焦 **Curated MCP 的能力治理、架构重构与前瞻演进**。趁当前仍处早期、兼容包袱轻，一次把骨架做到最佳形态。

---

## 1. 核心诊断：为什么早期就该大刀阔斧重构？（源码级架构根因）

### 1.1 现有基线摘要

- **传输与协议**（`backend/internal/mcp/server.go`）：Streamable HTTP（`POST / DELETE /api/mcp`，`GET` 返回 `405`，无 SSE、无 `stdio` 桥接），支持 `2024-11-05`、`2025-03-26`、`2025-06-18`；所有返回均为纯文本 JSON。
- **Tools（38 个 = 25 只读 + 13 事务级快照写入）**：
  - **25 个只读**（`query.go` 12 + `catalog.go` 4 + `curation.go` 5 + `book.go` 4）：概览/消歧（2）、影片（2）、演员（2）、观看/洞察（3）、萃取帧（2）、视图/愿望单/题材（3）、策展与整理查询（5）、漫画/写真（4）、任务（2）。
  - **13 个快照写入**（`mcp_write.go`）：批次控制（2）、影片个人数据与评论（2）、题材与已保存视图（4）、漫画/写真（4）、演员（1）。
- **Resources（3 个静态 URI）**：`curated://overview`、`curated://saved-views`、`curated://topics`。
- **Prompts（3 个只读）**：`pick_movie_tonight`、`watch_insights_summary`、`library_curation_check`。

### 1.2 六个深层架构病根

| 病根 | 源码实证 | 放任不管的后果 |
| --- | --- | --- |
| **1. 历史双轨分裂** | REQ-0069 退役内置 Chat 后，`core.Registry` 仍混装两套平行写工具（`write.go` 的 `save_*` / `update_*` vs `mcp_write.go` 的 `mcp_*`）；命名割裂（读无前缀、写带冗余 `mcp_` 前缀）；错误码仍残留 `AI_CHAT_FAILED` | 新能力不断重复造轮子，模型误解错误语义与工具归属 |
| **2. 扁平暴露与死工具污染** | `mcp/server.go` 的 `exposedDefinitions()` 未做运行态 Beta 门控：漫画/写真 Beta 关闭时仍有 **8 个死工具**挂在 `tools/list`；无能力包分层 | 未来扩到 70+ 工具时，上下文 Token 剧烈膨胀，选工具准确率大幅下滑 |
| **3. 手写 Schema 导致契约漂移成为必然** | `mcpSavedViewFiltersSchema()` 声明 `query/actors/studios/tags/minRating/sortBy/sortOrder`，而 `contracts.SavedViewFiltersV1` 实际字段为 `q/actor/studio/tag/mode/userRating/unrated/resolution/addedWithinDays/year/runtime/catalog/sort`（叠加 `AdditionalProperties: false`）；`search_movies` 落后于 `ListMoviesRequest`；`get_movie_detail` 丢弃 `files/director/userCover/fieldProvenance`；`comicDetailCard`/`photoDetailCard` 丢弃 `metadata`/`originalTitle`/`isFavorite` | 外部 Agent 按 Schema 传参被静默丢弃；刚写入的漫画/写真元数据自己读不回来；每加一个字段都要手改三处 |
| **4. 二元权限模型无法承接行动与治理** | 仅单一 `writeEnabled` 布尔值 + 单一全局 Bearer Token（`config/mcp.go`） | 无法区分“安全改标签”“拉起播放/触发异步作业”“高影响合并/撤销”，也无法给不同 Agent 按需授权 |
| **5. 业务域与原子粒度严重不完整** | 缺全局分面聚合（`facets`）、缺批读（`batch_get`）与批写（`batch_update`；`preview_movie_topic_changes` 一次 50 部，写却只能单片）、缺愿望单闭环、首页推荐与反馈、字幕台词检索、多模态读图、萃取帧封面/剪辑、健康/刮削复核/失联恢复、播放动作与 MCP 自省 | 外部 Agent 只是“带标签写入的资料查改器”，还不是能自主干活的工作台 |
| **6. 协议红利未释放** | 零 `outputSchema` / `structuredContent`、零 `resources/templates/list`、零 `image` content block、零 SSE `notifications/progress` / `list_changed`、零 `stdio` 桥接 | 只能靠纯文本 JSON 硬扛强视觉/强长文本媒体库，无法适配现代 MCP 宿主 |

---

## 2. 总体架构蓝图（Curated MCP v2）

```mermaid
flowchart TD
    Clients["外部 Agent 宿主 (IDE / Desktop / CLI / 语音 / 视觉)"]
    Transport["双传输层: Streamable HTTP+SSE / stdio 桥接"]
    Auth["Scoped Client Auth & Capability Profile 裁剪"]
    Gateway["Typed Capability Gateway (4+1 执行语义 / 契约校验 / 限流 / 审计)"]

    subgraph Surface["能力面 (单 Client 活跃工具控制在 25-35 个)"]
        Packs["7 大正交 Capability Packs"]
        Res["Resource Templates (动态 URI)"]
        Prompts["Workflow Prompts (复合工作流)"]
    end

    subgraph Engine["Curated 核心服务与安全底座"]
        Domain["Domain Services (影片 / 演员 / 书库 / 字幕 / 萃取 / 推荐 / 健康 / 播放)"]
        Snap["SQLite 事务级行快照引擎 (批次 / Diff / 冲突热回滚)"]
        Jobs["异步任务与事件总线 (SSE 进度 / 取消 / 幂等)"]
        Proposals["Tier 3 高影响提案队列 (审批 / 显式高权)"]
    end

    Clients --> Transport
    Transport --> Auth
    Auth --> Gateway
    Gateway --> Packs
    Gateway --> Res
    Gateway --> Prompts
    Packs --> Domain
    Res --> Domain
    Domain --> Snap
    Domain --> Jobs
    Domain --> Proposals
```

核心设计原则：**单一事实源（Contract-First）· 正交命名（AX First）· 分包动态裁剪（零死工具、控 Token）· 四级执行语义（敢放开、可回滚、可审批）· 协议满血（结构化 + 多模态 + 流式）**。

---

## 3. 治理支柱一：命名统一与正交原子能力建模（AX 工程规范）

### 3.1 统一 `<domain>_<verb>` 命名，彻底废弃 `mcp_` 前缀

外部 Agent 视角下，所有工具都在 MCP 里，`mcp_` 前缀属于内部实现泄漏；同时消除 `list_` / `get_` / `search_` / `mcp_update_` 混杂。

| 旧工具名（v1） | 新工具名（v2） | 变更说明 |
| --- | --- | --- |
| `get_library_overview` | `library_overview` | 去冗余动词；同期新增 `library_facets` |
| `resolve_entities` | `entities_resolve` | 域前缀统一 |
| `search_movies` / `get_movie_detail` | `movies_search` / `movies_get` | 同期补 `movies_batch_get`、`movies_related` |
| `mcp_update_movie_user_data` / `mcp_set_movie_comment` | `movies_update` / `movies_batch_update` / `movies_set_comment` | 废除 `mcp_` 前缀，引入批写与原生 `dryRun` |
| `list_actors` / `get_actor_profile` / `mcp_update_actor_data` | `actors_list` / `actors_get` / `actors_update` | 同期可扩 `actors_collaborations`、`actors_merge_propose` |
| `list_topics` / `preview_movie_topic_changes` / `mcp_upsert_topic` / `mcp_update_movie_topics` | `topics_list` / `topics_get` / `topics_upsert` / `movies_batch_set_topics` | 预览统一收敛为 `dryRun: true` |
| `list_saved_views` / `run_saved_view` / `mcp_create_saved_view` / `mcp_update_saved_view` | `views_list` / `views_run` / `views_create` / `views_update` / `views_delete` / `views_reorder` | 完整 CRUD + 修复 `SavedViewFiltersV1` 契约 |
| `search_wishlist` | `wishlist_search` / `wishlist_check` / `wishlist_add` / `wishlist_update` | 补齐查重与写入闭环 |
| `search_curated_frames` / `get_curated_frames_stats` | `frames_search` / `frames_stats` / `frames_tags_list` / `frames_update_tags` / `frames_get_image` | 补齐洞察、打标与看图 |
| `search_comics` / `get_comic_detail` / `mcp_update_comic_*` | `comics_search` / `comics_get` / `comics_update` / `comics_set_comment` / `comics_pages_list` | 写真对称 `photos_*` |
| `mcp_begin_change_batch` / `mcp_end_change_batch` | `changes_begin_batch` / `changes_end_batch` / `changes_list` / `changes_get` | 补齐快照自省 |
| 新增核心域 | `recommendations_get` / `recommendations_feedback`、`subtitles_search` / `subtitles_read`、`playback_launch` / `app_deep_link`、`import_check_codes`、`health_summary`、`scrape_batches_list` | 填补核心空白域 |

### 3.2 四项 AX 原子设计铁律

1. **原生 `dryRun` 一等公民**：所有批写与高风险写工具内置 `dryRun: boolean`，复用同一套参数校验、乐观锁与差异计算代码，彻底告别“preview 一套实现、apply 另一套实现”的割裂。
2. **统一字段裁剪与分页契约**：所有 `*_get` / `*_batch_get` 支持 `include`（按需展开 `files`、`provenance`、`subtitles`、`frames`、`comment`、`progress`、`metadata`）与可选 `fields`；所有列表统一 `limit`（默认 20，最大 50）+ `offset`/`cursor` + `total` + `hasMore`。
3. **可恢复错误契约 v2**：全面淘汰遗留的 `AI_CHAT_FAILED`，统一结构：
   ```json
   {
     "code": "VIEW_INVALID_FILTER",
     "message": "unknown filter field 'actors'; did you mean 'actor'?",
     "retryable": false,
     "hint": "Use singular 'actor' with comma-separated canonical names from actors_list."
   }
   ```
   `hint` 字段直接指导外部 Agent 自我修正，减少无效重试。
4. **多模态 Token 预算治理**：所有 `*_get_image` 工具默认返回受控缩放图，支持 `detail: "thumb" | "medium" | "high"`（默认 `medium`，长边 ≤ 768px；`thumb` ≤ 320px），避免原图瞬间撑爆外部模型上下文窗口。

---

## 4. 治理支柱二：7 大 Capability Packs + 动态工具面（治工具爆炸）

随着能力扩至 60–80 个原子工具，全量扁平暴露会导致选工具变差且极度浪费 Token。引入 **正交 Capability Packs**，单个 Client 按场景勾选后，常规活跃工具控制在 **25–35 个黄金区间**：

| Pack ID | 默认状态 | 职责边界 | 核心原子能力（代表） |
| --- | --- | --- | --- |
| `core.catalog` | 默认必开 | 只读检索、全局聚合与关系图谱 | `library_overview`、`library_facets`、`tags_list`、`entities_resolve`、`movies_search`（含 `fc2`/`year`/`runtime`/`unrated`/`topicId`/`sort`/排除）、`movies_get`、`movies_batch_get`、`movies_related`、`actors_list`、`actors_get`、`actors_collaborations`、`topics_list`、`topics_get`、`views_list`、`views_run`、`insights_overview`、`insights_breakdown`、`insights_compare`、`watch_history`、`watch_time_daily` |
| `core.curation` | 默认开启 | 可回滚事务级快照整理与自省 | `changes_begin_batch`、`changes_end_batch`、`changes_list`、`changes_get`、`movies_update`、`movies_batch_update`（含 `dryRun`）、`movies_batch_set_topics`（含 `dryRun`）、`movies_set_comment`、`actors_update`、`topics_upsert`、`views_create`/`update`/`delete`/`reorder`、`curation_org_status`、`curation_metadata_gaps`、`resume_candidates` |
| `discovery.wishlist` | 按需开启 | 首页发现、反馈调教、愿望单与导入预检 | `recommendations_get`（含 `reasons`/`feedbackEffects`）、`recommendations_refresh`、`recommendations_feedback_list`/`submit`、`wishlist_search`、`wishlist_check`（最多 100 番号）、`wishlist_add`、`wishlist_update`、`wishlist_fill_movie`、`import_check_codes` |
| `media.subtitles` | 按需开启 | 字幕资产、台词检索与 AI 字幕流水线 | `subtitles_list`、`subtitles_audio_tracks`、`subtitles_read`（按时间段/行号分页）、`subtitles_search`（单片/跨片台词时间轴）、`subtitles_jobs_list`/`get`/`start`/`cancel`/`retry` |
| `media.visual` | 按需开启 | 多模态看图、萃取帧洞察/打标与封面/切片创作 | `frames_search`、`frames_stats`、`frames_tags_list`、`frames_actors_list`、`frames_insights`、`frames_update_tags`、`movies_get_cover_image`、`movies_get_preview_images`、`frames_get_image`、`books_get_page_image`、`user_cover_preview`/`set`/`delete`、`media_extract_frame`、`media_create_clip` |
| `books.library` | **Beta 动态门控** | 漫画与写真完整对称读写 | `comics_*`、`photos_*`（含完整 `metadata`/`originalTitle`/`isFavorite`/页列表/`favorite`/`rating`/`tags`/阅读进度）—— **Beta 关闭时在 `tools/list` 彻底隐身，零死工具** |
| `ops.control` | 按需开启 | 播放动作、健康巡检、刮削复核、失联恢复与异步作业 | `playback_launch`、`playback_update_progress`、`movies_mark_played`、`app_deep_link`、`health_summary`、`health_scan_start`、`scrape_batches_list`/`get`/`revert`、`file_recovery_list`/`confirm`/`reject`、`movies_provenance_get`/`set_protection`、`actors_merge_propose`、`library_scan_start`、`scrape_movie_start`、`scrape_actor_start`、`org_job_start`/`items_get`、`tasks_get`/`list_recent` |

**动态工具面与渐进式发现**：
- 当 Beta 开关、Client Pack 授权或全局写入开关变更时，通过 `notifications/tools/list_changed` 主动通知在线宿主刷新工具列表。
- 对上下文极敏感的轻宿主，后续可扩展 **Progressive Disclosure 模式**：默认只暴露核心检索工具 + `capabilities_search(query)` 元工具，按需发现并解锁具体 Pack 工具。

---

## 5. 治理支柱三：4+1 级执行语义（Execution Tiers）与多客户端 Scoped Token

### 5.1 Execution Tiers 取代二元 `writeEnabled`

| Tier | 名称 | 涵盖操作 | 强制护栏 |
| --- | --- | --- | --- |
| **Tier 0** | Pure Read | 所有检索、分面聚合、台词检索、推荐解读、健康只读报告、受控多模态读图 | 只读限流、结果大小上限、图片缩放上限 |
| **Tier 1** | Reversible Snapshot Write | 影片/演员/漫画/写真个人数据与评论、题材与视图 CRUD、萃取帧打标、愿望单增改、批写 | SQLite 同事务 `before/after` 行快照、命名批次、单批/每分钟限额、冲突感知热回滚、自省可见 |
| **Tier 2** | Ephemeral Action & Async Job | 拉起本机播放、深链生成、同步播放进度、抽帧/GIF 剪辑、扫描、刮削、字幕作业、AI 整理作业、首页推荐刷新 | 幂等 Key、返回 `jobId` + 取消入口、独立并发配额、长任务进度推送 |
| **Tier 3** | High-Impact Governance Proposal | 演员合并、刮削批次撤销、失联文件重连/拒绝、批量解锁/清空字段保护、用愿望单回填影片 | **默认生成 Dry-Run Proposal 进入 Curated 待审批队列**；仅当用户显式开启“允许直执 Tier 3”时才允许直接落地，且全量留存审计快照 |
| **Tier X** | Structural Never | 物理删除文件、清空回收站、库路径增删/迁移/rebind、磁盘直写、PIN/Token/安全设置、备份恢复 | **结构性永不注册**，与权限开关解耦 |

### 5.2 多客户端 Scoped Token 体系

从当前的单一全局 `cmcp_...` Token 升级为多 Client 凭证模型（配置文件仍只存 SHA-256 哈希与尾号）：

- **示例配置**：
  - `Cursor（整理助手）`：`core.catalog` + `core.curation` + `books.library`，最高 `Tier 1`
  - `桌面语音/选片助手`：`core.catalog` + `discovery.wishlist` + `ops.control`（仅播放/深链子集），最高 `Tier 2`
  - `视觉打标脚本`：`core.catalog` + `media.visual`，最高 `Tier 1`，独立较低每分钟限额
- **每个 Client 独立属性**：`clientId`、`name`、`tokenHash`、`tokenHint`、`enabledPacks[]`、`maxTier`、`readsPerMinute`、`writesPerMinute`、`maxWritesPerBatch`、`lastSeenAt`、`revoked`。
- **审计升级**：`ai_tool_invocations` 增加 `client_id` / `tier` / `pack`，支持按客户端排查误操作与错误热点。

---

## 6. 治理支柱四：Contract-First 工程化与自动化防漂移机制

1. **Typed Tool Framework（泛型注册 + 单一事实源）**：
   - 在 `backend/internal/agent/core/` 引入强类型泛型定义 `RegisterTyped[In, Out](reg, meta, handler)`。
   - 由 Go struct + struct tags（`json`、`desc`、`enum`、`min`、`max`、`required`）自动派生 `InputSchema` 与 `OutputSchema`，并统一反序列化与校验，**彻底废除手写 `map[string]core.Schema` + 手写 `decodeArgs` 双份维护**。
   - `SavedViewFiltersV1`、`ListMoviesRequest` 等领域契约直接复用或通过结构嵌入生成 Schema，从根源消灭契约漂移。
2. **自动化契约守门测试（CI Gate）**：
   - `TestMCPContractConsistency`：校验所有注册工具符合 `<domain>_<verb>` 命名、无遗留 `AI_CHAT_FAILED`、无已下线工具泄漏、Beta 关闭时零死工具暴露、每个工具均携带完整 `ExecutionTier` 与 `ToolAnnotations`。
   - `TestMCPRoundTripSymmetry`：校验所有写入工具可修改的字段集合 ⊆ 对应读取工具可回读的字段集合（彻底堵死漫画/写真 `metadata` 写完读不回类 Bug）。
   - `TestMCPDryRunNoMutation`：校验所有带 `dryRun` 的工具在 `dryRun: true` 时 SQLite 行数与快照表零变化。
3. **MCP 黄金评测集（Agent Eval Suite）**：
   - 沉淀 15–20 个覆盖核心场景的合成库回归任务（条件筛选排序、全局分面统计、愿望单查重入单、跨片批写+回滚自检、字幕台词定位、漫画看图识别写回、健康巡检提案），持续追踪：
     - 工具选择一次命中率
     - 平均完成步数与 Schema 校验报错率
     - `tools/list` 预估 Token 开销

---

## 7. 治理支柱五：MCP 协议前瞻升级与产品侧治理界面

### 7.1 Tools / Resource Templates / Workflow Prompts 三位一体分工

- **Dynamic Resource Templates（`resources/templates/list`）**：适合“按 URI 直接挂载上下文、零副作用”的数据对象：
  - `curated://movies/{movieId}`
  - `curated://actors/{name}`
  - `curated://views/{viewId}`
  - `curated://subtitles/{movieId}`
  - `curated://recommendations/today`
  - `curated://health/summary`
  - `curated://changes/{batchId}`
- **Workflow Prompts（6 个复合工作流模板）**：把 Curated 最佳实践固化为宿主一键可调的 Prompt：
  1. `pick_movie_tonight`（升级版：结合首页推荐 + `resume_candidates` + 空闲时长 + 生成深链/拉起播放）
  2. `organize_movies_by_facets`（先查 `library_facets` → `search` → `dryRun` 批改 → `changes_get` 复核）
  3. `import_and_wishlist_triage`（批量番号查重 → 区分已有/新分片/未收录 → 入愿望单）
  4. `subtitle_deep_tagging`（检索台词证据 → 提炼剧情摘要与标签 → `dryRun` 写入）
  5. `weekly_health_review`（巡检健康摘要 + 刮削批次 + 失联候选 → 产出修复提案）
  6. `visual_frame_and_cover_curation`（看萃取帧图片 → 自动打标 → 为 FC2 挑帧合成用户封面）

### 7.2 协议特性满血升级

- **Structured Output**：全面适配 `2025-06-18` 的 `outputSchema` 与 `structuredContent`，保留精简 `content[].text` 兼容旧宿主。
- **精细化 Tool Annotations**：准确设置 `readOnlyHint`、`idempotentHint`、`destructiveHint`、`openWorldHint`（如外网刮削设 `openWorldHint: true`）。
- **Streamable HTTP SSE 与 `notifications/progress`**：开放 `GET /api/mcp` 事件流，支持异步任务进度推送与 `notifications/tools/list_changed`。
- **轻量 `stdio` 桥接**：新增 `curated -mode mcp` 子命令，转发本机 Streamable HTTP（或直连受限通道），零成本兼容仅支持 `stdio` 的桌面/CLI 宿主。

### 7.3 产品侧治理界面升级（`SettingsMCPSection.vue`）

将当前单一开关卡片升级为清晰的 **MCP 治理工作台**（保持 Curated 现有极简设计风格）：
- **Client 凭证列表**：名称、允许的 Capability Packs 标签、最高 Tier 徽章、最后活跃时间、轮换/吊销。
- **实时能力面统计**：当前配置暴露的活跃工具数、预估 `tools/list` Token 占比、Beta 门控状态。
- **变更与提案中心**：复用现有快照 Diff 与热回滚 UI，新增「待审批 Tier 3 提案」页签（演员合并、刮削撤销、失联重连）。
- **按 Client 审计筛选**：复用现有 AI 审计记录，支持按 Client、Pack、Tier、错误码下钻。

---

## 8. 分阶段实施路线图（M1 ～ M4）

| 阶段 | 核心目标 | 关键交付项 | 退出标准 |
| --- | --- | --- | --- |
| **M1 · 治理底座与地基修复** | 趁早期一次立规矩、清债务（Breaking-clean v2） | 1. 落地 Typed Tool Framework（泛型自动 Schema）<br>2. 统一 `<domain>_<verb>` 命名、废弃 `mcp_` 前缀、退役平行 `save_*`/`update_*` 双轨、淘汰 `AI_CHAT_FAILED`、接入可恢复错误 `hint`<br>3. 建立 7 大 Pack 框架与 **Beta 动态门控**（消灭 8 个死工具）<br>4. 修复 `views_*` 契约漂移、增强 `movies_search`/`movies_get` + `movies_batch_get`、修复漫画/写真 `metadata`/`originalTitle`/`isFavorite` 回读并补基础写字段<br>5. 交付 **`library_facets`/`tags_list`**、**`movies_batch_set_topics(dryRun)`**、**`changes_list`/`changes_get`**<br>6. CI 上线 `TestMCPContractConsistency` / `TestMCPRoundTripSymmetry` / `TestMCPDryRunNoMutation` | 零契约漂移、零读写不对称、零死工具；大库分面查询与批写+自省闭环通过测试 |
| **M2 · 多 Client 授权与高频闭环** | 权限体系升级 + 日常高频业务全打通 | 1. 多 Client Scoped Token + 4+1 Tier 权限矩阵 + 审计 `client_id`<br>2. 交付 `discovery.wishlist`（愿望单查重/增改/回填、首页推荐与反馈、导入番号预检）<br>3. 交付轻动作：`playback_launch`、`app_deep_link`、`watch_time_daily`、`movies_mark_played`<br>4. 上线 7 个动态 Resource Templates 与 6 个复合 Prompts<br>5. 升级 `SettingsMCPSection.vue` 治理界面 | 不同宿主可按独立 Token 与 Pack 接入；“推荐 → 选片 → 播放/入愿望单”全闭环 |
| **M3 · 文本/视觉与深度治理杀手锏** | 释放多模态与 Curated 独有资产价值 | 1. 交付 `media.subtitles`（音轨、读取、单片/跨片 `subtitles_search`、作业管理）<br>2. 交付 `media.visual`（受控缩放多模态读图、萃取帧洞察/打标、用户封面预览与设置、抽帧/剪辑）<br>3. 交付 `ops.control` 治理能力：健康摘要/扫描、刮削批次复核、失联文件恢复、字段出处保护、演员合并提案（Tier 3 提案流） | 视觉模型可看图打标/识别漫画/选 FC2 封面；台词可按时间点检索；高风险治理可审批 |
| **M4 · 协议满血与评测生态** | 行业标杆级 MCP 服务端 | 1. 全面启用 `outputSchema` + `structuredContent`（2025-06-18）与精细化 Tool Annotations<br>2. 开放 Streamable HTTP `GET` SSE（`notifications/progress` 与 `list_changed`）+ 扫描/刮削/AI 整理异步任务编排<br>3. 新增 `curated -mode mcp` 轻量 `stdio` 桥接<br>4. 沉淀 15–20 个合成库黄金评测集接入回归 | 覆盖主流 HTTP / stdio 宿主；异步任务实时进度与工具指标持续可观测 |

---

## 9. 进入实施前需拍板的 4 个关键决策

1. **命名策略**：是否直接一步到位切换到无 `mcp_` 前缀的 `<domain>_<verb>`（不背 v1 兼容别名包袱）？
2. **多 Client 授权时机**：M1 先用单 Token + Pack 开关快速上线骨架、M2 再拆多 Client Scoped Token，还是直接一步到位做多 Client？
3. **Tier 3 高影响治理交互**：演员合并、刮削批次撤销、失联文件重连、批量解锁字段保护，默认走“**提案进 Curated UI 人工审批**”，还是允许“显式开启高权限开关后直接执行”？
4. **M1 之后的业务扩展第一优先**：优先切 `discovery.wishlist`（愿望单+首页推荐+播放闭环）、`media.subtitles`（字幕台词检索），还是 `media.visual`（多模态看图+萃取帧/用户封面）？

---

## 10. 关联源码索引

- MCP 协议服务：[`backend/internal/mcp/server.go`](../../backend/internal/mcp/server.go)
- 工具网关、注册表与 Schema：[`backend/internal/agent/core/types.go`](../../backend/internal/agent/core/types.go)、[`registry.go`](../../backend/internal/agent/core/registry.go)、[`schema.go`](../../backend/internal/agent/core/schema.go)、[`gateway.go`](../../backend/internal/agent/core/gateway.go)、[`permission.go`](../../backend/internal/agent/core/permission.go)
- 工具实现：[`backend/internal/agent/tools/`](../../backend/internal/agent/tools/)（`query.go`、`movie.go`、`actor.go`、`insight.go`、`entity_resolution.go`、`rest.go`、`book.go`、`catalog.go`、`curation.go`、`write.go`、`mcp_write.go`）
- 配置与设置：[`backend/internal/config/mcp.go`](../../backend/internal/config/mcp.go)、[`backend/internal/app/mcp_settings.go`](../../backend/internal/app/mcp_settings.go)、[`backend/internal/app/mcp_snapshots.go`](../../backend/internal/app/mcp_snapshots.go)
- 领域契约与路由面：[`backend/internal/contracts/contracts.go`](../../backend/internal/contracts/contracts.go)、[`comic_contracts.go`](../../backend/internal/contracts/comic_contracts.go)、[`photo_contracts.go`](../../backend/internal/contracts/photo_contracts.go)、[`backend/internal/server/server.go`](../../backend/internal/server/server.go)

---

## 11. 2026-12-21 实施进度记录（Curated MCP v2 首轮落地）

按用户拍板的决策（一步到位 `<domain>_<verb>` 命名、多 Client Scoped Token 归入 M2、Tier 2 高权限能力需显式开关 `actionsEnabled`），本轮已完成以下实现与自动化守门测试：

- **Core 治理与泛型框架**：`backend/internal/agent/core/types.go`、`registry.go`、`permission.go`、`gateway.go`、`typed.go` 新增 7 个 Pack 常量、Execution Tiers、`PermissionAction`、`MCP_*` 可恢复错误码与 `Hint`/`Retryable`、`ToolAnnotations`、`ImageContent`、`Available()` 门控与泛型 `RegisterTyped[In]`。
- **配置与协议层**：`config/mcp.go`、`contracts/mcp.go`、`app/mcp_settings.go`、`mcp/server.go` 新增 `actionsEnabled`（默认 `false`）、`enabledPacks`/`availablePacks`（`core.catalog` 常驻），实现运行态 Beta 动态门控（消灭 8 个死工具）、`image` content block 输出、`2025-06-18` `structuredContent`、7 个动态 `resources/templates/list` URI 与 6 个工作流 Prompts。
- **存储与能力层**：`storage/library_repository.go` 补齐 `sort`/`maxUserRating`/`excludeTags` 与 `unplayed/playing/played` 兼容映射；新增 `storage/mcp_facets.go`（`GetLibraryFacets`、`GetRelatedMovies`、`GetActorCollaborations`）；扩展 `storage/metadata_gaps.go` 与事务快照引擎（支持书库 `favorite`/`rating`/`tags`、萃取帧标签、愿望单与推荐反馈回滚，兼容旧书库快照）；新增 `app/mcp_capabilities.go`（`*App` 编译期直实现 `tools.MCPExtendedCapabilities`）。
- **工具体系与 Bug 修复**：全部 MCP 工具切换为无 `mcp_` 前缀的 `<domain>_<verb>` 命名，修复 `views_create`/`views_update` 与 `SavedViewFiltersV1` 契约漂移、`comics_get`/`photos_get` 丢失 `metadata`/`originalTitle`/`isFavorite`、`movies_search` 忽略 `unplayed`、`movies_batch_set_topics` 缺批量与 `dryRun`、`subtitles_read`/`subtitles_search` 在 `minimal` 隐私模式下拦截台词正文。
- **前端与三语同步**：`SettingsMCPSection.vue` 新增 Tier 2 高权限开关、7 个 Capability Packs 开关区与 Pack/Tier 徽章，同步 `src/services/contracts/mcp-service.ts`、`mock-mcp-service.ts`、`src/lib/ai-tool-labels.ts` 及 `zh-CN`/`en`/`ja` 语言包。
- **契约守门测试**：新增 `backend/internal/app/mcp_v2_contract_test.go`（`TestMCPContractConsistency`、`TestMCPRoundTripSymmetry`、`TestMCPv2CapabilitiesEndToEnd`）。
- **后续阶段保留项**：多 Client Scoped Token（M2）、Tier 3 审批提案队列（演员合并/刮削撤销/失联重连/字段解锁）、Streamable HTTP `GET` SSE 进度流与 `curated -mode mcp` `stdio` 桥接（M4）。

## 12. REQ-0092 · 将选中的萃取帧复制给外部 Agent

2026-12-28 · 需求与实施计划 · 首版范围为萃取帧。进度以[需求台账](../prd/requirements.csv)为准。以下接口、工具和交互均待开发。

### 12.1 要解决的问题

用户在 Curated 挑图，在另一个窗口与外部 Agent 讨论。一次复制 20 个 UUID 需要 739 个字符，后续说「第 5 张」时双方还要核对次序。若 Agent 每次都读页面当前的勾选，用户在等待期间换一组图就可能改错对象。

**目标**是让用户只粘贴一次简短引用，此后双方能用同一组固定编号讨论图片。组号确定成员与顺序，标签和图片可用状态按读取时的实际情况展示。

| 步骤 | 用户看到或说的话 | 系统应保证的结果 |
| --- | --- | --- |
| 选图 | 按 Shift 连选 6 张，点击「复制给 Agent」 | 剪贴板只有一行「Curated 萃取帧组 FR-K7M4-P2Q8（共 6 张）」。不发送消息或图片，保留选中状态。 |
| 看图 | 「请按编号给这组图建议标签，先别修改。」 | Agent 解析组号，按需看图并按固定序号作答。用户可点「查看这组」核对 01 至 06 的缩略图。 |
| 继续讨论 | 用户已切到另一组图，又说「只给上一组的第 2、5 张追加建议标签。」 | 指代明确时，仅对原组第 2、5 张执行追加，保留旧标签。若多组均可能匹配，先确认组号。 |
| 对比 | 用户另复制 B 组，「把这两组的第 3 张放在一起比较。」 | A、B 独立解析。答复同时标明组号与序号，不共享一个「最近选区」。 |

当前已具备「复制所选萃取帧 ID」和按单个 `frameId` 读图、写标签的 MCP 工具。首版复用这些能力，保留原始 ID 入口与现有 UUID。范围不含自动向聊天客户端发消息、持续同步选区、永久相册、批量改标签新接口、跨资料库分享或影片、漫画、写真、演员引用。短码缩短用户粘贴的内容，工具返回仍会包含完整 ID。

### 12.2 产品行为

1. **入口与顺序。** 在萃取帧底部批量工具栏和窄屏「更多」里，让「复制给 Agent」与「复制所选萃取帧 ID」并存。复用时间线、演员、影片视图的选择规则与完整 ID 复制顺序，支持 1–20 张。按图库展示顺序去重，演员视图限定选中分组，同一帧只占一个序号。反向 Shift 连选与正向结果一致。未选、导出中、删除中、创建中禁用新动作。
2. **明确范围。** 点击时固定有序列表。若当前筛选隐藏了部分已选帧，先显示「共选中 6 张，其中 2 张当前不可见」，提供「包含全部 6 张」与「取消」，隐藏项排在可见项之后。取消不创建。请求期间更改选择不影响已提交列表。创建前若有帧已被删除，整组创建失败，提示刷新选择，禁止静默缩减。
3. **复制反馈。** 仅在剪贴板写入成功后提示「已复制 6 张萃取帧的引用 · 有效期 24 小时」，附「查看这组」。创建成功但浏览器拒写时，展示可选中文本和「再次复制」，复用相同组号与原到期时间。网络失败不显示成功，不自动重发或覆盖剪贴板。原始 ID 仍可手动复制。
4. **找回与核对。** 提示消失后，可从萃取帧页「最近的帧组」重新打开本设备在当前 Server 上创建且尚有效的组。按创建时间倒序列出组号、张数、到期时间。详情按原编号展示缩略图，可再次复制同一引用。缺失项显示「第 03 张已删除」并保留位置。换页、改排序、退出批量管理、刷新及服务重启不改变有效组。重复复制已有组不延长有效期。
5. **有效期与撤销。** 从 Server 创建成功起计 24 小时，按用户本地时间显示到期时刻。创建者可在详情中撤销引用，确认时说明不会删除原图、撤销已写入的标签或收回 Agent 已读取的数据。到期或撤销后禁止再次解析，不能将旧码重新分配给别的组。
6. **可用性。** 需要同一 Curated Server 上的 MCP 和「视觉与萃取帧」能力包。仅关闭 MCP 写入仍可建组、解析和读图。Mock、旧 Server、未启用 MCP 或能力包关闭时保留完整 ID 操作，说明短引用不可用的原因。演示库的本地 ID 无法交给真实 Server 解析。不为此自动打开任何权限。

### 12.3 拟定接口与数据约束

以下为首版技术设计，字段在实现时随契约测试一起定稿。示例均为虚构数据。

| 调用方 | 拟定接口 | 输入与结果 |
| --- | --- | --- |
| Curated 页面 | `POST /api/curated-frame-selections` | 传有序 `frameIds`。验证所属资料库、帧存在且无重复，返回 `code`、`count`、`createdAt`、`expiresAt` 与仅创建端持有的撤销凭据。 |
| Curated 页面 | `GET /api/curated-frame-selections/{code}` | 返回固定编号及当前可用状态。按已有缩略图接口加载图片，不在组详情内返回图片字节。 |
| 创建端 | `DELETE /api/curated-frame-selections/{code}` | 校验创建端凭据，幂等撤销。短码本身不能用于撤销。 |
| 外部 Agent | `frames_resolve_selection` | `media.visual` 下的只读工具，输入 `code`。按组号精确解析，返回与页面一致的编号、状态和可用帧 ID，无撤销凭据。 |

示例解析结果（原组有 3 张，第 2 张之后被删除）

```json
{
  "code": "FR-K7M4-P2Q8",
  "count": 3,
  "expiresAt": "2026-12-29T08:00:00Z",
  "items": [
    { "index": 1, "frameId": "example-frame-a", "status": "available" },
    { "index": 2, "frameId": null, "status": "missing" },
    { "index": 3, "frameId": "example-frame-c", "status": "available" }
  ]
}
```

- **持久化。** SQLite 用组表和成员表保存短码、创建与过期时间、撤销校验信息、固定序号和帧 ID。组内序号从 1 开始，唯一约束覆盖短码、组内序号和组内帧 ID。创建在单个事务完成。成员到 `curated_frames.id` 的引用用可空外键和 `ON DELETE SET NULL`，删除帧时保留编号，即使同 ID 重建也不自动补位。建组不读写图片 BLOB，不写 MCP 变更快照。
- **生命周期。** 服务端随机生成 `FR-XXXX-XXXX` 形式的短码，采用易辨认字符，唯一冲突时重试。读取时以服务器时钟判定，达到到期时刻立即失效。后台清理过期或撤销组的成员和凭据，仅保留阻止旧码复用所需的最小记录。按现有资料库范围隔离，限制建组频率，避免无限创建。
- **边界。** 短码用于定位，调用仍需通过现有 HTTP 或 MCP 访问控制。MCP 不提供列举选区、读取实时勾选、创建或撤销工具。创建端只在当前 Server 对应的本机存储中保留近期引用与到期信息，撤销凭据独立保管，不进剪贴板、URL、日志或 MCP。清除本机记录后无法从近期列表找回，服务端仍按期失效。不要承诺只限某个聊天窗口使用，其他有权访问同一库并拿到短码的客户端也可解析。
- **Agent 指引。** 在工具描述中说明识别 `FR-` 引用、按 `index` 而非数组位置作答、缺失项不可替换。读图复用 `frames_get_image`。用户明确要求写入时，建议先复核组号和指定序号，再用 `frames_update_tags` 逐张处理。追加使用 `addTags`，遵守现有写入许可、速率限制、快照及回滚规则。部分失败按编号报告，禁止扩大范围或自动替换。工具说明可以引导外部 Agent，无法强制控制其对话行为。引用到期不会使已取得的 UUID 本身失效。
- **异常。** 格式错误、无此组、已失效、关闭能力包和权限不足均提供明确、可恢复的反馈。无效或过期时请求用户重新复制，绝不猜测相似码、改查最新组或回退到全库搜索。所有帧都已删除时仍返回原编号和缺失状态，直至整组失效。

### 12.4 实施顺序与交付物

| 阶段 | 主要工作与代码位置 | 完成条件 |
| --- | --- | --- |
| 1 · 冻结契约与存储 | 在 `backend/internal/contracts` 定义创建、解析及错误语义。`backend/internal/storage/migrations` 使用实施时下一个可用编号。新增存储方法和可控时钟测试，检查现有删除路径、清理和重启。 | 新旧库均能迁移。事务失败无半组，时间边界、并发碰撞、删除留位、过期清理和不可复用均有测试。 |
| 2 · 接通页面与 MCP | 在 `backend/internal/app` 共用组解析逻辑，`internal/server` 注册 HTTP 路由与访问校验。在 `internal/agent/tools/mcp_v2.go` 注册只读工具，更新工具标签、能力包清单、契约与 `tools/list` 测试。 | HTTP 与 MCP 对同组返回相同序号和状态。权限关闭时不可绕过。只读模式可查看，不能改标签。 |
| 3 · 批量入口与预览 | 将 `CuratedFramesLibrary.vue` 内完整 ID 复制的排序逻辑提取为纯函数，两入口共用。接入 `CuratedFramesBatchActionBar.vue`、`CuratedFramesView.vue`、`src/api` 与服务层。实现最近分组、编号缩略图、撤销、剪贴板降级，中英日同步。 | 桌面、窄屏、键盘均可操作。切换选区和刷新后旧组可核对，拒写时手动复制同一码，旧版完整 ID 复制和导出、删除无回归。 |
| 4 · 联调与交付 | 以合成帧运行跨客户端验证。同步 `API.md`、`API.zh-CN.md`、`docs/guide.md`、`README.md`、`CLAUDE.md`、`.cursor/rules/project-facts.mdc`、实现对照表及 UI 规范。按需更新快速参考、消息台账。 | 记录测试证据、未覆盖环境与兼容情况，更新 REQ-0092 状态并重建看板。测试通过与正式发布分开记录。 |

阶段 1 确认数据与错误契约后，阶段 2 与 3 可分别用合成数据开发，在阶段 4 合并验收。各阶段按独立行为提交，产品正式文档随实现更新。回退客户端时继续使用完整 ID；停用新工具时停止解析，保留原帧数据和有效期清理。

### 12.5 验收矩阵

| 编号 | 操作 | 预期结果 |
| --- | --- | --- |
| A1 | 时间线、演员、影片视图分别选 1、6、20 张，含反向 Shift、跨虚拟行与多演员重复帧。尝试提交 0、21 张、重复 ID 或不存在的帧。 | 合法组的预览、完整 ID 与 MCP 顺序一致。剪贴板只有组号说明和张数，无 UUID、路径或图片。非法请求整组拒绝。 |
| A2 | 选 6 张后筛选隐藏 2 张，分别取消和确认。模拟慢请求、双击及剪贴板拒写。 | 取消无创建。确认按原 6 张建组，重复点击无重复请求。拒写不误报成功，重试不另建组。 |
| A3 | 复制 A、B 两组，两个窗口分别解析。退出批量、改排序、刷新、重启服务，删除 A 组第 1 张并尝试同 ID 重建。 | A 的第 1 位始终标为缺失，第 2 位仍是原图。B 独立可用，同一对话也能明确比较两组。 |
| A4 | 用可控时钟分别测试到期前一秒、到期时刻、重启后清理，模拟短码碰撞和提前撤销。 | 过期、撤销或无效码不再返回成员。撤销不删除帧，未持创建端凭据不可撤销，旧码不被复用。 |
| A5 | 在同库 MCP 客户端先只读看图，再开启写入，仅向第 2、5 张追加标签，检查差异并回滚。 | 首轮无写入。仅指定帧发生变化，原标签保留，可经现有快照恢复。对缺失编号和部分写入失败明确报告。 |
| A6 | 检查 Mock、旧 Server、MCP 关闭、视觉包关闭、只读模式、不同 Server 及移动端。 | 不泄露跨库数据，不自动提权，完整 ID 入口可用。用户能看到不可用原因，窄屏操作不被遮挡。 |

**计划验证命令**（功能实现后执行）

- 在 `backend/` 运行 `go test ./internal/storage ./internal/app ./internal/server ./internal/agent/tools ./internal/mcp`，交付前运行 `go test ./...`。
- 根目录运行 `pnpm typecheck`、`pnpm lint`、`pnpm test`、`pnpm test:e2e`、`VITE_USE_WEB_API=true pnpm build`。将 A1–A4 的页面场景纳入 Playwright，A4–A6 补 Go 契约和权限测试。
- 用隔离测试库及真实外部 MCP 客户端做一次 A3、A5 的多轮对话验收，记录组号、编号与实际变更是否匹配。只保留脱敏结论，避免将真实媒体或会话写入 Git。
