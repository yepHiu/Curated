# Desktop Icon Sync Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Promote the new pink-on-dark Curated icon to the canonical desktop/tray icon source and sync every derived desktop/web asset to it.

**Architecture:** Treat `icon/curated-appicon.png` as the single source image for desktop-facing icon assets. Regenerate the public PNG copies and the embedded Windows `.ico`, then update project memory/docs so future icon updates continue from the same source file.

**Tech Stack:** PowerShell, Python Pillow, Go embed asset, Vite static assets, Markdown docs

---

### 2026-12-15 macOS 应用图标连续圆角

本节取代下文 macOS 使用 384 px 留白图的约定。通用 Desktop 图标、菜单栏托盘和 Server 品牌资源保持原样。

- `icon/curated.icon` 分开保存浅灰白底色与原始粉色透明标志。Apple Icon Composer 负责外轮廓，粉色线条关闭玻璃高光。
- 开发版使用 1024 px 默认外观导出，底板宽 824 px。更新方式见 [图标说明](../../icon/README.md)。
- 支持 Icon Composer 的打包环境使用 `actool` 生成分层资源与兼容 ICNS。旧工具链从默认外观 PNG 生成 ICNS。安装包不携带开发用 Dock PNG，启动时保留原生图标。
- 本机通过 Electron 编译和测试、发布脚本测试，验证临时应用包的系统图标和签名，以及兼容 ICNS 的 10 个尺寸规格。临时包跳过了正式播放引擎装配，未发布安装包。

### 2026-09-27 Server / Desktop 图标区分

本节取代下文历史记录中两端共用深色图标的约定。Desktop 底色根据用户反馈由纯白 `#FFFFFF` 调整为冷调浅灰白 `#F5F6F8`，派生资源已同步。

- Server 保留现有 `#141826` 深色底源图、Web favicon 及 Go 内嵌 ICO，源文件字节不变。
- Desktop 使用 `#F5F6F8` 冷调浅灰白底源图，沿用现有圆角透明轮廓与 `curated-mark.png` 的中央图案；无位移、缩放或颜色变更，透明边缘在白底重新合成。
- `scripts/dev/generate-desktop-icon.py`（Python + Pillow）统一派生 Desktop PNG、9 尺寸 ICO 与 384 px macOS Dock 图。
- Electron 开发 / 打包资源解析仅查找 Desktop 图标；Windows 组件与 legacy 一体包的壳、安装器 / 卸载入口 / 快捷方式使用浅灰白底；独立 Server 继续深色。
- macOS 开发 bundle 同步浅灰白底 PNG 与带留白 Dock 图，独立 Desktop 打包用浅灰白底生成 ICNS。
- 验证：Electron 80 项测试、相关 release Python 24 项测试、`pnpm build:electron:main` 通过；像素检查确认圆角透明度和中央实色粉色像素一致，ICO 包含全部 9 个尺寸。
- 生效方式：开发版完整退出并重启 Desktop；安装版本通过后续重建 / 更新安装包生效。本次未重打生产包。

### 2026-09-26 居中资源同步记录

- 发现 `public/Curated-icon.png` 的粉色图案向下偏移 15 px，Windows ICO 也继承了偏移；`src/icon/curated-appicon.png` 仍是不同尺寸的旧版资源。
- 统一以已经居中的 `icon/curated-appicon.png` 为源，覆盖 `src/icon/` 与 `public/` 应用图标及本地 `dist/`、`backend/frontend-dist/` 中的副本，重新生成 ICO 的全部 9 个尺寸。
- 透明标志副本同步自 `icon/curated-mark.png`；横向字标保持原有组合排版。
- 删除未使用的模板 favicon 及本地构建目录中的对应副本，更新入口图标 URL 的版本参数，避免浏览器沿用旧图标缓存。
- 验收以粉色图案外接框为准：源图上下留白 79 / 79 px、左右 78 / 79 px；栅格尺寸奇偶差允许最多半像素的中心偏差。维护规则见 `icon/README.md`。

