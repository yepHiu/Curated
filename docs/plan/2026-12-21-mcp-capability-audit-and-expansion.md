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

## 12. REQ-0092 · 把选中的资源复制给外部 Agent

2026-12-28 · 专项分支 `codex/req-0092-agent-selections` 已实现，待产品验收。状态以[需求台账](../prd/requirements.csv)为准。本节取代原先仅覆盖萃取帧的范围。**影片、萃取帧、漫画、写真、演员和愿望单条目同批交付**，共用一个「复制给 Agent」操作、一套编号规则和一个 MCP 解析工具。各类入口及权限测试全部通过才能验收。

### 12.1 用户任务与成功标准

用户在 Curated 中挑选具体对象，在另一窗口用自然语言告诉外部 Agent 要讨论或修改哪些对象。一次复制 20 个萃取帧 UUID 需要 739 个字符。演员名称可能有别名，书名可能重复，同一番号也可能同时出现在愿望单和影片库。用户应当能选择一次，粘贴一行，随后用固定的组号与编号持续讨论，不必手打 ID、复述筛选条件或一直保持页面选中。

| 用户操作或对话 | 预期行为 |
| --- | --- |
| 选 6 张萃取帧，点击「复制给 Agent」 | 剪贴板为「Curated 萃取帧组 FR-K7M4-P2Q8（共 6 张）」。选区保留，不向外部服务发送消息或媒体。 |
| 「请逐张建议标签，先不要改。」 | Agent 解析组号，按需看图，按固定编号回复。用户点「查看这组」核对 01–06。 |
| 换了选区后说「只给原组第 2、5 张追加建议标签。」 | 仅处理原组第 2、5 张，保留已有标签。删除第 1 张也不会让后面的编号前移。 |
| 同时粘贴演员组与影片组，「找出影片组里有演员组第 2 位出演的作品。」 | 独立解析两组，按资料库记录核对，回答使用影片组的原编号。不得把演员组的第 2 位当作影片组的第 2 部。 |
| 「比较漫画组第 1 本与写真组第 3 本的标签。」 | 用两组各自的书目 ID 读取资料。多个组都符合「第 3 个」时先问清组号。 |

**分组规则**。每个引用只包含一种资源，单个对象也可建组。一次对话可引用任意多个同类或不同类型的组。引用固定对象和顺序，标题、标签、状态等仍取读取时的当前值。Agent 只能通过明确的组号解析引用，用户可以在不同聊天窗口使用同一个组号。

### 12.2 首版范围与操作边界

下表列出首版前缀、上限、入口与 MCP 能力。单组上限沿用现有批量选择规模，演员和愿望单为新增选择场景。

| 资源与代码 | 可选择的位置和单位 | 固定身份与核对信息 | 既有 MCP 能力与限制 |
| --- | --- | --- | --- |
| 影片 `MV` · 1–100 部 | 影片、FC2、收藏、观看历史按作品选择。多分片计一部，历史按首个可见位置去重。回收站影片支持引用并标示回收状态。 | `movieId`，展示海报、番号和片名。FC2 沿用影片身份。 | `movies_get`、`movies_batch_get`、`movies_update`。回收中的影片只保留编号和不可操作状态，恢复前不提供操作目标，保留原复制番号入口。 |
| 萃取帧 `FR` · 1–20 张 | 按截取时间、演员或影片选图。演员视图限同一组，重复出现的同一帧只占一个编号。 | `frameId`，显示缩略图、番号和时间点。 | `frames_get_image`、`frames_update_tags`。保留完整 ID 复制，解析时不下载图片。 |
| 漫画 `CM` · 1–100 本 | 漫画库与漫画详情，按整本引用。 | `comicId`，展示封面、标题和作者。 | `comics_get`、`comics_update`、`comics_set_comment`。依赖漫画库开启。 |
| 写真 `PH` · 1–100 本 | 写真库与写真详情，按整本写真集引用。 | `photoId`，展示封面、标题和模特。 | `photos_get`、`photos_update`、`photos_set_comment`。依赖写真库开启。写真集不转换成同名演员或单张萃取帧。 |
| 演员 `AC` · 1–100 位 | 演员页网格和紧凑布局新增批量选择，演员详情提供单人入口。 | 以 `actors.id` 固定身份，展示头像和当前规范名。新增稳定 `actorId` 字段，跨层按字符串传递。 | `actors_get`、`actors_update` 支持 ID 定位并校验姓名一致性。支持现有个人标签和链接操作，不新增演员合并能力。 |
| 愿望单 `WL` · 1–100 项 | 愿望单列表新增批量选择，详情支持单项。 | `itemId`，展示封面、番号、完成或入库状态。 | `wishlist_search`、`wishlist_update`。解析时按条目 ID 精确读取简要信息，不能靠模糊查询替代。条目入库后仍指向愿望单记录。 |

