# REQ-0094 · Curated UI 控件画板

产品需求文档 · 2026-12-28 · 需求已定义，尚未开发。优先级、进度及版本以[需求台账](../prd/requirements.csv)为准。

## 1. 背景与目标

做新功能时，提需求的人往往记得某个按钮或弹窗的样子，却说不清它在哪个页面、用的哪种样式。开发者和 Agent 只能凭描述寻找参照，验收时才发现圆角、字号或交互状态有差异。控件越多，重复实现和事后微调的代价越高。

**在测试环境中单击「控件画板」，即可在同一张可缩放的大画板上查看当前版本所有已实现的 UI 控件及其名称。提需求时能准确指向一个样例，交付时能回到同一个样例核对。**

| 使用者 | 要完成的任务 | 成功标志 |
| --- | --- | --- |
| 产品、设计 | 先看同类控件，再选定新功能的样式 | 无需知道源码名或重现原业务流程，就能找到并分享指定样例 |
| 开发者、Agent | 根据引用找到已有实现，判断哪些部分可以直接复用 | 能区分基础样式和页面局部改动，能定位到对应源码 |
| 测试、验收人员 | 集中检查样式、交互和覆盖情况 | 能并排对比差异，复现指定状态，区分漏收录、渲染失败与样式问题 |

## 2. 现状与入口

现有[测量控件](2026-09-26-debug-tools-dialog.md)可以在业务页面选中元素，读取尺寸、边距和字号。它依赖当前页面已经显示目标元素。[Figma 设计稿](2026-09-05-curated-figma-project-design.md)记录了制作时的界面。画板补足跨页面查找、同类对照和引用当前代码实现的能力。

- 拟在测试版主界面右下角「测量控件」旁提供独立的 **「控件画板」** 按钮。单击打开铺满内容区的画板，无需先进入设置、展开 Debug 弹窗或输入地址。关闭后回到原页面，保留筛选、滚动位置和焦点。
- 沿用 [AppShell](../../src/layouts/AppShell.vue) 的测量工具可用范围。Web 开发环境（Mock 与 Web API）、Desktop 热更新版和预编译测试版（`desktop-test`）均可进入。现有测量工具及其快捷键保持可用。
- 正式 Web 和 Desktop 无入口，通过直接地址或复制的引用也不能打开画板。

## 3. 什么算「所有控件」

以当前版本中 Curated 自行实现或定制的可见 UI 为准。**按可辨认的外观、用途和交互收录**。同款按钮在十个页面使用，只需一个样例并列出使用位置。若其中一处改变圆角、尺寸、图标布局或行为，则该差异要能单独查看和引用。即使只在一个页面出现，也不能漏掉。

| 分区 | 必须覆盖的内容 | 检查重点 |
| --- | --- | --- |
| 文字、字符与图标 | 标题、正文、说明、按钮文字、数值、快捷键、项目使用的图标与符号 | 对照中英日混排、数字、标点、全半角、缺省符号和长文本，显示字号、字重、行高及字形差异 |
| 颜色与表面 | 实际使用的语义色、边框、圆角、阴影、玻璃材质、选中和焦点样式 | 标明样式名和用途，在实际使用的背景上比较浅色与深色效果 |
| 基础控件 | 按钮、输入框、选择器、复选框、开关、滑块、标签、卡片、选项卡、滚动条等 | 覆盖各自已实现的变体、尺寸、图文组合和可交互状态 |
| 浮层与反馈 | 对话框、抽屉、下拉与右键菜单、气泡提示、通知、进度、骨架、空态和错误提示 | 同时看到打开后的外观和触发方式，能检查遮罩、层级、焦点与关闭行为 |
| 业务组合与局部样式 | 导航、筛选栏、影片卡片、设置项、确认弹窗、任务行、阅读器与播放控制栏、Desktop 专用控件等 | 保留真实组合、容器宽度、内容密度与局部覆盖，标注所属页面和适用平台 |

