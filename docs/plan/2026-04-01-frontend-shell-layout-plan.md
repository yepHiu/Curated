# Curated Frontend Shell Layout Plan

## Goal

Align the app shell with the sidebar-plus-workspace distribution used by shadcn-vue dashboard blocks while keeping Curated's existing theme tokens, route structure, and page-level behavior intact.

## Implementation Summary

- Treat `src/layouts/AppShell.vue` as the single global shell entrypoint for layout changes.
- Keep the two-column model, but make it read as a fixed navigation rail plus a full workspace panel instead of a page card nested inside another card.
- Preserve mobile drawer behavior and all existing routing/search/state logic.
- Limit page-level adaptation to spacing and rhythm adjustments in the library browse workspace.

## Planned Changes

- `AppShell.vue`
  - Increase desktop sidebar width to roughly 304px and keep the compact rail aligned with the expanded shell rhythm.
  - Reduce outer shell padding and right-panel card emphasis.
  - Split the right side into a stable toolbar band and a dedicated content canvas with independent overflow handling.
  - Slightly widen the header search lane to better match the reference layout proportions.
- `AppSidebar.vue`
  - Tighten the outer container padding and corner treatment so it reads more like a persistent navigation surface.
  - Keep internal scrolling, status panel, and settings entry unchanged in behavior.
- `LibraryPage.vue`
  - Reduce top-level gaps and tighten the relationship between tabs/actions and the main browse area.
  - Keep virtualized content behavior and batch actions unchanged.

## Validation

- Verify desktop expand/collapse transitions and independent content scrolling.
- Verify mobile drawer open/close behavior and header wrapping.
- Check `library`, `actors`, `history`, `curated-frames`, `detail`, `player`, and `settings` under the new shell.
- Run `pnpm build` to catch template/type regressions.

## Notes

- This document records the layout implementation intent required by the workspace rules for plan-style changes.
- Visual parity is limited to spatial distribution only; no theme or brand styling should be copied from the reference block.

## 2026-04-11 Update: Container Removal Direction

The selected direction is **Option A: Split Shell** from
`docs/plan/2026-04-11-shell-container-removal-prototype.html`.

**Goal:** remove the "large rounded container wrapping the sidebar and content area" impression and make the app read as a shadcn-style sidebar plus workspace shell.

**Architecture:** keep `AppShell.vue` as the global shell owner. The desktop grid should directly contain `AppSidebar` and the right workspace. `AppSidebar.vue` should read as a persistent navigation surface instead of an independent card, while mobile drawer behavior can keep its overlay/surface treatment.

**Implementation steps:**

1. Add a shell structure test in `src/layouts/AppShell.test.ts` that asserts the desktop shell uses a full-height split layout and no longer relies on the previous rounded right-panel container class.
2. Update `src/layouts/AppShell.vue` so the shell grid has no outer card gap on desktop, the sidebar column owns the right divider, and the right workspace is a plain flex column with a toolbar border and content scroll area.
3. Update `src/components/jav-library/AppSidebar.vue` so the root aside drops its card border/radius and uses sidebar surface tokens suitable for a fixed rail.
4. Run the targeted AppShell test, then run `pnpm typecheck` and `pnpm build` if the targeted test passes.

**Non-goals:**

- Do not redesign page-level movie cards, settings cards, dialogs, or player HUD.
- Do not change route/search behavior, drawer behavior, or backend status behavior.
- Do not introduce new color tokens; keep existing semantic Tailwind/shadcn-vue tokens.

## 2026-12-15 影片顶栏与聚焦搜索

- 壳层负责顶栏位置，影片、FC2、收藏列表负责排序、筛选、书签和批量操作的状态。沿用 `LibrarySavedViewsControls`，首屏直接展示海报。筛选、排序、批量管理和书签以无描边图标并入顶栏右侧操作组，位于「添加媒体」右侧。窄屏换行时四个图标保持同排，触控区至少 44px。
- 2026-12-16 回收站改用同一顶栏，仅显示批量管理图标和分隔线。进入批量模式后，顶栏提供全选当前可见和退出，底部浮条保留恢复和彻底删除。
- 首页和影片浏览页在侧栏按钮旁放置圆形搜索入口。复用 Dialog、Input 和玻璃表面，输入期间保留当前页面，方向键选择、回车打开、Esc 取消。其他媒体和演员列表保留专用搜索。
- 搜索中心使用同一个 Dialog 管理焦点和退出。上方长胶囊固定位置，下方同宽的圆角结果面板独立滚动。两块各自使用玻璃表面，中间露出遮罩后的页面。空输入只显示胶囊，加载与错误信息归入下方。
- 从 `useLibraryService()` 的影片缓存匹配番号系列、影片、演员、元数据和用户标签。首页覆盖两个影片类别，分类浏览沿用当前范围。完整番号优先展示具体影片，系列按前缀精确进入列表，已应用的查询可清除并可保存到书签。
- 处理初始输入、加载、无匹配、读取失败和窄屏，不改变解锁、播放或数据接口。验证列表与播放队列一致性、对话框焦点、路由切换和滚动遮罩。
