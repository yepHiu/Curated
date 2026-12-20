# Curated MCP 事务级行快照与可回滚写入能力设计（2026-11-29）

日期：2026-11-29\
状态：implemented（事务级行快照引擎、MCP 写入能力、冲突检测热回滚及 Settings → AI UI 已落地并通过验证）\
前置文档：[`2026-11-29-mcp-readonly-interface.md`](2026-11-29-mcp-readonly-interface.md)

---

## 1. 背景与设计目标

在已有只读 MCP 接口的基础上，为 Curated 补齐 **事务级行快照与一键回滚引擎**，并在该安全底座之上开放受控的 MCP 写入能力，使外部 Agent（Cursor / Claude Code 等）能够直接协助整理与编辑资料库，同时保证任意批次或单条 AI 修改均可查看 Diff、冲突检测并零重启热回滚。

---

## 2. 核心架构：事务级行快照（Git 式热回滚）

1. **为什么不用整库文件复制**：
   - `curated.db` 内含萃取帧 BLOB，整库复制磁盘与延迟开销过高；
   - 整库替换需要停机重启，且会误伤 AI 修改之后用户自己的正常观影记录、新扫入影片与手动编辑。
2. **原子强约束**：
   - 新增 SQLite 迁移 `0071_mcp_snapshots.sql`（`mcp_snapshot_batches` 与 `mcp_snapshot_entries`）。
   - 所有 MCP 写入必须在**同一个 SQLite 事务**内完成：读取当前规范状态（`before_json`）→ 写入业务表 → 生成写入后规范状态（`after_json`）→ 写入 `mcp_snapshot_entries` 并更新批次计数。**不落快照绝不写入**。
3. **批次管理（Commit 语义）**：
   - 提供 `begin_change_batch` / `end_change_batch` 工具给外部 Agent 命名并归组连续修改；若未显式开启，服务端自动按 MCP 会话建批，确保所有写操作都在某个快照批次内。
   - 强制单批次写入上限（默认 `200`，范围 `1–999`）与每分钟写入速率限制（默认 `60`，范围 `1–999`）。
4. **精确回滚与冲突保护**：
   - 支持 **单条回滚**、**整批回滚（`mode="batch"`）** 与 **回退到某批次之前（`mode="to_before"`，逆序回滚该批次及之后所有批次）**。
   - 严格按 `mcp_snapshot_entries.id DESC` 逆序执行；每条回滚前在事务内比对当前数据库状态与 `after_json`，若用户事后手动修改过该条目，默认跳过并返回冲突明细（绝不静默覆盖人工修改），仅在用户显式 `force: true` 时强制覆盖。
   - 回滚入口仅暴露于 Curated 本机 HTTP 管理接口与 UI，不向 MCP 外部工具暴露删除/篡改历史能力。

---

## 3. 首批开放的写入范围与硬红线

### 3.1 独立权限控制
- `library-config.cfg.mcp` 新增 `writeEnabled`（2026-12-05 起默认 `true`，已有配置中的 `false` 继续生效）、`maxWritesPerMinute`（默认 `60`）、`maxWritesPerBatch`（默认 `200`）。
- 未开启 `writeEnabled` 时，`tools/list` 仍仅返回只读工具；开启后由 `core.Gateway` 校验 `ChannelMCP` + `PermissionSnapshotWrite`。

### 3.2 开放的三类纯 SQLite 用户数据写入
1. **影片个人数据**：
   - `mcp_update_movie_user_data`：收藏、评分、展示标题/简介/片商/发行日/时长覆盖、用户标签增删改（永不触碰刮削列与 NFO 标签）
   - `mcp_set_movie_comment`：影片评论/笔记
2. **题材与视图**：
   - `mcp_upsert_topic`：创建/更新库内题材（描述、隐藏状态、别名、重命名）
   - `mcp_update_movie_topics`：为影片追加/移除/设置题材标签
   - `mcp_create_saved_view` / `mcp_update_saved_view`：创建与更新已保存筛选视图
3. **漫画 / 写真与演员**（漫画/写真工具随对应 Beta 开关自动门控）：
   - `mcp_update_comic_metadata` / `mcp_set_comic_comment`
   - `mcp_update_photo_metadata` / `mcp_set_photo_comment`
   - `mcp_update_actor_data`：演员个人标签与外部链接