范围包括主界面、页面内联控件、连接页与独立播放器等应用自绘界面。宿主专属样例在总览中保留名称、来源和可见预览，标明实测平台及验证入口。当前环境无法操作的状态须说明原因，待对应环境实测。系统自行绘制的窗口边框、文件选择器等不计入。字符按实际排版样式和代表性字形收录，无需穷举字库中的每个码位。

### 3.1 单一实现与一对一可回溯

画板展示的控件与业务页面运行的必须是**同一份代码实现**（同一组件、变体定义、样式类或 token）。业务修改后画板自动同步反映变化，保证控件从设计选型、代码复用到验收核对**一对一可回溯**，禁止在画板侧另画一份拷贝。

以下四类变相副本均禁止出现：

1. **局部样式覆盖**：禁止在画板侧复制带局部类名、圆角或间距覆盖的控件代码。局部变体须由业务与画板共同引用同一处定义，或在画板中直接挂载真实业务组件实例呈现与定位。
2. **依赖全局状态的业务组件**：禁止因组件依赖全局状态、接口或轮询而在画板侧另写静态假模板。须直接挂载真实组件（或其唯一的展示实现），仅通过脱敏演示数据或隔离上下文驱动。
3. **浮层与弹窗**：禁止手写仿制弹窗外壳、遮罩或菜单 DOM 冒充展开预览。静态展开态与「试用」态都必须使用真实浮层组件本身（由画板提供受控宿主约束遮罩与定位范围）。
4. **页面内联控件**：对散落在单个页面模板里的独立控件或局部样式，画板不得照抄一份模板。确认为需要收录和复用的项，须先在产品代码侧收敛为唯一可引用的实现，再由业务页与画板共同消费。

## 4. 画板如何使用

### 4.1 从全局浏览到逐项检查

1. **打开即见全貌。** 同一张连续的二维画板按分区排布，分区内同类控件相邻，同一控件的不同变体和尺寸对齐排列。首次进入就能看到分区标题和成组实物，无需逐项点击目录才能看到样例。
2. **每个样例始终显示名称。** 名称放在样例外侧，包含人能读懂的名称和区分同组样例所需的变体、尺寸或状态。图标按钮、空白输入框、禁用项、字符和弹窗内部的独立控件也能辨认。标注不占用控件内部空间，不遮挡实物或改变点击区域。
3. **可以平移、缩放和定位。** 拖动画板空白处平移，支持触控板和可点击的缩放操作。提供「查看全貌」「定位到分区」「恢复 100%」。缩小时保留分区层级，定位到样例后名称可读。100% 时按实际 CSS 尺寸检查，画板缩放不更改应用或系统缩放。
4. **不用记住控件在哪里。** 可按显示名称、组件名、稳定标识、变体或使用页面搜索。多条结果附分区和预览，选择后居中并高亮目标，保留周围同类样例。无结果可清除条件回到全貌。窄窗口可收起目录和详情，保留搜索、缩放及退出操作。

### 4.2 先看外观，再试交互

- 直接呈现可比较的常用状态。弹窗和菜单在各自样例区域展示展开内容，多个遮罩不能覆盖整张画板。选择「试用」后再触发真实的打开、选取、确认、取消和关闭流程。退出试用恢复焦点及原观察位置。
- 按控件实际能力覆盖默认、悬停、键盘聚焦、按下、选中、禁用、加载、空、错误、受限和危险操作确认。可直接触发或固定状态供检查。每个样例可重置，操作一个样例不改变相邻样例。按钮、文本输入和滑块操作与画板拖动互不干扰。
- 可在同一位置切换浅色／深色、中文／英文／日文及宽窄容器，检查换行、截断、对齐、对比度、焦点和点击区域。切换仅影响预览。画板工具和样例可用键盘操作，焦点可见，Esc 优先关闭最内层交互。
- 样例严格遵循 3.1 节单一实现原则，直接挂载产品唯一实现并配合固定的脱敏示例数据，不得用截图或画板侧副本冒充。删除、保存、播放等操作只改变演示状态，不写真实资料库、文件、偏好或发起真实任务。无需准备真实媒体。
- 加载中显示占位。某个样例渲染失败时保留名称、标识、失败说明和重试入口，其他区域仍可用。区分「样例加载失败」和刻意演示的「业务错误态」。