**明确边界**。影片分片、观看记录、漫画单页、写真单页和模特文本不另建资源类型。「第 3 本」指第 3 个书目，页码要单独说明。现有书目详情的页面信息不代表 MCP 已具备读取每页图像的能力。此次不新增媒体导出、自动发消息、永久相册、跨库分享、整组自动执行或批量写入工具。短码减少用户输入，工具结果仍需传递真实标识。

### 12.3 统一交互

1. **找到入口。** 各列表底部批量工具栏、窄屏「更多」及对应单项菜单或详情均提供「复制给 Agent」。选中一项与多项走同一流程。复用现有批量栏、卡片选中态与键盘操作。演员、愿望单补齐进入、退出、单击切换、Shift 连选、全选当前结果和清空选择。选择模式点卡片不跳转。已有复制番号、复制帧 ID、导出、收藏、删除均保持可用。
2. **固定范围。** 用户点击时按当前筛选和排序后的展示顺序冻结列表，按稳定身份去重。反向 Shift 与正向顺序一致，虚拟滚动不丢项。演员连续加载只选已加载范围，后续追加不自动选中。愿望单保留手动跨页选择，按页面顺序及页内位置编号，Shift 和全选限当前页。切换查询时清空这两个新增列表的选择与起点。未选、提交中或原批量操作繁忙时禁用。超过上限时显示数量并让用户缩减，禁止静默截断或拆组。
3. **确认例外。** 隐藏项仍被选中时，先提示「共选中 6 项，其中 2 项当前不可见」，提供「包含全部 6 项」和「取消」。其他页按已记录页序，因筛选隐藏的项排在当前可见项之后。请求期间切换页面或选区不得改变已提交内容。创建前成员已不存在或无法确认身份时整组拒绝，提示刷新重选。
4. **复制与降级。** 使用本地化资源名、固定组号和数量拼成单行，如「Curated 影片组 MV-K7M4-P2Q8（共 8 部）」。不附路径、完整 ID、标题、图片、凭据或私有链接。仅剪贴板写入成功才提示「已复制 8 部影片的引用 · 有效期 24 小时」，提供「查看这组」。网络请求后浏览器可能拒绝写入，需显示可选中文本与「再次复制」，复用原码。请求超时可用同一请求标识重试，禁止重复建组。
5. **核对与找回。** 从「设置 → AI → MCP 服务（外部 Agent）」打开「最近的引用」面板，复制成功后也可通过「查看这组」直接核对详情，按当前 Server、资料库与本设备隔离，显示类型、短码、数量、到期时间。可按类型筛选、重开、再次复制、撤销。详情按固定序号显示缩略图或占位、标题和必要识别信息。图库用「张」，影片用「部」，书库用「本」，演员用「位」，愿望单用「项」。成员删除后原位显示缺失，绝不重新编号。重排、刷新、服务重启、另开窗口均不改变原组。
6. **到期与撤销。** 从 Server 创建成功起 24 小时有效，界面显示本地到期时间。再次复制同一组不续期，主动建新组得到新码。创建端确认撤销后停止解析，明确提示不会删除资源、回滚修改或收回外部 Agent 已读取的内容。Mock、旧 Server、MCP 或对应能力关闭时说明原因，保留原操作，不自动打开权限。

### 12.4 统一接口与权限设计

下列契约已在专项分支实现。六种类型共用创建、预览、撤销及解析流程。各类型分别定义身份查询、数量限制、能力检查、可展示信息与后续工具参数。代码前缀只帮助识别，服务端记录决定真实类型。示例均为虚构数据。

