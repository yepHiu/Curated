# Windows 安装包程序优化方案

> 日期：2026-12-29
> 范围：`scripts/release/windows/*.iss*`、`scripts/release/release_lib/windows_components.py`、`backend/cmd/curated-migrate/`、`electron/desktop-updates.ts`、`.github/workflows/cd-release.yml`

## 复核结果

下文第 1 至 4 节记录改造前的判断与原始方案。当前批次只发布独立的 Server 和 Desktop。Full 模板仅用于历史兼容验证，修改模板不会更新已发布的 Full 1.7.3。

- Desktop 下载按块等待写入，失败时关闭并清理临时文件。主进程绑定版本、下载地址和摘要，切换目标时取消旧任务。复用缓存及启动安装器前均复核 SHA-256。系统接受启动请求后恢复可打开状态，用户可在取消安装后重试。
- Windows 首次安装 Server 时可选择静默登录启动。安装辅助程序持有运行锁，核对安装目录与登录项归属，同步当前资料库配置和 Run 项。升级、重装保留既有选择。卸载按组件的值名及完整命令核对归属。
- 历史 Full 模板在迁移或更新已有组件前询问是否允许关闭程序，默认拒绝。静默迁移旧一体包需要显式传入 `/CLOSECURATED=1`。
- 本地已验证更新状态切换、写入失败、安装前复核、模拟 Windows 启动与 macOS 打开镜像、缓存清理、配置回滚、模板渲染及 Windows 辅助程序交叉编译。真实 Windows 安装与卸载、正式包升级和系统界面仍需平台验收。

## 1. 改造前评估

当前 Curated 的 Windows 安装体系基于 **Inno Setup 6** + **自研 Go 辅助程序（`curated-migrate.exe`）** + **Python 发布脚本**，在工程健壮性上已经具备较高水准：

- 独立拆分为 `Curated Server`、`Curated Desktop` 与离线引导包 `Curated Full`，支持组件独立升级与复用。
- 支持 `PrivilegesRequired=lowest` 免管理员安装、降级拦截、安装目录快照一致性校验、非空目录保护。
- 安装前通过 `curated-migrate.exe` 精确探测并优雅关闭目标目录下的运行中实例，并有 `windows_smoke.py` 在 CI 中覆盖升级、降级、部分失败与卸载冒烟。

在此基础上，结合现有模板、打包脚本与发布链路，梳理出以下 **10 项高价值优化空间**，按优先级划分为 P0 / P1 / P2。

---

## 2. P0：高收益、低成本的立即可做项（稳定性与基础体验）

### 2.1 修复卸载阶段未检测运行中进程的问题
- **现状**：[`Component.iss.tpl`](../../scripts/release/windows/Component.iss.tpl) 设置了 `CloseApplications=no`，安装前依赖 `curated-migrate.exe` 关闭目标进程，但卸载流程（`InitializeUninstall`）未复用该关闭逻辑，且卸载时 `curated-migrate.exe` 也不在安装目录中。当 Server 驻留托盘或 Desktop 正在运行时，用户从 Windows“已安装的应用”卸载会直接触发文件占用失败或残留。
- **优化建议**：
  - 在卸载阶段接入运行检测与关闭提示（使用 `CloseApplications=yes` 仅限卸载，或在安装目录内置极简关闭逻辑 / 通过 `InitializeUninstall` 检测并提示用户退出）。
  - 同步检查 Desktop 的开机自启动或快捷方式清理，目前 `CurUninstallStepChanged` 仅清理了 Server 的 `HKCU\...\Run\Curated`。

### 2.2 补齐 `Full.iss.tpl` 的升级闭环与进度反馈
- **现状**：
  1. [`Full.iss.tpl`](../../scripts/release/windows/Full.iss.tpl) 在 `InstallComponent` 中以 `/VERYSILENT` 调用子安装器，但**未传入 `/CLOSECURATED=1`**；若用户已有拆分后的 Server/Desktop 正在运行，直接运行 Full 安装包升级会被子安装器的 `PrepareToInstall` 拦截报错。
  2. `Full.iss.tpl` 缺少 `SetupIconFile`（资源管理器中显示 Inno Setup 默认图标）与 `SetupMutex`（允许重复并发启动）。
  3. `ssPostInstall` 中依次执行两个子安装器耗时较长，但没有 `TOutputProgressWizardPage` 分阶段进度提示（如“正在安装 Server (1/2)”、“正在安装 Desktop (2/2)”），界面易显得卡死。
- **优化建议**：
  - 为 `Full.iss.tpl` 补齐 `SetupIconFile`、`SetupMutex=Curated.Setup.Curated.Full`。
  - 增加分阶段进度页，并在运行前显式提示关闭运行中的组件，确认后向子安装器透传 `/CLOSECURATED=1`。