## 5. 用控件引用向 Agent 提需求

点选样例名称可查看 **名称、稳定标识、组件或样式名、变体、尺寸、状态、适用场景、来源文件及使用位置**。详情区提供「复制引用」，即使样例处于禁用状态也可操作。剪贴板不可用时展示可手动复制的文本。

### 5.1 新弹窗要用哪种取消按钮？

[通用 Button](../../src/components/ui/button/index.ts) 默认使用全圆角。[影片删除确认弹窗](../../src/components/jav-library/MovieDeleteConfirmDialog.vue) 的取消按钮复用轮廓按钮，并额外指定了 `rounded-2xl`。两者需相邻对照或能直接互相定位。以下标识为拟定示例。

| 画板显示名 | 稳定标识 | 复用范围 |
| --- | --- | --- |
| 轮廓按钮 · 标准尺寸 | `ui.button.outline.default` | 通用按钮，无页面覆盖 |
| 影片删除确认 · 取消按钮 | `movie.delete-dialog.cancel` | 该弹窗的圆角与按钮组合，局部样式不自动成为通用规范 |

选中第二项，复制得到以下引用。

> 影片删除确认 · 取消按钮 [movie.delete-dialog.cancel]
>
> Button · variant=outline · size=default · 可用 · 局部圆角 rounded-2xl
>
> 浅色 · 简体中文 · 容器宽 448 CSS px
>
> src/components/jav-library/MovieDeleteConfirmDialog.vue

用户也可以只告诉能访问仓库的 Agent：

> 新弹窗的「取消」请复用控件画板里的 `movie.delete-dialog.cancel`，保留它的圆角和交互反馈。点击后只关闭新弹窗。

### 5.2 引用规则

- 标识在目录中唯一，在仓库内搜索即可查到对应实现。画板内搜索完整标识直接定位。临时状态、主题、语言和容器宽度随引用附带，不改变样例身份。文字或材质等没有独立组件的样例提供样式名和定义位置。
- 显示名翻译、排序和文件移动不改变标识。样例退役后说明原用途及替代项，旧标识不得复用或静默跳转。引用指向当前版本实现，不承诺还原历史像素。
- 引用使用仓库相对路径，排除本机目录、媒体信息和会话数据。由用户选择分享对象，画板不自动发送消息。Agent 无需连接运行中的应用。
- 开发时先查已有样例，能复用则直接复用。验收时按相同引用核对新界面与原样例，确认允许的差异。若仅为局部例外，明确记录适用范围，防止被误当成全局默认值。

## 6. 覆盖与持续维护

**验收时从产品反查画板。** 单看已登记样例全部渲染成功，无法发现从未登记的控件。

1. 首次盘点分别核对[基础组件目录](../../src/components/ui)、[全局样式](../../src/style.css)、业务组件、页面与布局、Desktop 专用界面。按模块列出应收录项、实际变体和适用状态，并关联样例标识。重复项指向共用样例，排除项写明理由。以当前 Button 为例，应能核对六种变体和六种尺寸，并覆盖产品实际采用的组合。
2. 画板按分区列出应收录、已覆盖、缺失、渲染失败和待指定环境验证的数量，可定位到问题项。每个应收录项须有对应样例，且适用状态均能检查。缺失、失败或尚未验证的项目不能记为已通过。另行记录样式是否符合[前端 UI 规范](../reference/2026-03-24-frontend-ui-spec.md)，显示成功不代表样式合格。
3. 后续新增、修改、删除控件或局部样式时，同次变更核对清单、样例和引用。严禁为满足覆盖要求在画板侧复制平行实现，验收时须确认每个样例均直接指向产品唯一实现。评审时提供复用的标识或新增理由。重复标识、来源失效、漏登记和失效样例须在该项 UI 验收前处理。新增样式在画板上可见后才能作为后续需求的参照。

