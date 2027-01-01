# Actor Page and Actor Tag Visibility Plan

状态：verified（本地源码与自动化测试，未发布）

关联需求：REQ-0095 · 2027-01-01 · PRD 状态 `verified`

## REQ-0095 演员个人标签与写真模特关联

用户希望按自己的分类找演员，也希望在不同作品中认出同一个人。影片库的演员档案是人物主信息。演员个人标签归这个人所有，作品保留各自的原始署名。本节取代下文历史方案中暂时隐藏演员标签的决定。

### 实施前的基础

- 演员库已保留个人标签存储、编辑接口和单个标签精确筛选能力。当时演员卡和列表没有对应入口。MCP 的 `actors_list`、`actors_get` 可读，`actors_update` 可受控写入并生成快照。手动编辑走独立写入路径，仍需覆盖其历史与恢复。
- [REQ-0082](2026-10-17-book-ai-metadata.md) 已让内置 AI 参考演员名和别名。写真详情根据已确认的模特署名实时查找唯一演员，短名和歧义名会跳过。当时没有保存模特与演员之间的身份关系，外部 AI 只填姓名也可能漏掉关联。

### 演员个人标签

1. **看标签、找演员**。方形人像墙只显示头像、姓名和影片数，紧凑名录额外展示个人标签。两种布局都能使用类似影片页的标签筛选工具。紧凑名录中点击卡片标签直接追加筛选，保留已有条件，重复点击不取消。批量选择时禁用卡片标签按钮。演员资料卡复用影片详情的个人标签样式。点击标签文字进入按该标签筛选的演员库，点击 × 立即移除当前演员的该标签，支持在变更历史中恢复。用户能添加和移除标签，已有标签继续可用。筛选作用于整个演员库，可与姓名搜索一起使用。本次仅在演员库提供演员个人标签筛选。
2. **由用户维护**。沿用影片用户标签的使用方式。用户可亲自设置，也可授权外部 AI 通过 MCP 读取和代为设置。刮削、影片题材、作品标签和 AI 识别结果都不会自动成为演员个人标签。
3. **查历史、恢复误改**。手动与 MCP 的标签变更都受快照保护。按演员查看何时、通过哪个入口增删了哪些标签，能恢复到选定的历史状态，并在卡片和筛选中看到恢复结果。恢复标签不应同时改动演员其他资料或作品署名。

### 写真模特关联与演员详情

以影片库演员为主档案，关联对象是写真中的每一条模特署名。漫画库不参与关联，摄影师也不按模特处理。

- **新填写的署名**。内置 AI 和通过 MCP 写入的外部 AI 在填写模特信息前先查演员主名与别名。按演员身份去重后，唯一匹配的署名在保存时直接关联，无需另行确认。保留写真资料原有的保存流程。无匹配或匹配到多人时保留原署名，暂不关联，不自动创建演员。
- **已填写的署名**。用户可批量检查已有写真，包括此前由外部 AI 填写的模特。按相同规则逐人补齐缺失的关联，不覆盖已有关系。重复执行不产生重复关联。多人写真中某个署名存在歧义，不影响其他人的匹配。
- **关联后的展示**。保存署名所对应的 `actorId`，保留原署名及其写真筛选能力。写真可打开对应演员档案，演员详情页同时展示参演影片和已关联的写真集，点击可进入对应作品。演员改名后关联仍有效，合并时关系随保留的演员档案迁移。
- **快照与回退**。自动关联、批量补关联及后续人工关联、改绑或解除都记录变更来源、时间和前后关系。支持查看历史并恢复到指定状态，包括恢复为未关联。回退后写真和演员详情同步反映结果，不改动原署名、演员标签或其他模特的关系。

### 验收示例

一册旧写真中，「小岚」是演员「林岚」的唯一别名，「阿星」对应两位演员。批量检查后，「小岚」自动关联到「林岚」，「阿星」保留原署名且未关联。「林岚」详情页能同时看到参演影片和这册写真。再次检查不会重复显示。回退本次关联后，这册写真从「林岚」详情页移除，原署名、参演影片及个人标签保持不变。

### 实施记录及边界

