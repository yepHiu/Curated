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

## 12. 2026-12-28 讨论稿 · 在外部 Agent 对话中引用一组萃取帧

**状态为建议，尚未实现。** 当前「复制所选萃取帧 ID」输出完整 ID，MCP 的 `frames_get_image` 与 `frames_update_tags` 按单个 `frameId` 读图、改标签。现有写入快照记录的是变更历史，无法表示尚未修改的选区。

### 用户体验

用户在批量管理中选好图片，点击「复制给 Agent」。剪贴板得到一行可直接粘贴的文字，例如「Curated 萃取帧组 FR-K7M4-P2Q8（共 6 张）」。复制只创建引用，不向外部发送图片。保留「复制所选萃取帧 ID」供旧版客户端和需要原始 ID 的用户使用。

第一次提问可以是「请看这组图，按编号建议标签，先不修改」。下一轮可说「只给第 2、5 张追加你建议的标签」。复制成功时提供「查看这组」入口，按复制时的顺序展示带编号的缩略图。切换筛选、改变排序、清空选择或另开窗口均不改变旧组的成员和编号。若对话中有多组且指代不明确，Agent 应先确认组号。

### 最小实现与边界

- 由 Curated Server 在用户主动复制时保存有序、去重的帧 ID 列表。沿用现有选择范围和 20 张上限，不保存图片副本。若有暂时被筛选隐藏的已选帧，复制前明确提示数量。每组生成随机短码并校验唯一性，避免直接截断 UUID。建议首版保留 24 小时，界面提示到期时间，过期或撤销后旧码不可指向新组。
- 建议在视觉与萃取帧能力包中提供只读工具 `frames_resolve_selection`，按组号返回固定序号、帧 ID 和可用状态。工具说明明确如何处理粘贴的帧组引用。Agent 通过现有单帧工具按需读取图片、追加标签。短码只定位成员，访问仍受同一 Server、资料库范围、能力包和 MCP 读写权限约束。写入沿用快照保护。
- 只有明确复制的分组可供解析，不暴露实时勾选状态。解析失败时提示重新复制，不回退到最近一组。某张帧被删除时保留原序号并标为缺失，不自动替换。复制或解析不会自动触发写入。仅支持现有完整 ID 的环境继续使用原入口。

### 验收场景

先复制 A 组，再复制 B 组，在两个对话中分别引用。改变页面排序并删除 A 组第 1 张，确认 A 组第 2 张仍是原图，B 组不受影响。校验无效码、过期码、关闭能力包和只读模式下的反馈。对话中只展示短引用，首版解析结果仍包含完整 ID，不承诺消除模型工具调用中的 ID 开销。