## 7. 验收用例

| 编号 | 操作 | 通过条件 |
| --- | --- | --- |
| AC01 | 从 Web 两种开发模式、Desktop 热更新和预编译测试版进入并退出，再检查正式构建 | 测试环境单击可达且返回原位置。正式构建无入口，直接访问也不可用 |
| AC02 | 查看全貌，平移、缩放，搜索「按钮」后恢复 100% | 同屏可比多个变体，每个样例名称可辨，100% 下同主题、同容器的尺寸与业务页一致 |
| AC03 | 查找纯图标按钮、混排文字、玻璃表面和页面专用控件，切换主题、语言与宽度 | 各自有名称和来源，可核对实际字形、截断及背景差异。切换后目标不丢失，退出不改变全局偏好 |
| AC04 | 同时查看两个弹窗，试用其中一个并确认删除，再键盘关闭 | 两个展开样例互不遮挡，焦点返回触发处，演示可重置，真实记录和文件无变化 |
| AC05 | 一人复制取消按钮引用，另一人只凭引用在画板和仓库中查找 | 唯一命中对应样例，能指出基础 Button 与弹窗局部圆角的差异，无需截图或口头补充定位信息 |
| AC06 | 检查禁用、加载、错误样例，模拟单项渲染失败与复制失败 | 可分辨业务状态与工具故障，仍可取得引用、重试并检查其他控件 |
| AC07 | 从源文件和各业务页面逐项反查，刻意移除一个样例，再补回 | 漏项能在核对中暴露，不能报全覆盖。最终应收录项全部有样例，缺失、渲染失败及待验证均为零 |
| AC08 | 新增一种局部变体，修改显示名、移动文件，再退役该样例 | 新变体可独立引用，改名和移动后原引用仍有效，退役后明确提示，旧标识不会误指其他控件 |
| AC09 | 修改一处通用控件样式及一处页面局部变体样式，不改动画板样例代码，重新查看画板并检索仓库 | 画板对应样例实时反映两处变更，业务页与画板引用同一份代码实现，不存在画板侧样式或模板副本 |

**交付边界**　Figma 提供的是大画板浏览和定位的交互参照。本需求不包含自由绘图、在线编辑产品样式、Figma 双向同步、多人实时编辑或自动生成业务代码。交付需附当前版本的覆盖清单、各环境验收结果及可复现的差异记录。

## 8. 架构设计

### 8.1 总体分层（零副本四层架构）

本设计严格落实 3.1 节「单一实现、禁止副本、一对一可回溯」原则。画板不是平行维护的展示站，而是**直接挂载产品唯一实现的测试宿主与索引层**：

```mermaid
flowchart TB
  L1["1. 产品唯一实现层<br/>src/components/ui · src/style.css · src/components/jav-library<br/>src/views · AppShell · notification-center · desktop-*"]
  L2["2. 注册目录与反查清单层<br/>src/dev/control-board/registry · CoverageManifest<br/>scripts/dev/audit-control-board.ts"]
  L3["3. 预览沙盒与隔离层<br/>PreviewSandbox · 局部主题/语言作用域<br/>overlay-host-context · 零副作用 stub · 错误边界"]
  L4["4. 二维画板与壳层接入层<br/>ControlBoardOverlay · BoardViewport<br/>SpecimenFrame · 搜索/详情/覆盖总览"]

  L4 --> L3 --> L1
  L4 --> L2 --> L1
```

#### 第 1 层：产品唯一实现层

产品代码仍是唯一实现源。面对历史上存在的三类耦合，统一采用以下收敛规则，禁止在画板侧复制样式或模板：

