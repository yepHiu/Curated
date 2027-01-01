<p align="center">
  <img src="icon/curated-wordmark.png" alt="Curated" width="520" />
</p>

<p align="center">
  English · <a href="README.zh-CN.md">简体中文</a> · <a href="README.ja-JP.md">日本語</a>
</p>

# Curated

Curated is a local-first personal media library. Add your movie folders to browse by poster, actor, or tag, pick up where you left off, and save favorite frames alongside each movie. Server keeps the library index and watch history on your computer. Your browser and the Desktop app can both connect to that library.

[Identify and filter LTX versions](docs/guide.md#ltx-versions) or [manage individual video files](docs/guide.md#manage-individual-video-files).

[Copy a selection for your MCP client](docs/guide.md#agent-selections) to discuss specific items by number.

Manage [personal actor tags and linked photo books](docs/guide.md#actor-tags-and-photo-links) from actor profiles.

## Download and set up your library

Download the component you need from [GitHub Releases](https://github.com/yepHiu/Curated/releases). Server and Desktop update independently. Each release lists the components included in that batch.

| What you want to do | What to install |
| --- | --- |
| Host a library on Windows x64 and use it in a browser | Install **Curated Server** (`Server-Setup`) on the computer that can access your media files |
| Use the desktop player on Windows x64 | Install **Curated Desktop** (`Desktop-Setup`) and connect to Server on this computer or your local network |
| Use the desktop player on an Apple Silicon Mac | Download the **Curated Desktop** `macos-arm64.dmg` and connect to an existing Server. Native playback requires macOS 15 or later |

On the Server computer, open `http://127.0.0.1:8081` (the installed default). Under **Settings → Libraries**, add a movie folder and scan it. Open **All Movies** to browse the results. To connect from another device, enable LAN access, restart Server, and connect using the Server computer’s LAN address. [Desktop connections](docs/guide.md#desktop-server-connections) · [Migrate an old all-in-one installation](docs/guide.md#migrating-an-old-all-in-one-installation)

In **Settings → General → Login startup**, you can [start Desktop and Server independently at sign-in](docs/guide.md#桌面端与服务端开机启动).

## What you can do

- [Transfer registered movies between drives](docs/guide.md#transfer-movies-between-storage-directories) on one Server. Verify copies before switching playback and review originals separately.
- [Repair movie folders](docs/guide.md#repair-movie-folders) on the Server computer. Preview loose videos and artwork paths before applying changes.

- **Add media.** Import movies, comics, and photo collections in one dialog. Curated queues only the newly added files for scanning. Large movie uploads can resume and finish in the background. [Import and recovery](docs/guide.md#添加媒体2026-09-11)
- [Message center](docs/guide.md#message-center) shows active work, items that need attention and recent results.
- **Browse and organize.** Find movies by actor, tag, or favorite. Multi-part movies share one poster. You can choose a part and resume where you left off in that file.
- **Play and capture.** Resume a movie in your browser or the desktop player. Save stills and GIFs and revisit them on the movie’s detail page. [Frame and clip capture](docs/guide.md#curated-capture-and-inspection) See which titles you capture most and optionally use capture history for [daily recommendations](docs/guide.md#capture-insights).
- **Use AI for metadata and subtitles.** Connect an AI service to organize tags, translate titles and descriptions, or generate subtitles from Japanese audio. You can also translate a subtitle track again using its existing timing. [Configure task models](docs/guide.md#ai-task-models) · [Preview and reuse AI results](docs/guide.md#movie-ai-organization-confirmation) · [Subtitles](docs/guide.md#ai-subtitle-recognition-and-translation) · [Task Center](docs/guide.md#task-center)
- **Move a library with its disk.** Export a catalog and its external assets, then verify the mounted media on the new Server. [Library migration](docs/guide.md#moving-an-existing-movie-library-to-another-server)
- **Read comics and browse photo collections.** Enable either Beta library under **Settings → Libraries**, add a folder, and browse each work page by page. [Comic and photo libraries](docs/guide.md#comic-and-photo-library-beta) · [Review AI translations, credits and actor matches](docs/guide.md#book-ai-metadata)
- **Connect an external AI client.** Use [MCP](docs/guide.md#用-mcp-查询与整理资料库) for library queries and snapshot-backed edits. Built-in chat has been retired. [Export archived conversations](docs/guide.md#旧聊天记录) on the Server computer.

## Run from source

[Linux Server and Docker test builds](docs/guide.md#linux-server-and-docker) support x64 and ARM64. See [Intel HLS acceleration](docs/guide.md#intel-核显转码) for Windows, Linux and amd64 Docker. Public images are pending runtime verification.

Use Node.js 24, pnpm 11, and Go 1.25.4 or later. At the repository root, copy `.env.example` to `.env` and keep `VITE_USE_WEB_API=true`.

Start Server in one terminal. The development default is `127.0.0.1:8080`.

```sh
cd backend
go run ./cmd/curated
```

Start the web interface in a second terminal at the repository root.

```sh
pnpm install
pnpm dev
```

Open the address printed in the terminal, usually `http://localhost:5173`. To preview the interface with sample data, you can skip Server. Set `VITE_USE_WEB_API=false` in `.env` and start or restart `pnpm dev`.

## Documentation and license

[Handbook](docs/guide.md) · [Library refresh](docs/guide.md#library-refresh-and-daily-recommendations) · [HTTP API](API.md) · [Desktop development and hot reload](docs/guide.md#desktop-test-runs-with-prebuilt-pages) · [Build and test guide](docs/ops/2026-04-08-agent-build-and-test.md)

Copyright © 2026 yepHiu and Curated contributors. Curated is licensed under [GPL-3.0-only](LICENSE). Third-party components retain their respective licenses.

Models that contributed to development include Composer 2.5, DeepSeek V4, GPT 5.5, GPT 5.6 Terra sol, Grok 4.6, and GPT-6.