### 2.3 消除 `Full` 安装包与 `Full ZIP` 的双重压缩与体积翻倍
- **现状**：
  1. [`Component.iss.tpl`](../../scripts/release/windows/Component.iss.tpl) 已使用 `Compression=lzma2` + `SolidCompression=yes` 压缩子安装器；[`Full.iss.tpl`](../../scripts/release/windows/Full.iss.tpl) 再次以 `lzma2` 压缩两个已经高度压缩的 `.exe`，几乎没有压缩收益，反而显著拉长 CI 打包时间并增加用户安装时的临时解压耗时。
  2. [`windows_components.py`](../../scripts/release/release_lib/windows_components.py) 生成 `Full-*.zip` 时同时打入了 `server-setup.exe`、`desktop-setup.exe` 和内嵌了前两者的 `full-setup.exe`，导致同一份载荷在 ZIP 内重复存放两遍，体积翻倍。
- **优化建议**：
  - `Full.iss.tpl` 中对内嵌的两个 `.exe` 使用 `Flags: dontcopy nocompression`（或直接 `Compression=none`），立即可加快打包和安装启动速度。
  - 重新评估 `Full-*.zip` 的定位：若已有独立 `Full-Setup.exe`，`Full-*.zip` 可仅包含离线绿色包或去掉重复嵌套。

### 2.4 注入 Windows PE 图标与版本元数据（解决“Electron 原生图标/属性”问题）
- **现状**：
  - [`windows_components.py`](../../scripts/release/release_lib/windows_components.py) 的 `stage_desktop` 仅将 `electron.exe` 重命名为 `Curated Desktop.exe`，未修改 PE 资源。在资源管理器、任务管理器、文件属性及系统通知中仍显示 Electron 默认图标、产品名 `Electron` 及 Electron 版本号。
  - Go 编译的 `curated.exe` 与 `curated-migrate.exe` 未嵌入 `.syso` 资源（图标与 `VersionInfo`）。
  - Inno Setup 脚本未填写 `AppPublisherURL`、`AppSupportURL`、`AppUpdatesURL`、`VersionInfoVersion`、`VersionInfoCompany` 等字段。
- **优化建议**：
  - Desktop 打包阶段使用 `rcedit` 为 `Curated Desktop.exe` 写入 `curated-desktop.ico` 与完整的产品/版本/版权元数据。
  - Go 构建阶段使用 `go-winres` 生成 `.syso`，为 `curated.exe` 嵌入图标与版本元数据。
  - 在 `Component.iss.tpl` 与 `Full.iss.tpl` 中补全发布者链接与 `VersionInfo*` 字段。

---

## 3. P1：显著改善分发体积与用户安装体验

### 3.1 裁剪 Electron 运行时冗余文件，缩小 Desktop 安装包体积
- **现状**：`stage_desktop` 直接完整拷贝 `node_modules/electron/dist`，包含 50+ 个 `locales/*.pak`（未压缩约 20–30 MB）以及部分非必需资源；`resources/app` 也以散文件形式分发。
- **优化建议**：
  - 在 `stage_desktop` 中按支持语言白名单裁剪 `locales/`（例如仅保留 `en-US.pak`、`zh-CN.pak`、`zh-TW.pak`、`ja.pak`），同时保留合规所需的许可证文件。
  - 评估将 `resources/app/electron-dist`（排除原生可执行文件 `native-player-host.exe` 与 DLL）打包为 `app.asar`（原生二进制放在 `app.asar.unpacked`），减少安装时落盘文件数、降低杀毒软件实时扫描开销并加快解压速度。

### 3.2 补齐安装可选项（桌面快捷方式、Server 开机自启）与品牌视觉
- **现状**：
  - 拆分组件后，[`Component.iss.tpl`](../../scripts/release/windows/Component.iss.tpl) 移除了旧版 `Curated.iss.tpl` 中的 `[Tasks]`，用户无法勾选“创建桌面快捷方式”，也无法在安装 Server 时直接选择“开机自启动”。
  - 安装向导未配置 `WizardImageFile` / `WizardSmallImageFile`，仍显示 Inno Setup 默认蓝图。
  - [`Languages.iss`](../../scripts/release/windows/Languages.iss) 仅支持英文和简体中文，缺少日语支持（与项目 `README.ja-JP.md` 及前端国际化不完全对齐）。