1. **局部样式覆盖**（例：[MovieDeleteConfirmDialog.vue](../../src/components/jav-library/MovieDeleteConfirmDialog.vue) 取消按钮的 `rounded-2xl`）：由业务与画板共同引用同一处导出的样式/变体常量或封装组件，或在画板中直接挂载真实业务组件实例呈现与定位，画板侧不抄写业务 class。
2. **强状态业务组件**（例：[ScanProgressDock.vue](../../src/components/jav-library/ScanProgressDock.vue) 直接读取全局 `useScanTaskTracker()`）：通过薄的展示层拆分或可选数据/上下文注入点，让业务壳与画板共同渲染同一展示实现；画板仅注入脱敏内存数据，不重写静态假模板。
3. **页面内联控件**：凡盘点确认为独立控件或可复用局部变体，先在产品代码侧收敛为唯一可导入实体（组件 / 样式类 / variant / token），再由业务页与画板共同消费。

#### 第 2 层：注册目录与反查清单层（`src/dev/control-board/`）

- **样例契约 `ControlSpecimen`**：每个可浏览、可定位、可引用的条目包含唯一稳定 `id`、`status`（`"active" | "deprecated"`；退役时必填 `deprecatedReason` 与可选 `replacedById`）、`section`（五大分区之一）、`title` / `subtitle`、`componentName` / `styleTokenName`、`sourceFile`（仓库相对路径）、`usedIn`、`implementationKind`（组件 / 样式类 / token / 局部变体）、`reuseScope`（全局通用 / 局部例外）、`platform`（web / desktop / all）、`verificationStatus`（verified / pending-env）、`specCompliance`（符合 / 差异待修 / 待评估）、`states` 及**直接引用真实产品组件或样式类的挂载描述**。
- **反向盘点清单 `CoverageManifest`**：以源码树为输入，逐项登记 [src/components/ui](../../src/components/ui)、[src/style.css](../../src/style.css) 令牌、`src/components/jav-library`、`src/views`、[AppShell.vue](../../src/layouts/AppShell.vue)、`src/components/notification-center`、`src/desktop-connection` 与 `src/desktop-player`。每项必须归类为 `covered`（关联 `specimenIds`）、`deduped`（指向共用样例）或 `excluded`（必填排除理由）。
- **静态防漂移脚本 `scripts/dev/audit-control-board.ts` 与 Vitest 守护测试**：执行以下机检：
  - 稳定 `id` 全局唯一，退役 `id` 不得被复用或静默重定向；
  - `sourceFile` 与 `usedIn` 均使用仓库相对路径且文件真实存在，排除本机目录与私有路径；
  - 双向核对：源码树新增文件/变体未进清单报错，清单引用缺失样例报错；
  - 反副本校验：禁止在 `src/dev/control-board/` 下定义业务控件仿制组件或抄写业务局部样式定义。

#### 第 3 层：预览沙盒与隔离层（`PreviewSandbox`）

- **局部浅/深色隔离**：当前 [style.css](../../src/style.css) 的 `@custom-variant dark (&:is(.dark *));` 在主应用处于 `html.dark` 时会穿透子树。需在 [style.css](../../src/style.css) 新增 `.board-theme-light` 浅色变量与 Glass 变量作用域，并将 `@custom-variant dark` 细化为排除 `.board-theme-light` 子树（同时支持嵌套 `.board-theme-dark` 覆盖回深色）。切换预览主题仅修改沙盒容器类名，不改写 `html.dark`、`useTheme()` 或 `localStorage`。
- **局部语言与字体栈隔离**：在画板内创建独立的 `createI18n({ legacy: false, ... })` 实例，复用 [src/i18n/index.ts](../../src/i18n/index.ts) 已加载的 `zh-CN` / `en` / `ja` 词典，通过 `I18nInjectionKey` 注入预览子树，并在沙盒容器设置 `lang` 属性与 `[data-board-locale]:lang(ja|en)` 字体栈规则，绝不改动全局 `i18n.global.locale`、`document.documentElement.lang` 或本地存储。
- **零副本浮层同屏对照与「试用」宿主**：新增极薄、无副作用模块 `src/lib/overlay-host-context.ts`（导出 `portalTo` 与 `staticPreview` 注入键；生产环境无人 `provide`，行为 100% 不变）。复用 `DialogContent`、`PopoverContent`、`SelectContent`、`DropdownMenuContent` 既有 `portalTo` 参数，并为 `ContextMenuContent`、`DialogScrollContent` 补齐可选 `portalTo`。
  - **静态展开态**：`Dialog` 等原语在 `staticPreview` 上下文中按 `modal = false` 渲染，并挂载在带 `transform: translateZ(0)`（建立 CSS containing block）的样例舞台内，实现多弹窗同屏展开互不遮挡、不锁 `body`。
  - **「试用」态**：切换到画板内独立试用宿主（恢复 `modal = true`、焦点捕获与 `Esc` 优先关闭最内层），退出自动还原焦点与原画板观察位置。