| 调用方 | 接口 | 输入与结果 |
| --- | --- | --- |
| Curated 页面 | `GET /api/agent-selections` | 返回作用域 `scope`、开关 `enabled` 与可用类型 `kinds`。不枚举组。 |
| Curated 页面 | `POST /api/agent-selections` | 客户端分别生成 `requestId` 和 `revokeKey`，随 `kind` 和有序字符串数组 `ids` 提交。只接受 `movie / frame / comic / photo / actor / wishlist` 中一种。成功返回 `code`、`kind`、`count`、`createdAt` 与 `expiresAt`。服务器只保存撤销凭据的摘要。相同请求标识和相同内容幂等，内容变化拒绝复用。 |
| Curated 页面 | `GET /api/agent-selections/{code}` | 返回固定编号和当前状态。预览资料、头像与缩略图复用现有同权限资源接口，按需加载。 |
| 创建端 | `DELETE /api/agent-selections/{code}` | 用 `X-Selection-Revoke` 请求头校验独立的撤销凭据，幂等撤销。只持有短码不能撤销。 |
| 外部 Agent | `selections_resolve` | 只读。按 `code` 精确解析，支持可选 `offset`、`limit`。返回类型、总数、有效期和有序成员。默认每页 20 项，上限 50，`nextOffset` 为空时结束。分页不改变全局编号。 |

示例解析结果（第 2 部影片已删除）

```json
{
  "code": "MV-K7M4-P2Q8",
  "kind": "movie",
  "count": 3,
  "expiresAt": "2026-12-29T08:00:00Z",
  "items": [
    { "index": 1, "status": "available", "target": { "movieId": "example-movie-a" } },
    { "index": 2, "status": "missing", "target": null },
    { "index": 3, "status": "available", "target": { "movieId": "example-movie-c" } }
  ],
  "nextOffset": null
}
```

- **返回类型。** `index` 从 1 起，`count` 包含缺失位。`target` 使用与组类型匹配的唯一字段 `movieId / frameId / comicId / photoId / actorId / itemId`。仅 `available` 项返回目标。`missing`、`trashed`、`merged` 等不可操作项保留序号，不泄露替代对象。愿望单按现有输出策略提供最小摘要。解析不夹带图片、整份元数据、文件路径、私有链接或撤销凭据。
- **统一入口逐类校验。** 解析工具注册为 `core.catalog` 只读工具，每次建组、预览及 MCP 解析都重新校验同库访问、MCP 启用状态和对应能力。影片、演员要求 `core.catalog`，萃取帧要求 `media.visual`，漫画与写真要求 `books.library` 且对应库分别启用，愿望单要求 `discovery.wishlist`。工具可见不代表所有类型都可读。权限被收回后整组拒绝，不返回成员、数量或缓存预览。读取失败不改查其他类型、其他 Server 或最近一组。
- **写入独立授权。** 关闭 MCP 写入时仍可经页面创建引用、解析并按权限读取。创建和解析不改变媒体或产生 MCP 写入快照。后续业务写入复用原工具、对应能力包、写入开关、限速、快照和回滚。影片与演员个人数据写入还要求 `core.curation`。不提供通用组写入接口。不同资源组的修改不承诺跨工具原子性，按组号与编号逐项报告结果。
- **Agent 指引。** 工具描述说明如何从粘贴文字提取短码，先解析再使用返回的类型化目标，按全局编号而非本页下标回答。写入前复核指定组与编号，指代有歧义先询问，缺失则跳过并说明。无效、过期、撤销时提示重新复制，不猜码、不按标题补位。工具描述能引导外部 Agent，不能强制其对话行为。短码不授予额外权限。拥有同库访问权限和短码的其他客户端也可解析。到期不能使已经取走的 ID 失效。

### 12.5 服务端存储与对象生命周期

- **组与成员。** 迁移 `0082_agent_selections.sql` 新增组表、成员表和库作用域。便携导出时移除临时组并重置作用域。组存类型、随机短码、创建和到期时间、请求去重信息及撤销校验信息。成员主键为组与序号，按类型使用可空外键指向 `movies`、`curated_frames`、`comic_books`、`photo_books`、`actors`、`wishlist_items`。创建事务内验证同类型、同库、无空项、无重复、未超限、身份均存在。按输入顺序持久化，不采用数据库查询返回顺序。成员不存媒体副本。
- **删除与合并。** 外键删除置空并保留原位，防止同 ID 重建、同名对象或同番号资源占用旧编号。影片进回收站期间标为 `trashed`，原记录恢复后才可用。演员源记录合并前在同一事务标记旧引用为 `merged`，确保删除源记录后仍能区分。规范名变化但 ID 未变时展示新名。给演员列表和详情 DTO 增加稳定 ID，`actors_get`、`actors_update` 兼容原姓名参数，支持按 ID 精确定位。同时传入二者必须指向同一人，写入事务内复核，禁止用旧别名自动改合并目标。
- **短码与期限。** 服务端使用易辨认的随机字符和类型前缀，唯一冲突重试。以服务器时间检查有效期，达到期限立即失效。后台清理成员与凭据，只保留阻止旧码复用的最小记录。建组限频，禁止 MCP 枚举引用或读取实时勾选。撤销凭据不进入 URL、日志、剪贴板或 MCP 响应。本机近期记录按 Server 和库隔离，丢失本机记录时不提供全库找回，服务端仍按期失效。

