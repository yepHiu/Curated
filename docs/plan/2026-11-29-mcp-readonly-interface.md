# Curated 只读 MCP 接口规划与实施文档（2026-11-29）

日期：2026-11-29\
状态：implemented（Phase 0 + Phase 1 + Phase 2 核心只读扩展已落地并通过前后端验证）\
上游准则：[`2026-08-18-agent-charter.md`](2026-08-18-agent-charter.md)（P-01～P-12、B4）· [`2026-08-18-agent-infrastructure-design.md`](2026-08-18-agent-infrastructure-design.md)

---

## 2026-12-04 局域网接入

直接连接 Server 的 LAN 客户端现可使用相同的 Streamable HTTP 接口及 Bearer Token。局域网开关及监听状态共同决定可用性。远程设置页从服务端取得本次连接的实际网卡 IP 和端口，用户输入已有令牌后可复制配置。令牌管理和快照回滚仍在本机操作。下文记录 11 月首版边界；当前操作见[手册](../guide.md#mcp-over-lan)。

## 1. 目标与核心安全原则

让外部 MCP 客户端（Cursor、Claude Code、Claude Desktop 等）可以通过标准 MCP Streamable HTTP 协议安全访问 Curated 资料库能力，**以数据安全与零误删除为绝对前提**。

### 四道硬防线（防误删 / 防越权 / 防泄露）

1. **结构性不存在（Allowlist + P-01 / P-03）**：
   - MCP 不直接包装 REST API，不暴露 SQL、文件系统或 Shell。
   - 物理删除、软删除/移入回收站、清空回收站、库路径增删/迁移/rebind、备份创建/恢复/删除、`PATCH /api/settings`（含 AI/MCP 自身开关与 Token）、PIN/会话管理、刮削原文与 NFO/INFO 修改，**永久不注册为工具**。
2. **首期严格只读（防“隐形误删”）**：
   - 外部 MCP 场景与内部 Chat 不同：内部 Chat 由人在 Curated UI 上点击确认卡（`ChannelAction`）消费 `confirmToken`；外部 MCP 若同时暴露 `preview` 与 `apply`，模型可自主串联跳过人工确认。
   - 因此首期 MCP **严格只读**：`tools/list` 只导出 `PermissionRead` 且属于本机 `DomainQuery` 的工具，网关层对 `ChannelMCP` 的非只读调用一律拒绝；同时不暴露 `save_*_comment`（传空串会清空笔记）与 `update_*_display_overrides`（传空串会清除覆盖）等任何写工具。
3. **独立认证与传输层隔离**：
   - 默认仅接受**直接本机回环请求**（`127.0.0.1` / `::1`，拒绝代理转发头 `Forwarded` / `X-Forwarded-*` / `X-Real-IP`）。
   - 拒绝任何携带浏览器 `Origin` 头的请求，阻断恶意网页跨站调用本机 `/api/mcp`。
   - 强制校验独立随机 Bearer Token（`cmcp_...`）；配置文件 `library-config.cfg` 仅存 **SHA-256 哈希**、脱敏尾号与签发时间，不落盘明文；支持一键轮换与吊销。
   - MCP 设置与令牌管理端点（`/api/ai/mcp/*`）全部受 PIN `withAuthLock` 与 `localServerManagement` 双重保护；远程连接只读且隐藏令牌信息。
4. **隐私脱敏与全量审计**：
   - MCP 默认启用 `sanitized` 投影（`core.Project` 自动剥离 `location / localPath / rootPath / sourceFileName` 等磁盘路径），可选 `minimal`（进一步隐藏标题、简介与笔记），永不使用 `full`。
   - MCP 通道每次工具调用均写入 `ai_tool_invocations`（`channel = "mcp"`），不保存原始参数正文，可在 Settings → AI 审计记录中按 `MCP` 筛选。
   - MCP 读取施加每分钟有界限流（默认 120 次/分钟），防止外部 Agent 失控压垮 SQLite。

---

## 2. 能力规划（一份注册表 P-05）

### 2.1 首期通过 MCP 暴露的只读工具

全部来自 `core.Registry`，内部 Agent 与 MCP 共享定义与安全管道：

- **复用既有只读工具（16 个）**：
  - 概览与消歧：`get_library_overview`、`resolve_entities`
  - 影片：`search_movies`、`get_movie_detail`
  - 演员：`list_actors`、`get_actor_profile`
  - 观看与统计：`get_watch_history`、`get_insights_overview`、`get_insights_breakdown`
  - 萃取帧：`search_curated_frames`、`get_curated_frames_stats`
  - 漫画 / 写真（随对应 Beta 开关自动门控）：`search_comics`、`get_comic_detail`、`search_photos`、`get_photo_detail`
  - 任务查询：`get_task_status`
- **新增共享只读工具（4 个，同步反哺内部 Agent）**：
  - `list_saved_views`：读取已保存的筛选视图
  - `search_wishlist`：分页搜索想看清单（按状态与关键词筛选）
  - `list_topics`：分页读取库内题材列表
  - `list_recent_tasks`：读取近期后台任务列表（受漫画/写真 Beta 门控）
- **明确不暴露给 MCP 的工具**：
  - 内部 UI 呈现与终结工具：`present_movies`、`present_comics`、`present_photos`、`submit_answer`
  - 外网源站抓取工具：`search_provider_titles`、`get_source_page`（避免外部 MCP 触发意外外网抓取与 SSRF 面）
  - 全部写工具与治理写工具（`save_*_comment`、`update_*`、`create_saved_view`、`update_book_metadata`、`apply_organization_*` 等）

### 2.2 MCP 只读 Resources 与 Prompts

- **Resources（全部经由 `core.Gateway` 投影与审计）**：
  - `curated://overview`（资料库概览 JSON）
  - `curated://saved-views`（已保存视图列表 JSON）
  - `curated://topics`（题材列表 JSON）
- **Prompts（只读分析/选片模板）**：
  - `pick_movie_tonight`
  - `watch_insights_summary`
  - `library_curation_check`

---

## 3. Settings → AI 开关与交互设计

- **独立于内置 LLM Provider**：MCP 由外部客户端自带模型，不依赖内置模型配置；在 Settings → AI 分区展示独立的「MCP 服务（外部 Agent）」卡片，即使未启用内置聊天或未配置 API Key 也可单独开启。
- **核心配置项**：
  - 启用只读 MCP 开关（默认关闭，热生效，无需重启 Server；首次开启且无令牌时自动签发初始令牌并一次性展示）。
  - 权限级别只读徽章（明确说明当前为严格只读、不提供任何删除或修改能力）。
  - 隐私脱敏模式选择（标准脱敏 / 最少正文）。
  - 访问令牌管理：显示脱敏尾号与签发时间、支持重新生成（轮换）与吊销（吊销同时关闭 MCP）。
  - 客户端配置片段：展示本机 `/api/mcp` 地址与可直接复制的 Streamable HTTP JSON 配置。
  - 工具清单折叠区与 AI 审计面板 `MCP` 渠道筛选联动。

---

## 4. 分阶段实施路线

- **Phase 0（本次实施）**：收紧 `core/permission.go` 的 `ChannelMCP` 权限矩阵；新增 `config.MCPConfig`（仅存 Token 哈希）及 `library-config.cfg` 持久化。
- **Phase 1（本次实施）**：实现纯 Go 标准库 `backend/internal/mcp`（Streamable HTTP + JSON-RPC 2.0）；挂载 `/api/mcp` 与 `/api/ai/mcp/*` 管理端点；实现 Settings → AI 的 `SettingsMCPSection.vue`（含 Web/Mock 双适配与三语 i18n）及审计 `mcp` 筛选。
- **Phase 2（核心只读本次实施，其余按需迭代）**：本次同步补齐 `list_saved_views`、`search_wishlist`、`list_topics`、`list_recent_tasks` 与只读 Resources/Prompts；后续可按需补齐只读健康/重复诊断工具与 `curated -mode mcp` 轻量 stdio 转发代理。
- **Phase 3（远期，验证只读稳定后再评估）**：仅评估零丢失可逆增量写（评分/收藏/追加用户标签/添加想看/新建视图）与应用内人工确认队列，绝不把可覆盖原值的 `confirmToken` 交给外部模型自行消费。

---

## 5. 本次实施与验证记录（2026-11-29）

- **配置与权限**：新增 `backend/internal/config/mcp.go`（`library-config.cfg` 的 `mcp` 键，仅存 SHA-256 哈希，不存明文）；收紧 `backend/internal/agent/core/permission.go` 对 `ChannelMCP` 的独立开关检查与非只读硬拒绝。
- **共享只读工具扩展**：新增 `backend/internal/agent/tools/catalog.go` 与 `backend/internal/app/agent_query.go` 中的 `list_saved_views`、`search_wishlist`、`list_topics`、`list_recent_tasks`，内部 Agent 与 MCP 共同复用。
- **MCP Streamable HTTP Server 与路由**：新增 `backend/internal/mcp/server.go`（零额外第三方依赖）、`backend/internal/contracts/mcp.go`、`backend/internal/app/mcp_settings.go` 与 `backend/internal/server/mcp_handlers.go`；注册 `/api/mcp`（仅直接本机回环 + 拒绝浏览器 `Origin` + Bearer Token 校验）与 `/api/ai/mcp/*` 管理端点；`/api/ai/audit` 支持 `channel=mcp`。
- **前端 Settings → AI**：新增 `src/services/{contracts,adapters/{web,mock}}/*mcp-service*`、`src/components/jav-library/settings/SettingsMCPSection.vue` 及三语 i18n（`zh-CN` / `en` / `ja`），独立于内置模型开关展示开关、脱敏范围、令牌管理、一键复制客户端 JSON 配置及可折叠只读工具清单。
- **验证**：`backend/` 全量 `go test ./...` 与 `go vet ./...` 通过；前端 `pnpm typecheck`、`pnpm lint`、`pnpm build` 及 MCP/AI/locales/全量测试通过。

## 6. 第二批只读工具（已实现）

当前可选写入范围见[快照与可回滚写入设计](2026-11-29-mcp-snapshots-and-writes.md)。以下五个工具已接入 MCP 的只读调用通道。

| 用户想完成的事 | 工具 | 实现与行为 |
| --- | --- | --- |
| “从我保存的『周末短片』里挑三部。” | `run_saved_view` | `list_saved_views` 已提供 ID 和筛选定义。按 ID 加载视图，复用资料库列表查询，在服务端应用时长、相对日期、排序等完整条件，返回总数与分页片单。文本排序支持数字自然顺序，服务端采用中性语言排序规则，个别文字的顺序可能随客户端语言环境而异。 |
| “上次整理题材后，还有哪些需要我看？” | `get_topic_organization_status` | 复用 `TagOrganizationStats` 和 `TagOrganizationIssues`，返回未整理、已过期、需处理的数量，按需附一页失败条目和脱敏原因。外部 Agent 可据此解释现状，再用已有题材工具处理用户选中的影片。 |
| “我还有半小时，哪一部能接着看完？” | `list_resume_candidates` | 基于现有影片文件与分片进度，按最近观看时间列出未看完的分片，可按剩余分钟筛选。结果标明分片，时长未知时单独标记，避免把单片剩余时间当作整部时长。 |
| “库里哪些影片的封面或简介还没补齐？” | `list_metadata_gaps` | 按已登记封面和生效简介查询，支持按缺失字段分页，返回影片 ID、缺失项和数量。查询范围限于已入库数据，磁盘文件是否存在仍由本机健康扫描核验。 |
| “把这一批影片加到某个题材，会实际改动几部？” | `preview_movie_topic_changes` | 给定明确的影片 ID、题材和操作，比较当前归属，返回会变更、已符合与找不到的数量及样例。预览只读。后续写入沿用已有快照工具，按执行时状态处理。 |

临时 SQLite 资料库的 MCP 会话测试覆盖五个工具的发现、只读调用和最少正文投影。存储测试覆盖分片和旧进度、视图筛选与分页、封面登记、简介覆盖，以及题材预览的去重与零写入。调用示例见[使用手册](../guide.md#用-mcp-查询与整理资料库)。
