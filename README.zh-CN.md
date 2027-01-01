<p align="center">
  <img src="icon/curated-wordmark.png" alt="Curated" width="520" />
</p>

<p align="center">
  <a href="README.md">English</a> · 简体中文 · <a href="README.ja-JP.md">日本語</a>
</p>

# Curated

Curated 是一款本地优先的个人媒体库。把存放影片的文件夹加入资料库，就能按海报、演员或标签找片，从上次停下的位置继续播放，也能把喜欢的镜头存回影片详情页。Server 在你的电脑上管理索引和观看记录，浏览器和 Desktop 都可以连接同一个资料库。

[复制给 Agent](docs/guide.md#agent-selections)，在外部对话中按编号讨论选中的资源。

在演员详情管理[个人标签与关联写真](docs/guide.md#actor-tags-and-photo-links)。

## 安装与首次使用

前往 [GitHub Releases](https://github.com/yepHiu/Curated/releases) 下载对应组件。Server 和 Desktop 独立更新，每批发布包含的组件见该批说明。

| 你想做什么 | 安装哪个组件 |
| --- | --- |
| 在 Windows x64 电脑上建立资料库，通过浏览器使用 | 在能访问媒体文件的电脑上安装 **Curated Server**（`Server-Setup`） |
| 在 Windows x64 上使用桌面播放器 | 安装 **Curated Desktop**（`Desktop-Setup`），连接本机或局域网内的 Server |
| 在 Apple Silicon Mac 上使用桌面播放器 | 下载 **Curated Desktop** 的 `macos-arm64.dmg`，连接已有的 Server。原生播放需要 macOS 15 或更高版本 |

首次建库时，在 Server 所在电脑打开 `http://127.0.0.1:8081`（安装版默认地址），进入「设置 → 资料库」，添加影片目录并扫描。扫描完成后，回到「影片」即可浏览。要从另一台设备访问，先开启局域网监听并重启 Server，再用该电脑的局域网地址连接。[Desktop 连接说明](docs/guide.md#desktop-server-connections) · [旧一体包迁移](docs/guide.md#migrating-an-old-all-in-one-installation)

## 资料库里可以做什么

- 在[消息中心](docs/guide.md#message-center)查看当前任务、待处理事项和最近结果。
- **找片与整理**：按演员、标签或收藏浏览。分为多段的影片共用一张海报。打开影片后，可以选择要播放的片段，每段单独保存播放进度。
- **播放与留帧**：在浏览器或桌面播放器中续播，保存剧照和 GIF，再从影片详情页回看。[截帧与片段](docs/guide.md#curated-capture-and-inspection) 在[萃取偏好](docs/guide.md#capture-insights)中查看常截取的作品，可选择让萃取记录影响每日推荐。
- **AI 整理与字幕**：配置 AI 服务后，可以整理标签、翻译标题和简介，也可以从日语音轨生成字幕，或沿用已有字幕时间轴重新翻译。[配置与切换模型](docs/guide.md#ai-task-models) · [字幕使用说明](docs/guide.md#ai-subtitle-recognition-and-translation) · [任务中心](docs/guide.md#task-center)
- **漫画与写真**：在「设置 → 资料库」分别启用这两个 Beta 资料库，添加目录后即可按作品翻页浏览。[漫画与写真指南](docs/guide.md#comic-and-photo-library-beta)

## 从源码运行

准备 Node.js 24、pnpm 11 和 Go 1.25.4 或更高版本。在仓库根目录将 `.env.example` 复制为 `.env`，保留 `VITE_USE_WEB_API=true`。

在第一个终端启动 Server，开发版默认监听 `127.0.0.1:8080`：

```sh
cd backend
go run ./cmd/curated
```

在第二个终端回到仓库根目录，启动 Web 界面：

```sh
pnpm install
pnpm dev
```

打开终端显示的地址，默认是 `http://localhost:5173`。只想用示例数据预览界面时，可跳过 Server，将 `.env` 中的 `VITE_USE_WEB_API` 设为 `false` 后启动或重启 `pnpm dev`。

## 文档与许可

[使用手册](docs/guide.md) · [资料库刷新](docs/guide.md#library-refresh-and-daily-recommendations) · [HTTP API](API.zh-CN.md) · [桌面开发与热更新](docs/guide.md#desktop-test-runs-with-prebuilt-pages) · [构建与测试](docs/ops/2026-04-08-agent-build-and-test.md)

Copyright © 2026 yepHiu 和 Curated 贡献者。Curated 采用 [GPL-3.0-only](LICENSE)，第三方组件沿用各自的许可证。

参与开发的模型包括 Composer 2.5、DeepSeek V4、GPT 5.5、GPT 5.6 Terra sol、Grok 4.6 和 GPT-6。