### 12.6 实施顺序与交付物

| 阶段 | 工作与代码位置 | 阶段完成条件 |
| --- | --- | --- |
| 1 · 统一契约和数据模型 | `backend/internal/contracts` 定义六种对象、数量、状态、类型化目标和错误。`backend/internal/storage/migrations` 采用 0082。实现事务建组、期限、撤销、清理、分页、删除留位和演员合并规则。 | 空库与旧库迁移通过。六类均有存储测试，覆盖回收、重建、合并、冲突、幂等和重启。 |
| 2 · HTTP 与 MCP | `backend/internal/app` 共用解析与权限判断，`backend/internal/server` 接入四个 HTTP 操作。`backend/internal/agent/tools` 注册 `selections_resolve`，更新演员工具、工具标签、说明、契约与能力包测试。 | 同一组在 UI 和 MCP 返回相同编号和状态。六类目标均能驱动相应工具，关闭单个能力不会泄露数据或误伤其他类型。 |
| 3 · 通用页面组件 | `src/api`、`src/services` 补 DTO、校验、旧版本与 Mock 降级。提取按展示顺序收集 ID 的逻辑，组件共用复制、反馈、最近引用与详情，支持三语、键盘与窄屏。 | 同一套界面可用六种合成数据预览。重复点击、隐藏项、超时、剪贴板拒写、到期和撤销均有可恢复反馈。 |
| 4 · 接入所有资源 | `LibraryView`、`HistoryView`、`CuratedFramesLibrary`、`ComicsView`、`PhotosView` 接原批量流程。`ActorsPage`、`ActorLibraryCard`、`WishlistView`、`WishlistGrid` 补齐选择与键盘行为。接入各单项菜单或详情并处理旧 Server。 | 下表 B1–B6 全部通过；单项与批量均可引用。原始复制、导出、收藏、删除、分片播放与翻页不回归。 |
| 5 · 跨端联调与交付 | 隔离测试库连接真实 MCP 客户端，覆盖跨组多轮对话。同步 `API.md`、`API.zh-CN.md`、`docs/guide.md`、`README.md`、`CLAUDE.md`、`.cursor/rules/project-facts.mdc`、实现对照表与 UI 规范。按需更新快速参考、消息台账。 | 记录实测证据和未覆盖环境，完成公共验收后更新台账和离线看板。缺任一资源不得将整项标为完成。 |

第 1 阶段冻结契约后，第 2、3 阶段可并行。第 4 阶段按资源独立提交，第 5 阶段统一验收。回退客户端时原有操作仍可用。停用新工具时停止解析，保留原资源和过期清理逻辑。

### 12.7 验收矩阵

每类均需验证单项、批量、键盘与窄屏入口，在预览、MCP 和后续业务工具之间核对同一对象。以下场景为额外必测项。

