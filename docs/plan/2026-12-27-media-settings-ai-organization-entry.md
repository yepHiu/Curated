# 媒体管理设置页新增 AI 整理数据与入口及首页精简方案

> 状态：已实施（2026-12-27）
> 日期：2026-12-27

## 1. 已确认决策

1. **展示形态**：在「设置 → 媒体管理」下的 **影片**（`library`）、**漫画**（`comics`）、**写真**（`photos`）三个二级页中，各嵌入一张风格统一的「AI 整理」状态卡片（沿用 `SettingsOrganizeSection.vue` 视觉规范），点击主按钮打开对应全库整理弹窗。
2. **漫画 / 写真免待确认**：后台识别完成后**直接自动应用写入**（复用确认票据与事务回执，条目直接进入 `applied` / `unchanged` / `conflict` / `failed`，不再停留于 `needs_confirmation`）；统计卡片不再展示「待确认」。保留 `/review` 端点及任务详情旧版确认 UI 以兼容历史遗留 `ready` 提案。
3. **漫画 / 写真「已整理」口径**：非分离（`detached = 0`）作品中，只要 `metadata_json` 非空且非 `'{}'`（包括 AI 写入、人工编辑或 MCP 填写），即计入 `organized`；否则若最新任务条目为 `failed` / `conflict` 则计入 `needsAttention`；其余计入 `unorganized`。三者互斥且之和等于 `total`。
4. **首页精简**：移除 `HomeTopicSection.vue` 的常驻「AI 整理」按钮、活跃任务弹窗入口和断线提示；当没有已整理题材（`groups.length === 0` 且未加载失败）时，整个题材分区隐藏，避免首页空占位。

## 2. 改动清单

### 后端（Go）
- `backend/internal/contracts/book_organization.go`：扩展 `BookOrganizationRequest.Scope`，新增 `BookOrganizationStatsDTO`、`BookOrganizationIssueDTO`。
- `backend/internal/storage/book_organization.go`：新增 `bookOrganizationCoverageTx`、`BookOrganizationStats`、`BookOrganizationIssues`、`ListBookOrganizations`；扩展 `CreateBookOrganization` 支持 `unorganized` / `issues` / `all` 事务快照与活跃冲突检测；`SaveBookOrganizationProposal` 返回更新后 `revision`。
- `backend/internal/app/book_organization.go`：`StartBookOrganization` 支持 `scope`；`processBookOrganization` 在识别成功后直接调用 `applyBookOrganizationItem` 自动应用写入。
- `backend/internal/server/book_organization_handlers.go`、`server.go`：新增 `GET /api/ai/book-organizations`、`GET /api/ai/book-organizations/stats`、`GET /api/ai/book-organizations/issues`（`Cache-Control: no-store`）；`AI_ORGANIZATION_ACTIVE` 沿用 `topicHTTPError` 既有行为返回 HTTP `400`。

### 前端（Vue / TypeScript）
- `src/services/contracts/book-organization-service.ts`、`src/services/book-organization-service.ts`、`src/services/adapters/mock/mock-book-organization-service.ts`：同步 `stats`、`list`、`issues` 与 `scope`，Mock 端改为识别后直接自动应用。
- `src/composables/use-book-organization.ts`：按 `comic` / `photo` 维护统计、任务列表、轮询、弹窗状态和范围启动操作。
- `src/components/jav-library/settings/SettingsMovieAIOrganizationCard.vue`（挂载于 `SettingsPage.vue` 影片分区）。
- `src/components/jav-library/settings/SettingsBookAIOrganizationCard.vue`（挂载于 `SettingsComicLibrarySection.vue` 与 `SettingsPhotoLibrarySection.vue`）。
- `src/components/jav-library/books/BookOrganizationDialog.vue`：对齐 `TagOrganizationDialog.vue` 的全库覆盖、范围启动、问题列表分页/重试与最近历史记录。
- `src/components/jav-library/books/BookOrganizationResults.vue`：无待确认项时隐藏审核按钮与勾选框，直接展示已应用/需处理摘要与前后对比；有历史 `ready` 项时保留完整审核交互。
- `src/components/jav-library/HomeTopicSection.vue`：移除常驻「AI 整理」按钮；零题材时隐藏分区。
- `src/locales/{zh-CN,en,ja}.json`：同步三语文案。

## 3. 验证记录

- 后端（`backend/`）：`go vet ./...` 通过；`go test ./...` 中除两处旧断言已按新行为修复外全部通过；修复后重跑 `go vet ./internal/app ./internal/server && go test ./internal/server && go test ./internal/app -run "TestBook"` 全部通过（`internal/storage` 已在先前全量测试通过）。
- 前端（仓库根目录）：
  - `pnpm typecheck && pnpm lint` 通过（0 错误 / 0 警告）。
  - `NODE_OPTIONS=--no-experimental-webstorage pnpm test` 全量通过（343 文件 / 1,945 项测试）。
  - `VITE_USE_WEB_API=true pnpm build` 通过。
