# T0 技术债治理总计划（`refactor/tech-debt-t0`）

**日期**：2026-12-23  
**分支**：`refactor/tech-debt-t0`（基线：`feat/mobile-adaptation` @ `cf216bda`，保留 `master` @ `469cb1e8` 不动）  
**状态**：done（本地 CI 门禁全绿，待推送远端 CI / 合入 `master`）  
**目标**：集中清理全仓体量最大、耦合最重、变更频率最高的 4 个 T0 病灶文件；每项纯重构不改变对外行为，按最小单元提交，全部验证与 CI 通过后再合入 `master`。

---

## 一、分支策略

1. `master`（`469cb1e8`）保持干净不动。
2. 未提交的移动端适配 WIP 已先切到 `feat/mobile-adaptation`（3 个原子提交，止于 `cf216bda`）。
3. 从 `feat/mobile-adaptation` 拉出 `refactor/tech-debt-t0`，避免后续治理 `PlayerPage.vue` 时与移动端适配产生大面积合并冲突。
4. 仅在用户明确要求时推送远程；合入 `master` 前须完成下文全部 CI 门禁验证。

---

## 二、T0 治理目标与进度

| 编号 | 目标文件 | 基线体量 | 核心病灶 | 状态 | 目标体量 / 产出 |
|------|----------|----------|----------|------|-----------------|
| T0-1 | `src/components/jav-library/PlayerPage.vue` | 3,927 行（`<script setup>` 3,359 行，51 `ref`、54 `computed`、15 `watch`、51 顶层 `let`、130 函数） | God Component：播放会话/HLS 恢复、时钟对账、萃取与剪辑轮询、FPS/诊断统计、快捷键、移动端触控手势、原生拉起全堆在一个文件 | done | **1,470 行**（-2,457 行 / -62.6%）+ 8 个专注 composable（见 [PlayerPage 拆分方案](2026-12-23-player-page-refactor-plan.md)） |
| T0-2 | `backend/internal/server/server.go` | 4,280 行（`Handler` 64 字段、`handlePatchSettings` 750 行、`handleImportMovies` 288 行、`Routes()` 219 行、`buildSettingsDTO` 187 行） | HTTP 路由与设置 PATCH 单体爆炸，碎片化单方法 Settings Controller 过多 | done | **564 行**（-3,716 行 / -86.8%），拆分出 8 个同包文件：`ports.go`(269)、`settings_handlers.go`(1,220，已拆解 `handlePatchSettings`)、`movie_library_handlers.go`(707)、`actor_handlers.go`(200)、`playback_handlers.go`(388)、`movie_import_handlers.go`(571)、`library_paths_handlers.go`(363)、`provider_proxy_handlers.go`(235) |
| T0-3 | `src/components/jav-library/SettingsPage.vue` | 2,373 行（`<script setup>` 1,924 行、120 `ref`/`computed`、78 函数） | 假拆分：状态与请求仍全部集中父组件再 prop drilling 到 18 个 `Settings*Section.vue` | done | **873 行**（-1,500 行 / -63.2%，清理 131 行死注释）+ 5 个专注 composable：`use-settings-proxy.ts`(434)、`use-settings-metadata.ts`(436)、`use-settings-library-paths.ts`(459)、`use-settings-curated-and-overview.ts`(303)、`use-settings-general-toggles.ts`(210) |
| T0-4 | `src/services/contracts/library-service.ts` + `src/services/adapters/web/web-library-service.ts` + `src/services/adapters/mock/mock-library-service.ts` | 合计 4,288 行（347 + 1,614 + 2,327，单接口 110 方法） | 全领域服务方法塞在同一接口与两个巨型实现类，前端改动高频冲突点 | done | 入口门面合计 **145 行**（-4,143 行 / -96.6%）：`library-service.ts` **347 → 32 行**（+ 7 个域子契约 `src/services/contracts/library/*.ts`）、`web-library-service.ts` **1,614 → 63 行**（+ 8 个域模块 `src/services/adapters/web/library/*.ts`）、`mock-library-service.ts` **2,327 → 50 行**（+ 9 个域模块 `src/services/adapters/mock/library/*.ts`） |

---

## 三、执行节奏与约束

- **先完成 T0-1 并交回规划审查**，通过后再规划和实施 T0-2，以此类推，避免无评审大范围改动。
- **纯重构，零行为变更**：不改模板 DOM/类名/事件契约，不改 props/emits/`defineExpose`，不改 API 路由或配置格式。
- **保持卸载时序与测试 mock 边界兼容**。
- **最小修改单元提交**：每拆出一个独立切片并跑通对应测试 + 类型检查 + 局部 ESLint 后立即提交。

---

## 四、合入 `master` 前的完整 CI 门禁清单

全部 T0 治理项完成后，按仓库统一命令验证全绿：

- [x] `pnpm typecheck`
- [x] `pnpm lint`
- [x] `NODE_OPTIONS=--no-experimental-webstorage pnpm test`（343/343 文件，1,906/1,906 用例全绿；另提交 `c53d3d18` 对齐 2 处既有过期测试断言/桩路由）
- [x] `pnpm test:electron`（25 passed / 4 skipped，181 passed / 9 skipped）
- [x] `pnpm test:e2e`（92/92 用例全绿）
- [x] `cd backend && go test ./... && go vet ./...`（含 `CGO_ENABLED=0 go test -tags release,headless` 关键包全绿）
- [x] `VITE_USE_WEB_API=true pnpm build`（生产构建与 bundle policy 通过）
- [ ] 对应 GitHub Actions CI 全绿（推送与 PR 由用户明确指令触发）