### 2026-09-26 macOS Dock 视觉尺寸修正

- 原源图的深色底外接框占满 322 × 322 画布，直接传给 `app.dock.setIcon` 时视觉尺寸偏大。
- 新增 `public/Curated-icon-macos.png`，把源图原尺寸放在 384 × 384 透明画布中央，四边留 31 px，主体宽度占 83.85%。
- Electron 仅为 macOS Dock 选择此派生图，缺失时回退现有图标；托盘与 Web / Windows 资源继续使用原图。完整退出并重新启动 Electron 后生效。
- 生成方法见 `icon/README.md`；验证画布尺寸、透明外接框与原图像素一致性，并运行 Electron 测试及主进程编译。尚无 macOS 安装包构建流程，此次修正运行时 Dock 图标。

### Task 1: Record the canonical icon source

**Files:**
- Create: `docs/plan/2026-04-13-desktop-icon-sync-plan.md`
- Modify: `.cursor/rules/workspace-quick-reference.mdc`
- Modify: `.cursor/rules/project-facts.mdc`
- Modify: `docs/reference/2026-03-20-project-memory.md`
- Modify: `docs/plan/2026-03-31-production-packaging-and-config-strategy.md`

- [ ] **Step 1: Update the repo memory files to point to the new source image**

State explicitly that:
- README wordmark still uses `icon/curated-wordmark.png`
- Desktop/tray/app icon source is now `icon/curated-appicon.png`
- Derived files remain `public/Curated-icon.png`, `backend/frontend-dist/Curated-icon.png`, and `backend/internal/assets/curated.ico`

- [ ] **Step 2: Save the implementation note**

Keep this plan in `docs/plan/` so the icon swap has a discoverable record alongside other packaging/tray docs.

### Task 2: Sync the binary icon assets

**Files:**
- Modify: `public/Curated-icon.png`
- Modify: `backend/frontend-dist/Curated-icon.png`
- Modify: `backend/internal/assets/curated.ico`
- Add: `icon/curated-appicon.png`

- [ ] **Step 1: Copy the canonical PNG into the two shipped PNG targets**

Run:

```powershell
Copy-Item icon\curated-appicon.png public\Curated-icon.png -Force
Copy-Item icon\curated-appicon.png backend\frontend-dist\Curated-icon.png -Force
```

Expected: both PNG targets have the same bytes as the canonical source.

- [ ] **Step 2: Regenerate the Windows `.ico` from the canonical PNG**

Run:

```powershell
python -c "from PIL import Image; img = Image.open(r'icon/curated-appicon.png').convert('RGBA'); img.save(r'backend/internal/assets/curated.ico', sizes=[(16,16),(20,20),(24,24),(32,32),(40,40),(48,48),(64,64),(128,128),(256,256)])"
```

Expected: `backend/internal/assets/curated.ico` is rewritten as a multi-size icon suitable for the embedded tray asset and packaged desktop shortcuts.

### Task 3: Verify the icon chain

**Files:**
- Verify: `index.html`
- Verify: `backend/internal/assets/tray_icon.go`

- [ ] **Step 1: Verify the frontend still references the PNG icon path**

Run:

```powershell
Get-Content index.html
```

Expected: `<link rel="icon" type="image/png" href="/Curated-icon.png" />`

- [ ] **Step 2: Verify the backend still embeds the `.ico` asset**

Run:

```powershell
Get-Content backend\internal\assets\tray_icon.go
```

Expected: `//go:embed curated.ico`

### Task 4: Run repository verification

**Files:**
- Verify: frontend workspace
- Verify: `backend/`

- [ ] **Step 1: Run the frontend production build**

Run:

```powershell
pnpm build
```

Expected: exit code `0`

- [ ] **Step 2: Run backend tests to verify the embed and tray packages still compile**

Run:

```powershell
cd backend
go test ./...
```

Expected: exit code `0`

- [ ] **Step 3: Inspect the working tree before completion**

Run:

```powershell
git status --short
```

Expected: only the intended icon/doc files are modified or added.
