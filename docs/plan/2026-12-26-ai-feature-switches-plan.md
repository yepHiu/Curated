# AI 独立功能开关与首次引导方案

> 状态：待确认（确认后开始实现）
> 日期：2026-12-26

## 1. 背景与目标

当前 AI 设置页存在总开关（`aiGovernance.enabled`）与只读模式（`aiGovernance.readOnly`），带来了两个体验问题：
- 用户进入 AI 设置页时，最先要做的通常是配置模型 API，但总开关关闭时整个「专项任务模型」卡片被隐藏。
- 总开关同时隐藏了治理策略（如保留天数、清理到期记录），而这些能力实际上也覆盖 MCP 和 AI 字幕的用量记录。

本次调整目标：
1. **取消 AI 总开关与只读模式**，不再保留旧配置兼容（包括历史遗留的 `stepLimit`）。
2. **调整用户路径**：先直接配置模型（API）→ 首次保存可用模型时弹出轻量「选择开启的 AI 功能」勾选弹窗（做法 A）→ 平时随时在 AI 设置页独立管理各功能开关。
3. **保持独立边界**：MCP 服务与 AI 字幕各自保留独立配置卡片与独立开关，遵循单一真相源，不在功能弹窗中重复放置开关。

---

## 2. 功能开关划分（`aiGovernance.features`）

将当前依赖通用模型的 AI 能力收敛为 4 个独立功能开关（均默认 `false`，后续新功能按同样模式扩展）：

| 字段名 | 功能名称 | 覆盖能力与动作 |
| --- | --- | --- |
| `organization` | **AI 整理** | 影片标签批量/单条整理、漫画/写真元数据整理与识别（`recognize_book_metadata`）、整理翻译辅助 |
| `commentPolish` | **AI 整理评论** | 影片/漫画/写真评论润色（`polish_comment`）与写入应用（`save_movie_comment`） |
| `translation` | **AI 翻译标题与简介** | 详情页/编辑框标题与简介翻译（`translate_title`、`translate_summary`）与写入应用（`update_movie_display_overrides`） |
| `insights` | **AI 个人洞察** | 观影洞察页叙述总结（`insights_narrative`） |

**独立模块（不纳入 `aiGovernance.features`）：**
- **AI 字幕识别与翻译**（`SettingsSubtitlesSection`）：涉及百炼 ASR 密钥与独立计费，保持独立开关；选择「用户配置的 AI 模型」时直接复用已保存的专项任务模型，不再受其他开关阻挡。
- **MCP 服务**（`SettingsMCPSection`）：独立管理启用开关、写入/高权限策略与 Capability Packs 能力包，不依赖本机模型配置。

---

## 3. 页面布局与交互设计

### 3.1 AI 设置页整体顺序

保持现有的 4 段从上到下布局：
1. **用量**（`[data-ai-statistics-card]`）
2. **模型的配置**（`[data-ai-provider-card]`）
3. **MCP**（`[data-ai-mcp-card]`）
4. **其他的**（`[data-subtitle-settings-card]` + 精简后的 `[data-ai-governance-card]`）

### 3.2 模型配置与治理策略常驻可见

- 移除 `[data-ai-enable-section]` 与 `v-show="settings.enabled"` 隐藏逻辑，进入 AI 设置页即可直接配置、测试和保存模型。
- 精简 `[data-ai-governance-card]`：移除「访问策略 / 只读模式」区块，保留 `privacy`（资料发送范围）、`writePerMinute`（每分钟写入上限）、`retentionDays`（统计与审计保留天数）与「清理到期记录」，并始终可见。

### 3.3 首次引导弹窗（做法 A）

- 触发时机：用户从「无可用模型」**首次成功保存一个有效模型配置**（`baseUrl` 与 `model` 均非空，且当前尚未开启任何 AI 功能）时，自动弹出「管理 AI 功能」弹窗。
- 弹窗行为：列出上述独立功能开关，支持按需勾选并一键保存，也支持点击「稍后」保持关闭状态；后续切换或编辑模型不再主动弹出打扰。

### 3.4 日常管理入口（待确认：二选一）

| 形态 | 展示方式 | 优点 |
| --- | --- | --- |
| **形态 1（推荐）：弹窗入口** | 在「专项任务模型」卡片头部/操作区放置「管理 AI 功能（已开启 X/4）」按钮，点击打开与首次引导**完全复用**的 `<SettingsAIFeaturesDialog>` | 主页面保持极简四段式，未来扩展到 8–10 个功能也不臃肿 |
| **形态 2：独立 Section** | 紧跟在「专项任务模型」卡片下方增加一块紧凑卡片，平铺开关网格（类似 MCP 能力包）；首次配好模型后同样弹一次引导弹窗或高亮展开 | 打开页面即可一眼看到所有功能当前开关状态 |

---

## 4. 后端改动范围