- **零副作用演示数据与容器宽度模拟**：所有交互回调与示例数据均来自内存态 fixture 与只读/内存 stub，禁止发起真实写接口、改写偏好或触发真实任务；预览容器支持指定 CSS px 宽度与 `container-type: inline-size` 以验证换行、截断与响应式断点。
- **单项错误边界**：每个样例由 `SpecimenErrorBoundary.vue`（基于 `onErrorCaptured`）包裹。单个样例渲染崩溃时原地降级为工具故障态（保留名称、稳定 ID、报错摘要、来源路径、复制引用与重试按钮），不影响其余区域，并与刻意演示的「业务错误态」在视觉和文案上严格区分。

#### 第 4 层：二维画板与壳层接入层

- **零路由覆层接入**：沿用 [AppShell.vue](../../src/layouts/AppShell.vue) 的 `import.meta.env.DEV || import.meta.env.MODE === "desktop-test"` 编译期守卫，异步加载 `ControlBoardOverlay.vue`。**不向 `vue-router` 注册新路由**（与 `src/router/design-lab-removal.test.ts` 保持兼容，且保证正式构建无任何直链入口）。打开时保留底层业务页挂载并记录 `activeElement`，关闭后原样恢复筛选、滚动位置与焦点。
- **入口按钮协同**：
  - `DEV` 模式：在 [DevEnvironmentBadge.vue](../../src/components/dev/DevEnvironmentBadge.vue) 的「测量控件」旁并列放置「控件画板」按钮。
  - `desktop-test`（`!isDev`）模式：在右下角测试浮钮组中与 [ControlInspector.vue](../../src/components/dev/ControlInspector.vue) 并列放置「控件画板」按钮，避免固定定位重叠。
- **2D 视口引擎（`BoardViewport.vue`）**：支持空白处拖拽平移、触控板双指平移/捏合缩放、可点击按钮与快捷键缩放（「查看全貌」「定位到分区」「恢复 100%」）。控件交互区屏蔽画板拖动，避免与按钮点击、文本选择、滑块拖拽冲突。`scale === 1` 时仅使用整数像素平移、不叠 `scale()`，确保 100% 下 CSS px 尺寸与业务页一致且可直接配合「测量控件」读取。采用分区可见区按需激活，避免全量挂载造成首屏卡顿。
- **常驻外置标注、搜索、详情与覆盖总览**：`SpecimenFrame.vue` 将名称与变体标签渲染在样例外侧，不侵入控件内部 DOM 或改变点击热区；`BoardSearchBar.vue` 支持按显示名、组件名、稳定 ID、变体或使用页面搜索并居中高亮目标；`SpecimenInspectorPanel.vue` 支持状态固定/重置、主题/语言/宽度切换、复制稳定引用（剪贴板失败时展开可手动复制文本框）；顶部覆盖总览条实时汇总五分区的应收录、已覆盖、缺失、渲染失败和待验证数量，支持一键定位。

### 8.2 稳定引用协议与目录规划

#### 推荐目录结构