- `99c50da2` 增加迁移 0083、服务端接口、MCP 和内置 AI 写入、演员合并处理与回退。保留旧演员标签。历史写真由本机「检查并关联」分批补齐，每批最多 100 册。姓名以完整规范化主名和别名为准，取消旧的三字符门槛。
- `a89a7a27` 接入 Web 与 Mock、三语界面、卡片、演员筛选、相关写真和单条关联管理。多选为同时满足。按验收反馈，仅紧凑名录的演员卡显示前两个标签及溢出数量。`0708ff9d` 更新控件画板。操作见[使用手册](../guide.md#actor-tags-and-photo-links)。
- 历史按需分页，每页 50 条，当前不自动过期。快照与写入同事务提交，恢复校验版本。批量检查产生的关联可逐条回退，暂未提供整批撤销。主动解除或回退为未关联后，后续自动检查跳过该署名。已被合并的演员身份不会因恢复旧关联而重建。移除署名时旧关联暂停展示，恢复署名后可继续复用。

### 本地验证

- 在 `backend/` 运行 `go test ./...` 通过。临时 SQLite 与 HTTP 测试覆盖主名、别名、重名、短名、多人、MCP、合并、历史、旧版本冲突、批量补齐、去重、回退和本机管理限制。
- 根目录 `NODE_OPTIONS=--no-experimental-webstorage pnpm test` 全部 2,011 项通过。`VITE_USE_WEB_API=true pnpm build`、改动源码 ESLint 及 `pnpm audit:control-board` 通过。构建保留两项累计体积提醒，使用同版本依赖对照，首屏 JS gzip 由 262.90 kB 增至 264.66 kB。
- Chromium 下 `tests/e2e/actor-curation.spec.ts` 三项和 `tests/e2e/control-board.spec.ts` 十三项通过。演员专项使用 Mock，覆盖标签跨刷新、组合筛选、回退、历史写真补关联、进入作品及窄屏手动改绑与解除。未对个人资料库执行批量写入，未连接真实外部 AI 或打包桌面端验收。

---

## Background

The actor tag system exists in the backend, service contract, mock adapter, and UI. Current user feedback is that actor-specific tags have low day-to-day value, while actor profile and actor filmography deserve a stronger dedicated experience.

The preferred direction is to hide actor tag UI first, without deleting backend storage or API behavior. This keeps existing data recoverable and avoids unnecessary backend churn.

## Requirements Summary

- Hide actor user tags from actor-facing UI for now.
- Keep backend actor tag endpoints, DTO fields, database tables, and service methods intact unless a future cleanup explicitly targets them.
- Remove or hide tag editing and tag-filter affordances from actor cards and actor profile cards.
- Avoid showing actor tags in the actor profile card that appears above actor-filtered movie lists.
- Improve actor library cards visually, especially by making actor avatars larger and less cramped.
- Avoid relying on the general Library page actor filter as the long-term actor filmography experience.
- Introduce, in a later slice, a dedicated actor detail route that presents actor information first and that actor's movies below it.
- Keep actor filmography paginated or independently scoped, rather than merely adding another filter control to the all-movies page.

## Current Implementation Notes

- `src/components/jav-library/ActorsPage.vue` currently supports `actorTag` route query, active actor-tag filter banners, and passes tag suggestions/events to actor cards.
- `src/components/jav-library/ActorLibraryCard.vue` currently renders actor user tags, supports adding/removing them, and clicking a tag filters the actor library.
- `src/components/jav-library/ActorLibraryCard.vue` currently uses a small `size-12` square avatar. Actor portraits feel too small and visually cramped in the current card.
- `src/components/jav-library/ActorProfileCard.vue` currently renders actor user tags on the profile card shown in actor-filtered Library views, and supports editing/removing/filtering those tags.
- `src/views/LibraryView.vue` currently resolves `actor=` or exact actor search into an actor profile card plus a filtered version of the main movie grid.
- `src/api/types.ts`, `src/api/endpoints.ts`, `src/services/contracts/library-service.ts`, and the Web/Mock adapters expose actor tag methods and fields; these should stay in place for this change.

## Recommended Approach

### Phase 1: Hide Actor Tags in the UI

This is the first implementation slice.

- Remove actor tag display, add/remove controls, suggestion dropdowns, and tag-filter click actions from `ActorLibraryCard`.
- Remove actor tag display and editing controls from `ActorProfileCard`.
- Remove `actorTag` filter banner and actor-tag event handling from `ActorsPage`.
- Use the space freed by actor-tag controls to improve `ActorLibraryCard` visual hierarchy.
- Enlarge actor avatars from the current small square treatment to a more portrait-forward treatment. Recommended direction: a compact card with a larger rounded portrait area, enough to recognize the actor without turning the actor library into a huge hero grid.
- Keep cards dense enough for browsing: do not create oversized marketing-style cards, nested cards, or large decorative footers.
- Keep actor list search (`actorsQ`) as-is. Backend may still include tags in search until a later decision, but the UI should no longer promote actor tags.
- Keep service methods such as `patchActorUserTags` and DTO fields such as `userTags` untouched.
- Update tests so they assert tags are not rendered in actor cards/profile cards, and that the actor card keeps the avatar visible with the expected image/fallback behavior.
- Leave locale keys in place for now unless they become directly unused by lint or tests. This keeps rollback cheap.

Trade-off: this is conservative and reversible. Some hidden backend behavior remains, but it avoids risky migrations and large API cleanup.

#### Actor Card Visual Options

Recommended: **larger portrait-led compact card**.

- Replace the current tiny square avatar emphasis with a larger portrait block, likely around `size-20` to `size-24` visually on desktop while staying responsive on mobile.
- Keep actor name and movie count close to the portrait, with clear line-clamp behavior.
- Use existing theme tokens, `Avatar`, `Card`, and restrained borders/shadows.
- This is the best balance between recognizability and browse density.

Alternative A: **simple square avatar upscale**.

- Increase `size-12` to `size-16` or `size-20` while keeping the current horizontal header layout.
- Lowest implementation risk, but less improvement for portrait photos because the crop still feels cramped.

Alternative B: **large top media tile**.

- Put a large image area across the card top, with actor name/count below.
- Strongest visual impact, but it reduces browsing density and may make the actor page feel too much like a promotional gallery.

The preferred first pass is the recommended portrait-led compact card, then validate with desktop and mobile screenshots.

### Phase 2: Add Dedicated Actor Detail Page

This is the current implementation slice. The product decision is to stop treating actor filmography as a thin `library?actor=...` filter wrapper. The new route should make the actor the page subject, with that actor's movies presented as page content below the actor profile.

- Add a route such as `/actors/:name` or `/actor/:name` with a stable encoded actor name.
- Make actor cards navigate to this actor detail page instead of pushing to `library?actor=...`.
- Render actor information at the top using the existing actor profile loading/scrape logic from `ActorProfileCard`, preferably extracted into a composable or smaller profile component to avoid duplicating fetch/poll behavior.
- Render that actor's movies below the profile in a page-owned movie section.
- Keep detail/player navigation browse context actor-aware so returning from detail/player lands back on the actor page, not the generic Library page.
- Decide whether the first version can use already-loaded `libraryService.movies` filtered by actor, or whether it should call the backend movie list with `actor=` and pagination. The product direction prefers an independently scoped actor page; backend pagination can be a follow-up if the current service contract does not already expose list pagination cleanly.

Trade-off: reusing the existing movie grid is efficient, but the route, page layout, and navigation state should be actor-page specific so it does not feel like a thin Library filter wrapper.

#### Phase 2 Implementation Plan

**Goal:** build an actor-owned detail route now, while keeping backend changes out of scope.

**Architecture:** add a child route under the existing actor namespace, `actors/:actorName`, backed by a new `ActorDetailView` and `ActorDetailPage`. The actor page can reuse `ActorProfileCard` for the profile area and `VirtualMovieMasonry` for the movie grid, but it should own its own route state, title, empty state, and navigation rather than mounting `LibraryView`.

**Files:**

- Modify `src/router/index.ts` to add `name: "actor-detail"` at `path: "actors/:actorName"`.
- Modify `src/components/jav-library/ActorLibraryCard.vue` so the card click pushes `actor-detail` with `actorName`.
- Create `src/views/ActorDetailView.vue` as the route wrapper that reads and decodes the route param.
- Create `src/components/jav-library/ActorDetailPage.vue` to render profile, movie section, empty state, and movie interactions.
- Add focused tests for `ActorLibraryCard`, router registration, and `ActorDetailPage`.
- Update this plan document as the durable reminder that backend actor-movie endpoints remain a later option.

**TDD checkpoints:**

1. Add a failing `ActorLibraryCard` test that expects actor card clicks to navigate to `actor-detail`.
2. Add a failing router test that resolves `/actors/Mina%20Kaze` to `actor-detail`.
3. Add a failing `ActorDetailPage` test that filters movies by exact actor and passes them to `VirtualMovieMasonry`.
4. Implement the route, card navigation, view wrapper, and page component minimally.
5. Verify focused tests, then run `pnpm typecheck`, `pnpm lint`, and browser QA on desktop and mobile.

**First-version behavior:**

- Actor cards open `/actors/<encoded actor name>`.
- Actor detail pages show actor profile first.
- The filmography section below shows only movies whose `actors` include that exact actor name.
- The first version reuses the already-loaded service movie cache, matching current frontend data boundaries and avoiding backend churn.
- Movie detail/player buttons from this page may initially use existing detail/player routes; actor-specific return routing can be refined as a follow-up if the current navigation intent helpers require broader changes.

**Not in this slice:**

- No backend route changes.
- No actor tag cleanup.
- No new filter drawer or reuse of the entire Library page.
- No batch management on the actor filmography page in the first pass.

### Phase 3: Optional Backend/API Cleanup

This is explicitly not part of the initial change.

- If actor tags stay unused for a while, decide whether to deprecate UI-only, API-only, or database-level support.
- Remove actor tag query support only after confirming there is no need to recover existing actor tag data.
- Update `project-facts.mdc`, `API.md`, `CLAUDE.md`, and public docs only if backend/API behavior changes.

### Phase 3: Optional Dedicated Actor-Movie Backend API

This is recorded as a future reminder, not current scope.

- Add an explicit backend endpoint such as `GET /api/library/actors/{name}/movies` or `GET /api/library/actors/movies?name=...`.
- Return a paged movie response with actor-specific totals, limit, offset, and sort options.
- Let the frontend actor detail page load filmography independently from the global movie cache.
- Keep the existing `GET /api/library/movies?actor=...` behavior for compatibility until callers migrate.
- Revisit docs (`project-facts.mdc`, `API.md`, `CLAUDE.md`, README API summaries) only when this backend contract is actually introduced.

## Open Decision

The main implementation decision before Phase 2 is route shape:

- Recommended: `/actors/:name` reuses the existing actor namespace and reads as a detail child of the actor library.
- Alternative: `/actor/:name` is singular and semantically precise, but adds a new top-level route family.

## Acceptance Criteria

### Phase 1

- Actor library cards no longer show actor tags or tag edit controls.
- Actor library cards have visibly larger, better-proportioned actor portraits than the current `size-12` avatar.
- Actor cards remain compact and scannable across mobile and desktop grids.
- Actor profile cards no longer show actor tags or tag edit controls.
- Actor library no longer exposes actor-tag filtering UI.
- Existing backend actor tag APIs remain untouched.
- Existing movie user tags and metadata tags are unaffected.
- Unit tests cover that actor tags are hidden from actor UI.

### Phase 2

- Clicking an actor opens a dedicated actor detail page.
- The actor detail page shows actor identity/profile information and the actor's movies below it.
- The route is shareable and reload-safe.
- Detail/player navigation from actor filmography preserves an actor-page return path.
- The page does not present itself as just the generic all-movies page with an actor filter.

## Verification Plan

- Run focused component tests for `ActorLibraryCard`, `ActorProfileCard`, `ActorsPage`, and new actor detail components.
- For the actor card visual refresh, verify rendered desktop and mobile screenshots: portraits should not look tiny, names/counts should not overlap, and fallback initials should still look intentional.
- Run router/navigation tests for the new actor route and browse-return behavior.
- Run `pnpm typecheck`.
- Run `pnpm lint`.
- Run focused Vitest tests first, then broader `pnpm test` if route/navigation behavior changes.

## 2026-10-01：演员详情页萃取帧

- 影片列表之后增加演员的萃取帧区块；演员资料卡的「萃取帧」按钮滚动到该区域并移入焦点，支持减少动态效果偏好。
- `VirtualMovieMasonry` 增加 footer slot，直接使用虚拟滚动器的 after slot，保持影片与帧区块在同一滚动容器内。无影片时，空状态之后仍显示帧区块。
- 将影片专用区块重命名为通用 `CuratedFramesSection`，复用现有 `actor` / `movieId` 筛选与每页 12 张的分页。无有效范围时不请求全库。
- 演员范围使用解析后的规范名称；别名跳转及合并后更新范围。复用 `CuratedFrameCard` / `CuratedFrameDetailDialog`，演员范围传入演员上下文，保留导出归属；影片详情页行为保持原样。
- 新增中英日演员空状态，无新增 API、配置或数据库迁移。
- 验证：演员页、通用帧区块、虚拟网格、影片详情和词典共 33 项测试通过；类型检查与相关 ESLint 通过。浏览器使用拦截请求的合成帧验证按钮滚动/焦点、演员筛选、12→13 分页、共享弹窗；真实空帧库状态已检查，未写入真实资料库。
- 浏览器截图保存在 `.workspace/actor-frames-desktop.png` 和 `.workspace/actor-frames-mobile.png`，未运行完整 display scaling 套件。

### 后续调整：资料卡随内容滚动

- 将演员资料卡与影片标题放入 `VirtualMovieMasonry` 现有 header slot，与影片、萃取帧共用滚动区域，释放窄屏浏览空间；空影片状态也沿用此结构。
- 保留滚动位置恢复和萃取帧跳转。相关 11 项测试、类型检查、局部 ESLint 通过；浏览器在 375px / 1440px 宽度确认资料卡随滚动移动，跳转焦点正常。未运行完整 display scaling 套件。

### 后续调整：萃取帧平铺

- 演员页启用通用帧区块的 `unframed` 展示，去掉大卡片背景、边框和内边距，保留标题、数量和跳转焦点。
- 直接复用萃取帧页面的 `CuratedFrameGrid` 响应式网格与大图弹窗；影片详情仍使用原卡片外观。
- 相关 14 项测试、类型检查与局部 ESLint 通过。浏览器合成帧验证 375px 双列、1440px 五列，无横向溢出，点击可打开大图。

### 后续调整：滚动条靠右边缘

- 演员页外层不再设置页面 padding，将相同的响应式间距移入虚拟列表的滚动容器，滚动条与工作区右边缘对齐；有影片和空状态沿用同一设置。
- 演员卡操作区限制最大宽度，窄屏按钮正常换行，避免横向溢出。
- 浏览器在 375px / 1440px 验证滚动容器右边缘与工作区一致，保留 16px / 28px 内容内边距，无横向滚动；萃取帧跳转正常。演员页及虚拟列表 11 项测试、类型检查与相关 ESLint 通过。

## 2026-12-15 演员库列表布局提案（待评审）

建议先做**方形人像墙**。浏览时先看脸，再用姓名和入库数确认。如果经常按名字查找，或库中大量演员缺少照片，可以再提供**紧凑名录**。两者沿用同一份列表数据和详情入口。本次只比较布局，未修改产品。

### 空间花在哪里

按 16 px 根字号计算，`ActorsPage.vue` 的网格列宽为 148–152 px，间距 16 px，剩余空间平分到两侧。`ActorLibraryCard.vue` 已经用了 96 px 方头像，但外层仍有边框、内边距，姓名和「入库 12 部」分两行居中。单行姓名时，头像只占约 152 × 183 px 卡片面积的三分之一。直接缩小整张卡还会损失辨识度。

以扣除侧栏、页头和内边距后 **1200 × 650 px** 的网格为例，按单行姓名、默认字号、完整可见行估算。实际结果随窗口宽度、缩放和换行变化。

| 布局 | 头像边长 | 列 × 行 | 完整可见人数 | 适合的场景 |
| --- | ---: | ---: | ---: | --- |
| 现有卡片 | 96 px | 7 × 3 | 21 | 对照基准 |
| 方形人像墙 | 约 123 px | 9 × 4 | 36 | 看脸找人、随手浏览 |
| 紧凑名录 | 56 px | 5 × 9 | 45 | 已知姓名、长名字较多、缺少头像 |

### 默认布局

- 去掉头像外的卡片底色、阴影和内边距。方图铺满列宽，圆角约 10 px。图片下方留 6 px，左侧为 14 px 姓名，右侧为 12 px 次要文字「12 部」，行高 20 px。照片里不叠字，避免浅色背景或下巴与文字冲突。
- 按网格可用宽度分列。桌面以 `repeat(auto-fill, minmax(120px, 1fr))` 起步，列距 12 px、行距 14 px。可用宽度低于 430 px 时，最小列宽 100 px、列距 8 px，达到 316 px 就能容纳三列。少量搜索结果保留空列，避免单人头像撑满整行。
- 姓名优先，数量不折行。长名省略时，悬停和键盘聚焦可查看全名，整块入口的无障碍名称保留全名和完整入库数。触屏轻点直接进详情。缺图或加载失败沿用姓名缩写和主题弱底色，不改变尺寸。
- 标题旁显示接口返回的 `total`，搜索时表示匹配人数。移除重复说明，保留现有搜索入口。右侧可以提供按入库数或姓名排序，默认沿用 `movieCount`。排序应覆盖全部匹配结果，切换时从第一页加载，滚动恢复键区分查询和排序。

### 可选的紧凑名录

以 212 px 为最小列宽，列距 16 px。每行高 64 px，行距 8 px，左侧放 56 px 头像，右侧依次显示姓名和入库数。窄屏自然收成单列。切换视图时保留查询和排序，尽量让原先首个可见演员留在视野内。首版可以只交付人像墙，避免提前增加常驻控件。

### 落地时验证

复用 `ActorListItemDTO` 的姓名、头像和入库数，不逐人加载详情或影片封面。保留 `actorsQ`、每批 48 人的自动续载、详情返回位置和隐藏演员标签的决定。用真实库抽查低清小图、偏离中心的脸、连续缺图、中英日长名和三位数计数，在窄屏与桌面缩放下确认焦点、首屏密度、续载和返回行为。对照稿使用虚构数据，不能据此判断真实头像清晰度。

## 2026-12-16 演员库双布局与排序（已在源码实现）

本节取代上一节关于首版只做一种布局的建议。演员库在同一页提供「方形人像墙」和「紧凑名录」，可用左右分段按钮或键盘方向键切换。小屏保留图标和可访问名称。两种布局都可以点击进入详情。

- 直接打开 `/actors` 时默认显示人像墙，按入库影片数降序，同数按姓名升序。顶栏排序菜单可选按姓名升序。使用现有 `listActors` 的 `movieCount`、`name` 排序和每次 48 人的分页，后端或 Mock 在分页前排序，姓名顺序沿用各自的比较规则。
- `actorView=compact` 和 `actorSort=name` 记录非默认选择，切换时保留 `actorsQ`，刷新和从详情返回可恢复选择。布局调整复用已加载的演员，必要时继续加载。变更搜索或排序从第一页开始，忽略旧查询的迟到响应。没有增加服务端接口或配置项。
- 相关 6 个测试文件共 59 项测试、类型检查和相关 ESLint 通过。Chrome 使用 Mock 与合成头像数据验证两种布局、排序、键盘切换、详情返回和分页。检查了 320 至 2560 px 的 10 组窗口及多种 DPR，无横向溢出，并抽查中英日和明暗主题。未覆盖真实库、Safari、Windows 或手动浏览器缩放。一次在详情路由刚切换时立即后退，`vue-virtual-scroller` 在详情页卸载后读取空元素的 `scrollTop` 报错，等详情渲染后返回通过。本次未改动详情虚拟滚动组件。

### 同日调整：与影片页共用顶栏

演员库将排序和左右布局图标放入 `AppShell` 右侧工具组，短竖线右侧保持全局操作。正文移除可见的标题与人数行，保留读屏标题和匹配人数。网格沿用页面边距，滚动时操作仍可用。进入演员详情后卸载列表操作。Chrome 在 10 组窗口复查两种布局、首行避让与左右边距。相关 61 项单元测试、14 项顶栏与搜索端到端测试、类型检查和局部 ESLint 通过。
