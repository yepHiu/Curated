# macOS 窗口栏融合

目标：让系统红黄绿按钮与 Curated 顶部导航融合，保留系统关闭、最小化、全屏行为。

- Electron 在 macOS 使用 `hiddenInset`，保留原生按钮，位置为 `(24, 20)`。按用户「离左侧和顶部更远」的反馈增加留白；WorkBuddy 截屏中的按钮被系统截屏指示遮挡，此值为布局调整值，并非对其精确测量。
- preload 仅增加只读 `windowChrome` 能力标识，前端据此启用样式；网页与 Windows / Linux 不启用。
- 早期布局（宽窗口已于 2026-12-15 调整）中，系统按钮独占侧栏 40px 顶部区域，Outfit 品牌标题在其下方，去掉品牌下方分割线。宽窗口右侧工具栏保持原来顶部位置和高度，不随侧栏增加留白。顶部延续侧栏背景，侧栏宽度与折叠品牌图案保留；窄窗口隐藏侧栏时，内容区（含阅读器）和抽屉预留按钮空间。
- 工具栏与侧栏顶部空白处允许拖动；表单、导航和菜单所在区域明确排除拖动。
- 阅读器、锁屏与故障页保留顶部拖动区域。背景使用既有主题，不增加独立标题栏色块。
- 验证：Electron bridge 测试、前端类型检查与构建、真实 macOS 窗口的深浅主题、收起侧栏、菜单与搜索、拖动及全屏。跨浏览器显示缩放全套不在本次默认执行范围。

## 验证记录

- 2026-09-26，macOS Electron 42 开发窗口（创建尺寸 1280 × 820）：检查深浅主题、展开/收起侧栏、搜索输入与清除、添加媒体弹窗和 Escape 关闭、原生全屏进入及菜单退出。执行了顶部拖动与最小化操作；未对窗口坐标变化做数值测量。
- `pnpm test:electron`：34 项通过；`pnpm build:electron:main` 通过。
- `NODE_OPTIONS=--no-experimental-webstorage pnpm test src/layouts/AppShell.test.ts src/components/jav-library/AppSidebar.test.ts`：31 项通过。默认 Node 实验性 Web Storage 与测试的 jsdom localStorage 冲突；关闭该实验特性后通过，未修改业务存储逻辑。
- Web API 生产构建（含类型检查）通过；前端修改文件 ESLint 无错误；Electron TS 文件未纳入当前 ESLint 配置，由编译与桌面测试检查。
- 本次未执行完整跨浏览器、DPR、90%–150% 缩放或 Windows 实机矩阵，未单独测量当前窗口 DPR。窄窗口/阅读器/锁屏避让已实现，仍需后续人工矩阵验证。

## 2026-10-02：关闭后点击 Dock 恢复窗口

- 主窗口关闭时通过 `hide()` 保留 renderer，旧 `activate` 仅在 `getAllWindows().length === 0` 时打开窗口，导致隐藏窗口存在时点击 Dock 无响应。
- 应用已就绪且未退出时，`activate` 直接调用既有 `showMainWindow()`；恢复已有主窗口不重载页面，不创建重复窗口。无主窗口时打开本地服务器管理窗口，并补齐管理窗口的最小化恢复。退出期间与启动未就绪时不拉起窗口。
- `electron/main.activation.test.ts` 通过模拟 Electron 生命周期执行真实主入口，覆盖隐藏／最小化主窗口、管理窗口最小化／关闭重开、就绪与退出边界。完整 Electron 测试 10 文件、85 项通过；`pnpm build:electron:main`（主进程 TypeScript 编译与本地管理页构建）通过。
- 本轮未操作已安装 macOS 应用或生成发布包；真实 Dock 点击验收仍待新版 Desktop 实装。无需更新 Server，无新增 API、IPC 或配置。

## 2026-12-15 侧栏折叠键与窗口按钮同行

- macOS 主窗口宽度达到 1024px 时，左上角保留 54px 高的窗口操作区。沿用原生按钮坐标 `(24, 20)`，折叠键为 36px 方形，中心固定在 `(112, 27)`。按钮常态只显示图标，保留悬停反馈、键盘焦点和展开状态提示。
- 侧栏从操作区下方开始，收起后保留图标导航。工具栏按侧栏动画中的实际宽度避让折叠键，保持正文起点。窄窗口、独立页和其他平台保留原布局。
- 本机使用 Electron 42 的 `hiddenInset` 测试窗口、项目 preload 和 Mock 页面检查深浅主题。1280 × 820 的 Retina 窗口中，侧栏从 248px 收至 72px，按钮中心坐标保持不变。960px 窗口切换为抽屉。`tests/e2e/page-layout.spec.ts` 覆盖宽窗口收放、返回键避让和窄窗口抽屉。