```text
src/lib/
  overlay-host-context.ts          # 极薄无副作用浮层宿主注入键（生产环境透明回退）
src/dev/control-board/
  types.ts                         # ControlSpecimen、CoverageManifest 等契约类型
  reference-format.ts              # 稳定引用文本生成与解析
  registry/                        # 按五分区拆分的注册表（仅导入产品唯一实现 + 元数据）
    index.ts
    typography.ts
    surfaces.ts
    primitives.ts
    overlays.ts
    business.ts
    deprecated.ts                  # 已退役 ID 归档（禁止复用）
  coverage-manifest.ts             # 全库源码反查清单（covered / deduped / excluded）
  fixtures/                        # 脱敏静态示例数据与零副作用内存 stub
  ControlBoardOverlay.vue          # 铺满内容区的画板入口宿主
  BoardViewport.vue                # 2D 平移/缩放/按需激活视口引擎
  BoardSearchBar.vue               # 搜索与分区/问题项跳转
  PreviewSandbox.vue               # 局部主题、语言、容器宽度与试用宿主
  SpecimenFrame.vue                # 外置常驻名称与选中态包装
  SpecimenErrorBoundary.vue        # 单项错误边界与重试
  SpecimenInspectorPanel.vue       # 详情、状态控制、覆盖状态与复制引用
scripts/dev/
  audit-control-board.ts           # 静态防漂移、漏项反查与反副本校验脚本
```

#### 稳定 ID 命名规范

- 排版与字符：`typo.<group>.<name>`（如 `typo.heading.page`、`typo.sample.cjk-mixed`）
- 颜色与令牌：`token.<category>.<name>`（如 `token.color.primary`、`token.radius.lg`）
- 表面与玻璃材质：`surface.<name>`（如 `surface.glass-panel`、`surface.glass-control`）
- 基础组件：`ui.<component>.<variant>.<size>`（如 `ui.button.outline.default`）
- 通用业务组件：`biz.<component>[.<variant>]`（如 `biz.scan-progress-dock.running`）
- 页面局部变体：`<domain>.<host>.<role>`（如 `movie.delete-dialog.cancel`）
- Desktop 专用界面：`desktop.<surface>.<role>`（如 `desktop.connection.row`、`desktop.player.control-bar`）
- 退役规则：样例退役后迁入 `registry/deprecated.ts`，保留原用途、退役原因与 `replacedById`，旧 ID 永久占坑、严禁复用或静默跳转到其他控件。

### 8.3 构建体积与零生产污染保障

- **正式构建零残留**：`AppShell.vue` 仅在 `import.meta.env.DEV || import.meta.env.MODE === "desktop-test"` 分支内异步 `import()` 画板模块；借助 Vite 编译期常量折叠与 Tree-shaking，正式 `pnpm build` 产出零 `control-board` chunk。补充构建产物校验测试防止意外静态引入。
- **测试版构建预算隔离**：检查 [vite.bundle-budget.ts](../../scripts/build/vite.bundle-budget.ts) 在 `--mode desktop-test` 下的校验策略，避免测试版因收录画板而误触生产体积红线，同时确保正式 Web/Desktop 构建预算严格不变。

## 9. 分阶段实施计划