- **优化建议**：
  - 为 Desktop（及可选 Server）恢复 `[Tasks]` 中的“创建桌面快捷方式”（默认不勾选或由产品规范决定）；为 Server 增加可选“开机静默启动”任务项（与托盘内自启动注册表项 `HKCU\...\Run\Curated` 保持同一键值）。
  - 基于 `icon/brand/` 制作符合 Inno Setup 高 DPI 规范的 `WizardImageFile`（支持 100%~200% 多尺寸 BMP）与 `WizardSmallImageFile`，提升产品专业感。
  - 在 `Languages.iss` 中补充日语语言包及自定义文案。

### 3.3 完善 Desktop 端应用内更新安装闭环
- **现状**：[`electron/desktop-updates.ts`](../../electron/desktop-updates.ts) 目前仅完成更新检测与链接返回，未实现自动下载、SHA-256 校验与拉起独立安装包；而 Server 端 `backend/internal/appupdate/service.go` 已有下载并拉起安装包的机制。
- **优化建议**：
  - 为 Desktop 补齐与 Server 一致的“下载 -> SHA-256 校验 -> 引导拉起 `Curated-Desktop-*-Setup.exe`”闭环（可透传 `/CLOSECURATED=1` 或交互确认），避免用户手动跳转浏览器下载。

---

## 4. P2：中长期分发与信任体系建设

### 4.1 接入 Authenticode 代码签名（消除 SmartScreen 蓝屏与杀毒误报）
- **现状**：当前所有 `.exe`（`curated.exe`、`Curated Desktop.exe`、`native-player-host.exe`、`curated-migrate.exe` 以及各 `*-Setup.exe` 与卸载器）均未签名。用户下载后会被 Windows SmartScreen 强拦截，且未签名的 Go 辅助程序释放至 `{tmp}` 运行容易触发第三方杀毒软件误报。
- **优化建议**：
  - **方案 A（开源免费）**：本项目采用 `GPL-3.0-only` 协议，可申请 **SignPath.io** 开源项目免费代码签名，在 GitHub Actions 发布链路中对所有二进制及 Inno Setup 产物（含 `SignedUninstaller=yes`）签名。
  - **方案 B（商业低成本）**：接入微软 **Azure Trusted Signing**，无需硬件密钥，原生适配 GitHub Actions，且能较快建立 SmartScreen 信誉。

### 4.2 支持 Winget 包管理器分发
- **现状**：`Component.iss.tpl` 已具备标准的静默参数（`/VERYSILENT /SUPPRESSMSGBOXES /NORESTART /NOLAUNCH=1 /CLOSECURATED=1`）、独立 `AppId` 与 `PrivilegesRequired=lowest`，天然适配 Winget。
- **优化建议**：在 `cd-release.yml` 发布成功后自动生成/提交 `winget-pkgs` PR，支持用户通过 `winget install` 与 `winget upgrade` 一键维护 Server / Desktop。

### 4.3 卸载时可选清理用户数据引导
- **现状**：卸载安全保留了 `%LOCALAPPDATA%\Curated` 和客户端配置，但想彻底重置/清理机器的用户需要手动找目录删除。
- **优化建议**：在非静默卸载完成后（或卸载向导中）提供一个**默认不勾选**的选项或温和提示，允许用户选择是否一并打开/清理客户端缓存与本地配置目录（媒体库文件始终不触碰）。

---

## 5. 推荐实施顺序与落地状态

| 阶段 | 包含项 | 状态 | 预期收益 |
|---|---|---|---|
| **第一批（P0：快速止血与瘦身）** | 2.1 卸载进程检测与 Desktop 自启清理、2.2 Full 引导包修复（图标/互斥锁/进度页/透传 `/CLOSECURATED=1`）、2.3 取消双重压缩与 Full ZIP 去重、2.4 PE 图标与元数据注入（`rcedit` + Inno `VersionInfo*`） | **代码已落地，待 Windows 实装验收** | 解决任务管理器/资源管理器显示 Electron 图标、Full 升级卡顿/失败与体积浪费、卸载文件占用 |
| **第二批（P1：安装体验与更新闭环）** | 3.1 Electron `locales/*.pak` 白名单裁剪、3.2 桌面快捷方式/Server 开机自启/品牌向导图/日语支持、3.3 Desktop 应用内下载校验与拉起安装器闭环 | **代码已落地，待实装验收**（`app.asar` 保留为独立评估项） | 安装包瘦身、向导品牌化与三语对齐、Desktop 端一键下载校验并拉起安装器 |
| **第三批（P2：签名与渠道）** | 4.1 代码签名（SignPath / Azure Trusted Signing）、4.2 Winget、4.3 卸载可选数据清理引导 | 待后续排期 | 消除 SmartScreen 拦截，完善分发与重置体验 |
