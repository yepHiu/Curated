# 桌面测试入口接入主界面热更新

当前测试 Desktop 加载 `5183` 的预编译页面，即便 `5173` Vite 正在运行也不会收到源码更新。

新增 `pnpm desktop:test:hot`，在既有启动脚本中选择 `5173`，移除子进程环境的 `CURATED_ELECTRON_FRONTEND_DIR`，复用现有 Electron 页面选择逻辑、测试 profile 和开发 Server。启动前检查 Vite 入口；缺少壳层或 Vite 时明确提示准备命令。保留原有静态测试及构建入口，不新增业务 API。

Vite 由独立终端运行，Desktop 退出不关闭共享开发服务。普通主界面 Vue/CSS 由 Vite 更新；Electron、连接页、播放器和 Go 的自动重建重启不在本次范围。切换模式前完全退出旧 Desktop；不同页面来源的登录和本地偏好遵循浏览器隔离。

## 验证记录

- `node --check scripts/dev/start-desktop-test.cjs` 通过。
- `pnpm test:electron electron/frontend-process.test.ts electron/prebuilt-frontend.test.ts`：2 文件、16 项通过。
- 当前测试 Desktop 正常退出后由 `pnpm desktop:test:hot` 启动，实际页面 URL 为 `http://127.0.0.1:5173/`，包含 Vite 客户端。
- 临时向 `src/style.css` 加入无视觉影响的自定义属性，真实 Electron 页面约 4.3 秒后自动取得新值，页面内存标记保留，证明未整页刷新；还原后属性自动消失，源码无残留。这是单次实测，不是性能保证。