| 阶段 | 核心目标 | 主要交付物 | 关键验收对应 |
| --- | --- | --- | --- |
| **Phase 0** | 契约、样式隔离与校验基建 | `types.ts`、`reference-format.ts`、`overlay-host-context.ts` 及 6 个浮层原语透明回退、`style.css` 局部主题/字体栈作用域、`audit-control-board.ts` 脚本与单测 | 契约与静态防漂移基础、零生产副作用 |
| **Phase 1** | 画板引擎、沙盒宿主与双模式入口 | `ControlBoardOverlay`、`BoardViewport`、`PreviewSandbox`、`SpecimenFrame`、`SpecimenErrorBoundary`、`SpecimenInspectorPanel`、`BoardSearchBar`；接入 `AppShell.vue`、`DevEnvironmentBadge.vue` 与 `desktop-test` 浮钮组 | AC01、AC02、AC06、正式构建零残留 |
| **Phase 2** | 分区 1–3 全量收录 | 核对 [style.css](../../src/style.css) 全量语义色/Glass/排版字符，及 [src/components/ui](../../src/components/ui) 全部 27 类基础组件与实际变体、尺寸、状态；分区 1–3 清单清零 | AC02、AC03 |
| **Phase 3** | 分区 4 全量收录与局部覆盖样板 | 收录 Dialog/Drawer/Dropdown/ContextMenu/Popover/Select/Sonner/Skeleton/Empty/Error；以 [MovieDeleteConfirmDialog.vue](../../src/components/jav-library/MovieDeleteConfirmDialog.vue) 取消按钮等落地局部覆盖单一实现对照样板 | AC04、AC05、AC09 |
| **Phase 4** | 分区 5 全量反查与分批收敛 | 建立 `jav-library/`（~219 组件）、`views/`（21 视图）、`notification-center/`、`desktop-connection/`、`desktop-player/` 全量 `CoverageManifest`，按 4A–4E 五批完成接入与薄解耦，产出 UI 规范差异记录 | AC07、AC08、AC09 |
| **Phase 5** | 四环境实测验收与规范固化 | Web Mock、Web API、Desktop 热更新、Desktop 预编译测试版 + 正式构建全矩阵回归；补齐 Playwright E2E（AC01–AC09）与 Vitest 守护测试；同步更新规则与文档 | AC01–AC09 全矩阵清零 |

### Phase 4 分批推进顺序（分区 5）

- **4A · 壳层导航、筛选与搜索**：`AppShell` 顶栏/侧栏/抽屉、`LibrarySpotlight`、`BatchActionLayout`、`BatchActionToolbar`、`LibraryFilterChips`、`ImportMenu`。
- **4B · 影片、演员、萃取帧与愿望单**：海报/卡片、筛选排序、详情面板、确认弹窗、萃取帧图库与愿望单组件。
- **4C · 漫画、写真与播放器**：书架卡片、工具栏、阅读器菜单与拼页提示胶囊、Web 播放器控制栏与信息面板。
- **4D · 设置、任务中心、通知与 AI**：设置各分区卡片、AI 模型编辑与确认弹窗、`ScanProgressDock`、任务详情、通知中心与聊天侧栏。
- **4E · Desktop 专用界面**：[src/desktop-connection](../../src/desktop-connection) 连接页/代理/设置/调试弹窗与 [src/desktop-player](../../src/desktop-player) 独立播放器界面（在 Web 环境标注实测平台与验证入口，在 `desktop-test` 完成实测清零）。

### 主要工程风险与应对

| 风险 | 影响 | 应对措施 |
| --- | --- | --- |
| `html.dark` 穿透局部浅色预览 | 切换主题后颜色或 Tailwind `dark:` 样式错乱 | 在 [style.css](../../src/style.css) 明确 `.board-theme-light` 作用域并限定 `@custom-variant dark` 排除该子树，配单测验证双向切换 |
| `reka-ui` 弹窗 `modal` 锁住 `body` 或焦点 | 多弹窗同屏预览相互遮挡、无法操作画板 | 通过 `overlay-host-context.ts` 统一区分静态预览（`modal=false` + 容器内 `portalTo`）与独立试用态（`modal=true`） |
| 重型业务组件耦合全局单例或轮询 | 无法脱敏展示或触发真实请求 | 按 3.1 节拆分薄展示层或注入可选数据源，绝不在画板侧复制模板；网络 stub 阻断写请求 |
| 全量样例同时挂载导致卡顿 | 打开画板首屏延迟、缩放掉帧 | 分区视口可见区按需激活 + 低成本骨架占位；静态态关闭多余轮询与过渡动画 |
| `desktop-test` 模式触发体积预算报警 | 预编译测试版构建失败 | 在 Phase 0/1 核查 [vite.bundle-budget.ts](../../scripts/build/vite.bundle-budget.ts) 模式策略，保持正式构建预算不变、单独对待测试版 |