| 编号 | 操作 | 预期结果 |
| --- | --- | --- |
| B1 · 影片 | 分别从影片、FC2、收藏、观看历史与回收站创建引用，含多分片和重复观看。 | 同一作品稳定去重，历史顺序正确。移入回收站后原位不可操作，恢复后指向原作品。复制番号行为不变。 |
| B2 · 萃取帧 | 三种视图分别选择 1、6、20 张，含反向 Shift、跨虚拟行、多演员重复帧。 | 编号、预览与原始 ID 顺序一致，保持演员组限制。删除第 1 张后第 2 张仍是原图。 |
| B3 · 漫画 | 按文件名排序，选中两本同名漫画。用漫画组第 2 本写入测试备注，再回滚。 | 只操作对应 `comicId`，原第 1 本与同名写真不变。关闭漫画库后拒绝旧码解析。 |
| B4 · 写真 | 从详情和列表选取有相同模特的不同写真集，含名称与演员匹配的情况。 | 只返回 `photoId`，不误定位演员或单页。关闭写真库不影响漫画组。 |
| B5 · 演员 | 紧凑与网格视图切换，跨已加载批次 Shift 选择。建组后改名、合并演员、再将旧名分配给另一人。 | 以原 ID 校验。改名保留身份，合并源位置标为不可操作。旧码、过期姓名与冲突参数不能改到其他人。 |
| B6 · 愿望单 | 跨两页选择，按组号修改某项备注，随后将同番号影片入库。 | 原编号仍对应原 `itemId`，影片不被修改。条目删除后不自动转成影片。关闭愿望单能力包后无信息泄露。 |
| C1 · 多轮与多组 | 依次创建两组同类资源及不同类型的组。两个窗口分别解析，换选区、改排序、刷新及重启，删除一项并用同 ID 重建。 | 各组独立，缺失位不重排、不复用。对比不同类型的第 3 项时正确区分组号。100 项分多页读取时不重复、不漏项。 |
| C2 · 输入与失败 | 每类测试空组、上限、超限、重复、混类、不可访问和不存在的 ID。测试隐藏项取消、慢请求、双击、超时重试、剪贴板拒写。 | 非法请求无半组。取消无创建。拒写不误报成功，再次复制不另建组，文本无额外敏感信息。 |
| C3 · 生命周期 | 可控时钟测试到期前一秒和到期时刻。模拟重启、短码碰撞、撤销、失效清理及切换 Server。 | 到期及撤销后不返回成员，原资源不变。不能仅凭短码撤销。过期码不重新分配，不展示另一库的近期信息。 |
| C4 · 权限与写入 | 同库 MCP 客户端先只读，再仅给帧组第 2、5 张追加标签，同时查看影片组。逐类关闭能力包和各书库开关，验证只读、Mock 和旧 Server。 | 解析无自动写入。仅指定帧变化，原标签保留，现有快照可回滚。报告部分失败，不扩大操作范围。禁用项不返回数据，原入口仍可用。 |

**回归验证命令**

- 在 `backend/` 运行 `go test ./internal/storage ./internal/app ./internal/server ./internal/agent/tools ./internal/mcp`，交付前运行 `go test ./...`。将六类目标、禁用状态与分页加入 MCP 契约测试。
- 根目录运行 `pnpm typecheck`、`pnpm lint`、`pnpm test`、`pnpm test:e2e`、`VITE_USE_WEB_API=true pnpm build`。若目标分支已包含契约测试脚本，补跑 `pnpm test:contract`。用合成资源和模拟剪贴板覆盖 B1–B6，补齐 Web API 与旧版降级场景。
- 用隔离测试库及真实外部 MCP 客户端完成六类对象的引用和多轮对话。至少核对一次「演员组与影片组交叉查询」「漫画组与写真组对比」「愿望单与影片同番号核对」「萃取帧按编号追加标签并回滚」。只保留脱敏结论，不将实际媒体、私有链接或会话写入 Git。

### 12.8 分支实测与待验收项（2026-12-28）

- 六类资源均已走通单项与批量入口。隔离 Web API 使用合成数据，Chromium 写入剪贴板，独立客户端通过 HTTP 初始化 MCP 会话。逐组比对创建顺序和解析目标，再从另一会话复读。六组共 20 项，顺序和身份一致。
- 实测影片右键复制单个番号，反向 Shift 连选两部复制得到空格分隔的番号。漫画、写真各反向连选三本，预览各加载三张封面。演员网格、紧凑布局和愿望单跨页确认均已实测。
- 演员组第 2 位只出演影片组第 1 部。同名漫画和写真按书目类型区分。仅帧组第 2、5 张追加标签，余下四张不变。两次帧写入、漫画评论与愿望单备注一起回滚，恢复四项，零冲突。另组删除首帧后原第 2–6 张的编号和目标一致。再次复制沿用原码，撤销后 MCP 拒绝解析。
- `pnpm lint`、`pnpm typecheck`、`VITE_USE_WEB_API=true pnpm build`、`NODE_OPTIONS=--no-experimental-webstorage pnpm test`（346 个文件、1,958 条）、`pnpm test:e2e`（117 条）及 `backend/` 内 `go test ./...` 通过。覆盖同番号入库、合并留位、回收与恢复、书目改名、重启、分页、权限开关、过期清理、便携导出隔离、拒写剪贴板和重试。分支未定义单独的 `test:contract`。
- B1–B6、C1–C4 保留为验收矩阵。尚未穷举全部布局、排序、极限数量和旧版组合。窄屏用 Chromium 390 × 844 验证。第三方大模型自然语言理解、Electron、手机真机及远程网络仍待产品环境核验。图文报告保存在本机 `docs/review/REQ-0092.html`，未合并或发布。
