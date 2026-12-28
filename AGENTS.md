# Agent / Cursor 说明

**产品正式名称：Curated**（仓库目录 / `package.json` 的 `name` 等可能仍为 `jav-shadcn`）。

本仓库的 **Cursor 规则与项目记忆** 集中在 **`.cursor/rules/*.mdc`**。

| 优先级 | 文件 | 用途 |
|--------|------|------|
| 高 | `workspace-quick-reference.mdc` | 启动命令、代理、`VITE_USE_WEB_API` |
| 高 | `project-facts.mdc` | 前后端目录、API 概览、分层 |
| 高 | `architecture-boundaries.mdc` | 已实现 vs 目标桌面架构 |
| 中 | `project-standards.mdc` | 规则索引入口 |
| 高 | `git-commit-workflow.mdc` | 最小修改单元提交；仅用户明确要求时再 `git push` |
| 高 | `docs/ops/2026-04-08-agent-build-and-test.md` | **构建 / 编译 / 测试**：统一命令与工作目录（pnpm、Go），避免多 Agent 各套执行方式 |
| 按需 | `ui-component-spec.mdc`、`vue-frontend-standards.mdc`、`jav-library-frontend-patterns.mdc` | 前端 UI 与实现 |
| 按需 | `backend-go-standards.mdc`、`backend-api-contracts.mdc` 等 | 后端与合约 |

**UI 设计规范（代码级）**：`docs/reference/2026-03-24-frontend-ui-spec.md`。

**测试版控件画板（REQ-0094）**　收到样例引用时可在 `src/dev/control-board/registry/` 查稳定 ID 和使用位置。变更控件或局部变体时同步核对 `coverage-manifest.ts`，用 `pnpm audit:control-board` 检查。详见 `docs/plan/2026-12-28-ui-control-board-requirements.md`。

**跨设备同步**：`docs/prd/`、`docs/plan/`、`docs/product/`、设计稿与原型、`docs/reference/project-overview-dashboard.html`、`docs/reference/code-atlas.html` 经脱敏后随 Git 同步。提交前去除账号、个人目录、内网地址、真实媒体和会话标识、私有链接及密钥。原始材料放 `.workspace/`，`docs/review/` 仍仅本地维护。
**规划类文档**：任务规划、实施计划等 Markdown 放在 **`docs/plan/`**（无则创建该目录）。
**详细手册与文档索引**：**`docs/guide.md`**。根 README 保持短入口。
**按平台出包**：Linux / Docker 共用 `release,headless` Server。Windows / macOS Desktop 正式构建使用 `pnpm build:desktop:release`，命令与验证见 `docs/guide.md` 的 Linux Server and Docker 节。
**桌面主界面热更新**：开发 Server 与 Web API 模式的 `5173` Vite 就绪后，运行 `pnpm desktop:test:hot`；切换前完全退出旧测试 Desktop。首次需 `pnpm build:electron`；壳层/本地播放器/Go 修改仍需各自构建重启。详见 `docs/guide.md`。
**新增规则**：凡是输出“方案”“计划”“路线图”“实施建议”等可沉淀内容时，除了在对话中回复，还要同步保存为 **`docs/plan/*.md`** 文档；若同主题已有文档，则优先更新原文档而不是重复创建。

修改架构或新增重要端点后，请同步更新 **`project-facts.mdc`**（必要时 **`workspace-quick-reference.mdc`**）、根 README 短入口、**`API.md`** 与 **`API.zh-CN.md`**（中英文 HTTP API 文档须同步更新）、**`docs/guide.md`** 操作说明、**`docs/reference/2026-03-21-library-organize.md`**（若涉及 **`library-config.cfg`**）、**`CLAUDE.md`** API 列表，以及 **`docs/reference/architecture-and-implementation.html`**（实现说明与功能对照表）。

**Mock / Web 与收藏、评分**：Mock 模式下收藏与用户评分通过 **`localStorage`（`jav-library-movie-prefs`）** 跨页面刷新保留；写入 SQLite 的持久化需 **`VITE_USE_WEB_API=true`** 并运行后端（见 **`workspace-quick-reference.mdc`**）。