### 3.3 永久不开放的硬红线
- 物理删除、软删除/移入或清空回收站、库路径增删/迁移/rebind、磁盘文件整理/重命名/NFO 写入、想看清单写入、系统与 AI/MCP 设置修改、PIN/会话/备份管理，结构性永不注册。

---

## 4. 管理端点与 UI 入口

- 管理端点（全部受 PIN `withAuthLock` 保护，修改与回滚额外受 `localServerManagement` 保护）：
  - `GET / PATCH /api/ai/mcp/settings`（扩展 `writeEnabled`、`maxWritesPerMinute`、`maxWritesPerBatch`）
  - `GET /api/ai/mcp/snapshots`（分页列出快照批次）
  - `GET /api/ai/mcp/snapshots/{batchId}`（查看批次内全部条目及 before/after Diff）
  - `POST /api/ai/mcp/snapshots/{batchId}/revert`（整批或时间点前热回滚，支持冲突检测与显式 `force`）
  - `POST /api/ai/mcp/snapshots/entries/{entryId}/revert`（单条热回滚）
- 前端入口：集成于「**设置 → AI → MCP 服务**」卡片，提供独立「允许 MCP 写入（自动快照保护）」开关、写入护栏配置，以及 48 px 高的「**MCP 快照与变更历史**」入口，点击打开二级弹窗（展开 Diff、单条回滚、整批回滚、回退到此批次之前、冲突提示与强制覆盖确认）。

## 2026-12-05 外部客户端可增加的能力

以下保留最初的候选方向。已实现保存视图查询和影片题材变更预览，见 [MCP 接口](../../API.md)。其余建议尚未排期。现行 MCP 已支持影片检索、视图读写、编号批次和逐项快照写入。外部客户端还需要能准确选出一组作品、预览改动，并解释最终结果。

| 建议顺序 | 用户操作 | 增量能力与可复用实现 |
| --- | --- | --- |
| 1 | “打开我保存的短片筛选，列出今晚可以看的作品。” | 按视图 ID 执行完整筛选，分页返回作品、总数及实际条件。现有 `list_saved_views` 能读定义，但 `search_movies` 未覆盖视图里的时长、年份、未评分等条件。复用 [SavedViewFiltersV1](../../backend/internal/contracts/contracts.go) 和影片列表查询，使结果与界面一致。 |
| 2 | “给这批片加上‘周末片单’，告诉我哪些会改变。” | 增加批量标签预览，列出待修改、已有该标签和无法处理的作品。执行时绑定预览中的作品 ID，仅对数据仍匹配的条目写入，返回逐项结果并归入同一快照批次。已有 [MCP 写工具](../../backend/internal/agent/tools/mcp_write.go) 处理单片和批次命名。预览可在只读模式调用，执行遵从当前写开关与限额。 |
| 3 | “这几个待导入文件里，哪些番号已经在库里，哪些可能只是下一分片？” | 复用[导入预检](../../backend/internal/server/movie_import_code_check.go)，接受文件名列表，返回提取的番号、库内候选、分片及匹配依据，相似项标记为待确认。无需上传文件。 |
| 4 | “库里哪些作品需要我处理？” | 提供脱敏的健康摘要，按问题类型和严重程度列出数量、少量样本及检查时间。现有[健康报告](../../backend/internal/contracts/contracts.go) 包含本机路径与自由文本，MCP 单独挑选可返回字段。可缓存最近一次报告，避免每次提问触发磁盘扫描。 |
| 5 | “首页为什么给我推荐这部片？” | 返回当日候选、推荐理由及反馈影响。复用首页推荐结果中的 `reasons` 和 `feedbackEffects`，让客户端能解释 Curated 当天实际给出的推荐。 |
| 6 | “在这部影片已有的中文字幕里，找这句话出现的时间。” | 对已生成的字幕按影片和语言搜索，返回少量匹配片段、分片标识及起止时间。现有[字幕资产与内容接口](../../backend/internal/server/subtitle_handlers.go) 可复用，按时间定位的检索和 MCP 返回结构需要新增。第一版限定单片，遵从正文脱敏设置。 |

第一批建议交付“执行已保存视图”和“批量标签预览与应用”。前者可用同一资料库对照 UI 和 MCP 的结果，后者可验证预览后人工改动能否被识别、关闭写入后能否继续预览，以及整批修改能否在 Curated 中回滚。