### 4.1 配置与合约
- `backend/internal/config/ai_governance.go`
- `backend/internal/contracts/ai_governance.go`
  - 移除 `Enabled`、`ReadOnly`、`StepLimit`。
  - 新增 `Features AIFeaturesConfig`（`Organization`、`CommentPolish`、`Translation`、`Insights`，JSON 字段为 camelCase）。
  - `DefaultAIGovernance()` 默认所有 feature 为 `false`，`Privacy: "auto"`、`WritePerMinute: 10000`、`RetentionDays: 30`。
  - 不做旧字段迁移或兼容层。

### 4.2 权限校验与运行时
- `backend/internal/app/ai_governance.go`
  - 用 `aiFeaturePermission(feature string) error` 替代 `aiPermission(write bool) error`，未开启时返回 `AI_FEATURE_DISABLED`（或统一保留 `AI_DISABLED` 错误码以便 HTTP 403 映射简洁一致，需在 `backend/internal/server/ai_handlers.go` 同步处理）。
  - 任一 feature 由开变关时，取消对应的活跃运行任务。
- `backend/internal/app/agent_actions.go`
  - `RunAIAction` 按 action 校验对应 feature。
  - `ApplyAITool` 按 tool（`save_movie_comment` → `commentPolish`，`update_movie_display_overrides` → `translation`）校验对应 feature。
- `backend/internal/app/tag_organization.go`、`book_organization.go`、`organization_translations.go`
  - 统一校验 `organization`。
- `backend/internal/app/ai_runtime.go`、`backend/internal/agent/core/{types,permission,gateway}.go`
  - 移除 `Disabled`、`ReadOnly`。
  - `PermissionUserTagTask` 校验 `OrganizationEnabled`。
  - MCP 通道保持由 `MCPEnabled`、`MCPWriteExposed`、`MCPActionExposed` 独立控制，不受本次精简影响。

---

## 5. 前端改动范围

### 5.1 服务合约与权限状态
- `src/services/contracts/ai-governance-service.ts`
- `src/services/adapters/mock/mock-ai-governance-service.ts`
- `src/services/adapters/web/web-ai-governance-service.ts`
  - 同步新的 `AIGovernanceSettings` 结构（`features` 取代 `enabled` / `readOnly` / `stepLimit`）。
- `src/lib/ai-permissions.ts`
  - `useAIPermissions()` 暴露按功能的只读 computed：`organizationEnabled`、`commentPolishEnabled`、`translationEnabled`、`insightsEnabled` 及 `isFeatureEnabled(key)`。
  - 移除旧 `localStorage` 实验开关回退与 `readOnly`。

### 5.2 业务入口迁移
- `organizationEnabled`：
  - `TagOrganizationDialog.vue`
  - `AIOrganizationConfirmDialog.vue`
  - `BookOrganizationConfirmDialog.vue`
  - `LibraryBatchActionBar.vue`
  - `MovieLibraryContextMenu.vue`
  - `DetailPanel.vue`（整理菜单项）
  - `BookMediaInfoDialog.vue`（AI 识别元数据）
  - `TaskDetailContent.vue`
- `commentPolishEnabled`：
  - `MovieCommentSection.vue`
  - `BookCommentSection.vue`
- `translationEnabled`：
  - `DetailPanel.vue`（翻译按钮）
  - `MovieEditDialog.vue`
  - `BookMediaInfoDialog.vue`（标题/简介翻译）
- `insightsEnabled`：
  - `PersonalInsightsPage.vue`

### 5.3 设置页与多语言
- 新增 `SettingsAIFeaturesDialog.vue`（若选形态 2，则新增 `SettingsAIFeaturesSection.vue` 并让首次引导弹窗复用同一开关列表组件）。
- `SettingsAISection.vue`：移除总开关区块、只读开关与 `v-show="settings.enabled"`；在模型配置首次保存成功时触发引导弹窗。
- `SettingsAIModels.vue`：向外抛出首次保存有效配置的事件，并在选择形态 1 时承接「管理 AI 功能」入口按钮。
- `src/locales/{zh-CN,en,ja}.json`：新增各功能名称、说明与弹窗文案，清理废弃的总开关/只读文案。

---

## 6. 文档同步与验证计划

### 6.1 文档同步
实现完成后同步更新：
- `.cursor/rules/project-facts.mdc`
- `CLAUDE.md`
- `docs/reference/architecture-and-implementation.html`

### 6.2 验证清单
- 后端：`cd backend && go test ./... && go vet ./...`
- 前端：
  - `pnpm typecheck`
  - `pnpm lint`
  - 相关单元测试：`SettingsAISection.test.ts`、`ai-permissions.test.ts` 及受影响的详情/评论/编辑/整理组件测试
  - E2E：`pnpm test:e2e tests/e2e/ai-migration.spec.ts`
