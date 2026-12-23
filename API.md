# Curated 后端 API 使用指南

## AI subtitles — 2026-10-16

All business calls use existing authentication/PIN rules. The write/test/reveal operations below require direct Server-local access; remote authenticated clients can read and download. `fileId` always belongs to the selected movie. Models: `configured-ai`, `qwen-flash`, `qwen-plus`.

| Method / path | Contract |
|---|---|
| `GET /api/subtitles/settings` | Redacted settings: enabled; apiKeyConfigured; translationModel; configuredModel; request-specific canManage. Never returns the key. |
| `PATCH /api/settings` | Optional subtitleProvider: enabled; apiKey; translationModel. Omit apiKey to retain it; explicit empty string clears it. Local only. |
| `POST /api/subtitles/provider/test` | Local; checks saved-key temporary upload authorization only. Does not upload audio or call ASR. |
| `GET /api/library/movies/{movieId}/subtitle-audio-tracks?fileId=…` | Audio-relative index; language/title/codec/channels. |
| `POST /api/library/movies/{movieId}/subtitle-jobs` | Local; JSON requestId (8–128 chars); fileId; translationModel; audioTrack (audio-relative index). Returns 202 job; same request/file reuses existing job. |
| `GET /api/library/movies/{movieId}/subtitle-jobs` | Persisted jobs and validated output metadata. |
| `GET /api/subtitle-jobs/{jobId}` | State; stage; completed/total for that stage; error; timestamps; assets. |
| `POST /api/subtitle-jobs/{jobId}/{cancel or retry}` | Local; durable cancellation or retry from checkpoints. |
| `POST /api/subtitle-jobs/{jobId}/restart` | Local; requeues the same failed/blocked/cancelled job from preparing with the same ID/file/audio track and creation time. Clears progress/errors/expiry, freezes current subtitle defaults/prompt and uses a fresh checkpoint namespace. Existing outputs remain; expired checkpoints are allowed. Already active returns the same job unchanged; another active job for the file or a full queue returns 409. Superseded legacy failures cannot retry/restart. |
| `GET /api/library/movies/{movieId}/subtitles?fileId=…` | Latest usable completed generation for selected file. |
| `GET /api/subtitles/{assetId}/content` | UTF-8 subtitle/text body; optional download=1 attachment. Metadata-backed ID only; size/hash/source validated. |
| `POST /api/subtitles/{assetId}/reveal` | Local; system file browser for registered output, no path input. |

Job states: queued; running; completed; failed; partial_failed; blocked; cancelled. Stages: preparing; extracting; uploading; recognizing; translating; saving; done. Counts belong to the current stage, rather than an invented whole-job percentage. Closing a dialog does not cancel work. Subtitle jobs are not projected to the generic task-center SSE stream; clients poll persisted metadata (UI every two seconds).

Migration 0066 stores metadata in subtitle_jobs; cues/audio are temporary cache checkpoints. Final files are next to the video under sub/. See the handbook and implementation record for recovery/retention and validation limits.

本文档是 Curated 仓库的公开 HTTP API 指南，用于当前 Web 前端、后续 Android App、局域网客户端以及其他衍生项目对接同一个 Go 后端。

本文只描述当前 Go HTTP 后端已经实现的接口，不引入新 API 行为。

实现入口：

- 路由注册：`backend/internal/server/server.go`
- 分散 handler：`backend/internal/server/*.go`
- 后端 DTO / 错误码：`backend/internal/contracts/contracts.go`
- 当前前端调用封装：`src/api/endpoints.ts`
- 当前前端类型：`src/api/types.ts`

最后核对日期：2026-06-07。

## FC2 and movie file selection

2026-10-04 extension, locally verified source:

- `GET /api/library/movies?mode=fc2` returns FC2 only. Explicit ordinary browse modes exclude FC2; trash includes both. Omitted mode retains a shared full-library query. Category filtering precedes pagination and total counting. Saved View filters accept `mode: "fc2"` and `favoriteOnly: true`.
- Movie list items add optional `fileCount`; `GET /api/library/movies/{id}` adds ordered `files: [{ id, partIndex, fileName, location }]`. File IDs are stable, scoped to their movie. Same normalized catalog code appends files; a rescan of the same path is idempotent.
- `partIndex` recognizes explicit numeric part markers, numeric suffixes such as `FC2-PPV-4942041-2.mp4`, and a single A-Z letter attached to a standard catalog code (`STAR-684B-C.mp4` is `STAR-684`, part 2). Separated `-C` / `-UC` version markers do not denote parts; unnumbered files use 0. Import checks compare the resolved indexes, so A and CD1 both identify part 1.
- Pass optional **query `fileId`** to `GET .../{id}/playback`, `GET .../{id}/stream`, `POST .../{id}/playback-session`, `POST .../{id}/native-play`, `POST .../{id}/frame`, `POST .../{id}/clips` and `PUT /api/playback/progress/{movieId}`. For the progress PUT, a JSON `fileId` selects the same part when the query omits it; if both are present the query wins. Omitted fileId preserves old clients by choosing last-played or first file. Unknown/foreign files are rejected before media access. Playback descriptors and history progress items include the actual `fileId`.
- `POST /api/curated-frames` metadata and frame list responses accept/include `fileId`. Omitted capture fileId binds the first file for legacy clients. Clips attached through curatedFrameId must use the same movie/file as the frame. New captures and playback links should always carry fileId. JPG/PNG/WebP exports also embed optional fileId in their metadata.
- Import code checks add optional `fileStatus: "same-code" | "new-part" | "part-exists"`; this is catalog/part-index evidence, separate from physical destination collision checks.

Migration `0064_movie_files.sql` binds old paths/progress/captures to their actual original file. Older index paths already overwritten need rescanning; no new configuration or endpoint is required. File-specific progress is retained while list history has one last-played row per movie.

## User cover from curated frames

2026-12-01. One optional user cover per movie, stored apart from scraped `media_assets`. The HTTP API is not limited to FC2; the current detail entry is.

- `POST /api/library/movies/{movieId}/user-cover/preview` bakes 2–8 curated frames. Body: `{ canvasWidth, canvasHeight, items: [{ frameId, x, y, width, height, z }] }`. Canvas edges are 64–4096. Items stay inside the canvas. Response: `{ previewToken, width, height, imagePath }`. The preview lives in process memory for 15 minutes.
- `GET /api/library/movies/{movieId}/user-cover/preview/{token}` returns that JPEG with `Cache-Control: private, no-store`. A missing or expired token is `409 USER_COVER_PREVIEW_EXPIRED`.
- `POST /api/library/movies/{movieId}/user-cover` saves the cover. Single frame: `{ sourceKind: "single_frame", frameId, crop }`. Composition: `{ sourceKind: "composition", previewToken, crop }`. `crop` is `{ x, y, width, height }` normalized to the full image and must be 2:3. The response is the updated `MovieDetailDTO`.
- `DELETE /api/library/movies/{movieId}/user-cover` removes the user cover and returns the detail with scraped poster URLs. Missing cover is `404 COMMON_NOT_FOUND`.
- Frames must already belong to the movie. Any of the movie's files may supply them. A frame from another movie is `404 USER_COVER_FRAME_NOT_FOUND`. A bad crop or layout is `400 USER_COVER_INVALID`.
- While a user cover exists, `GET .../asset/cover` serves the full frame or baked composition, and `GET .../asset/thumb` serves the 2:3 JPEG. List and detail poster URLs, including derived width variants, use those bytes. Scraped cover and thumb files stay in `media_assets`. Metadata refresh may replace those scraped files and must not change the user cover. `userCover` on the detail DTO is `{ sourceKind, updatedAt }` when active.
- Migration `0072_movie_user_covers.sql`. No new library-config key. Preview images cannot be selected as sources.

## 1. 快速接入

### 1.1 Base URL

所有 HTTP API 都挂在 `/api` 前缀下。

常见地址：

| 场景 | API Base URL |
| --- | --- |
| Go 后端开发模式 | `http://127.0.0.1:8080/api` |
| Vite 前端代理 | 前端同源 `/api`，由 Vite 转发到 `127.0.0.1:8080` |
| 打包后的本机后端 | 通常为 `http://127.0.0.1:8081/api`，以发布配置为准 |
| Android / 局域网客户端 | `http://<运行后端的电脑IP>:<端口>/api`，例如 `http://192.168.1.23:8080/api` |

衍生客户端建议把 Base URL 做成可配置项，并在保存前统一去掉末尾 `/`。

### 1.2 最小连通性检查

```bash
curl http://127.0.0.1:8080/api/health
```

典型返回：

```json
{
  "name": "curated-dev",
  "version": "git.abcdef0",
  "channel": "dev",
  "installerVersion": "0.0.0",
  "transport": "http",
  "databasePath": "C:\\Users\\...\\curated.db"
}
```

### 1.3 Android / 非浏览器客户端建议

Android App 使用 OkHttp、Retrofit、Ktor Client 或其他 HTTP 客户端时，需要注意：

- Base URL 指向服务端电脑 IP：`http://<server-ip>:8080/api`。
- 开发期如果使用明文 HTTP，需要在 Android 网络安全配置中允许对应 IP 的 cleartext traffic。
- PIN 解锁依赖 `Set-Cookie: curated_auth=...; HttpOnly; SameSite=Lax`。非浏览器客户端不需要读取 cookie 内容，但必须用 CookieJar 保存并自动回传 `Cookie`。
- DTO 中的媒体 URL 可能是相对路径，例如 `/api/library/movies/{id}/stream`。客户端必须用后端 origin 解析成绝对 URL：`http://<server-ip>:8080/api/...`。
- 路径参数必须 URL encode，尤其是演员名、影片 ID、精选帧 ID、HLS 文件名。
- 大文件上传、视频播放、图片资源、导出下载不要按 JSON 解析。

## 2. 通用协议约定

### 2.1 成功响应不是统一 envelope

HTTP API 成功时直接返回 DTO 本体，不包 `{ "ok": true, "data": ... }`。

示例：

```json
{
  "items": [],
  "total": 0,
  "limit": 50,
  "offset": 0
}
```

空成功响应使用 `204 No Content`，例如删除、恢复、记录播放、更新播放进度等。

### 2.2 错误响应

失败响应统一返回 `AppError` JSON：

```json
{
  "code": "COMMON_BAD_REQUEST",
  "message": "invalid json body",
  "retryable": false,
  "details": {
    "field": "example"
  }
}
```

字段含义：

| 字段 | 含义 |
| --- | --- |
| `code` | 稳定机器可读错误码 |
| `message` | 面向调用方的简短说明 |
| `retryable` | 后端按状态码推导；`5xx` 通常为 `true` |
| `details` | 可选结构化调试信息 |

常见 HTTP 状态：

| 状态 | 场景 |
| --- | --- |
| `200 OK` | 普通查询 / 更新后返回 DTO |
| `201 Created` | 创建上传会话、添加库路径、创建播放会话 |
| `202 Accepted` | 扫描、导入、刮削等异步任务已接受 |
| `204 No Content` | 操作成功但无响应体 |
| `400 Bad Request` | 参数、JSON、文件、业务前置条件不合法 |
| `401 Unauthorized` | PIN 错误 |
| `404 Not Found` | 资源不存在 |
| `409 Conflict` | 状态冲突，例如扫描进行中、目标文件已存在、回收站状态冲突 |
| `423 Locked` | PIN App Lock 已启用且当前请求没有有效解锁会话 |
| `500 Internal Server Error` | 后端内部错误或运行时能力未配置 |

核心错误码：

| 错误码 | 常见含义 |
| --- | --- |
| `COMMON_BAD_REQUEST` | 请求参数、JSON、文件或字段值不合法 |
| `COMMON_FORBIDDEN` | 请求的浏览器 Origin 或 Host 不在服务端允许范围内 |
| `COMMON_NOT_FOUND` | 资源不存在 |
| `COMMON_INTERNAL` | 后端内部错误 |
| `COMMON_CONFLICT` | 当前状态不允许该操作 |
| `AUTH_LOCKED` | 应用已锁定，需要先解锁 |
| `AUTH_INVALID_PIN` | PIN 校验失败 |
| `AUTH_PIN_REQUIRED_FOR_LAN` | 保留兼容，当前不再返回；局域网访问与 PIN 互相独立 |
| `IMPORT_TARGET_NOT_CONFIGURED` | 未配置默认导入库路径 |
| `IMPORT_TARGET_UNAVAILABLE` | 默认导入库路径不可用 |
| `IMPORT_CONFLICT` | 导入目标文件已存在 |
| `IMPORT_NOT_ENOUGH_SPACE` | 磁盘空间不足 |
| `IMPORT_COPY_FAILED` | 导入复制失败 |
| `IMPORT_SCAN_FAILED` | 文件已导入但后续扫描启动失败 |
| `IMPORT_UPLOAD_PERSIST_FAILED` | 分片已经写盘，但上传范围或会话状态未能持久化；调用方可安全重传同一范围 |
| `IMPORT_UPLOAD_UNRECOVERABLE` | 上传暂存文件或提交结果无法与 SQLite 会话记录安全协调 |
| `IMPORT_UPLOAD_EXPIRED` | 上传会话超过滑动有效期，已进入过期清理流程 |
| `APP_UPDATE_DOWNLOAD_FAILED` | 更新安装包下载失败 |
| `APP_UPDATE_INSTALL_FAILED` | 更新安装启动失败 |
| `CURATED_EXPORT_ACTOR_MISMATCH` | 精选帧导出时 `actorName` 不属于某一帧 |
| `PROVIDER_NOT_FOUND` | 元数据 provider 名称不存在 |
| `PROVIDER_PING_FAILED` | provider 连通性测试失败 |

### 2.3 认证与 Cookie

Curated 的 PIN App Lock 默认可关闭。开启后，除公开端点外，所有 `/api/*` 都需要有效 `curated_auth` cookie。

公开端点：

| Method | Path |
| --- | --- |
| `GET` | `/api/health` |
| `GET` | `/api/auth/status` |
| `POST` | `/api/auth/setup-pin` |
| `POST` | `/api/auth/unlock` |
| `POST` | `/api/auth/lock` |
| `OPTIONS` | 任意路径，用于 CORS preflight |

Cookie：

- 名称：`curated_auth`
- `HttpOnly`
- `Path=/`
- `SameSite=Lax`
- 普通会话使用浏览器 session cookie，服务端保存 idle deadline。
- `trustedForever=true` 会设置约 10 年 `Max-Age` 和 `Expires`，直到当前设备显式 lock 或未来会话管理能力撤销。

客户端处理建议：

- Web：`fetch` 必须带 `credentials: "include"`。
- Android：OkHttp 必须配置 CookieJar；Retrofit 只负责接口声明，cookie 仍由底层 client 管理。
- 收到 `423 AUTH_LOCKED` 时跳转到解锁页或弹出解锁流程，成功后重试原请求。

### 2.4 CORS 与客户端识别 Header

后端 CORS 行为：

- 浏览器 Origin 只有三类会被允许：请求同源、`localhost` / loopback 开发 Origin、主运行时 JSON 中 `corsAllowedOrigins` 配置的精确 Origin。
- 允许的 Origin 返回同值 `Access-Control-Allow-Origin` 与 `Access-Control-Allow-Credentials: true`；不会再对任意 Origin 回显，也不会返回通配符 `*`。
- 未列入允许范围的 Origin 返回 `403 COMMON_FORBIDDEN`，不能读取 API response。
- 非浏览器客户端可以不发送 `Origin`；Host 仍必须符合当前 loopback / LAN 监听策略，避免 DNS rebinding。
- 允许方法：`GET, POST, PUT, PATCH, DELETE, OPTIONS`

允许的请求头：

```text
Content-Type
Authorization
X-Curated-Offset
X-Curated-Chunk-Size
X-Curated-Chunk-SHA256
X-Curated-Client
X-Curated-Client-Version
X-Curated-OS
X-Curated-OS-Version
Sec-CH-UA-Platform
Sec-CH-UA-Platform-Version
```

衍生客户端可发送：

```text
X-Curated-Client: android
X-Curated-Client-Version: 0.1.0
X-Curated-OS: Android
X-Curated-OS-Version: 15
```

这些字段主要用于 `/api/connected-clients` 识别客户端类型，不参与鉴权。

### 2.5 URL、时间、分页

路径参数：

- `movieId`、`sessionId`、`uploadId`、`fileId`、`id`、`name`、`file` 都必须 URL encode。
- 演员名如果包含空格、斜杠、日文、中文，必须 encode。

时间：

- 后端大多数时间字段为 RFC3339 或 RFC3339Nano 字符串。
- `dayKey` 使用本地日历日 `YYYY-MM-DD`。
- 首页推荐使用 UTC 日期 `dateUtc`。

分页：

| 字段 | 含义 |
| --- | --- |
| `limit` | 页大小；不同资源默认值不同 |
| `offset` | 从 0 开始的偏移 |
| `total` | 当前过滤条件下总数 |

列表接口默认：

| 接口 | 默认 `limit` | 上限 |
| --- | --- | --- |
| `GET /library/movies` | 50 | 当前 HTTP handler 不强制上限 |
| `GET /library/actors` | 50 | 当前 handler 不强制上限 |
| `GET /library/actors/merge-audits` | 50 | 100 |
| `GET /insights/breakdown` | 10 | 25 |
| `GET /curated-frames` | 50 | 200 |
| `GET /tasks/recent` | 30 | 最多 100 条 |
| `GET /playback/sessions/recent` | 20 | 当前 handler 不强制上限 |
| `GET /playback/watch-time/daily` | 91 天 | 91 天 |

### 2.6 媒体、Blob 与 Range

这些端点不是 JSON：

| 端点 | 内容类型 |
| --- | --- |
| `GET /api/library/movies/{movieId}/stream` | 视频文件，`http.ServeContent`，支持 Range / 206 |
| `GET /api/library/movies/{movieId}/asset/{kind}` | 本地封面 / 缩略图 |
| `GET /api/library/movies/{movieId}/asset/preview/{index}` | 预览图，可能从本地缓存或远端代理返回 |
| `GET /api/library/actors/{name}/asset/avatar` | 演员头像 |
| `GET /api/playback/sessions/{sessionId}/hls/{file}` | HLS playlist / segment |
| `GET /api/events` | Server-Sent Events (`text/event-stream`) |
| `GET /api/curated-frames/{id}/image` | 精选帧原图 |
| `GET /api/curated-frames/{id}/thumbnail` | 精选帧缩略图 |
| `POST /api/curated-frames/export` | 单图 `image/jpeg` / `image/png` / `image/webp`，多图 `application/zip` |

播放客户端建议：

- 优先调用 `/library/movies/{movieId}/playback` 获取播放描述，不直接拼 stream URL。
- `mode=direct` 时使用 `url` 播放；若为相对路径，按后端 origin 解析。
- `mode=hls` 时使用 `url` 指向的 `.m3u8`，并让播放器继续请求同一 session 下的 segment。
- Android 推荐使用 Media3 / ExoPlayer；直放 URL 支持 Range，HLS URL 需要按标准 HLS 播放。

### 2.7 异步任务

扫描、导入、元数据刮削、部分更新下载流程使用 `TaskDTO`。

通用流程：

1. 调用触发接口，收到 `202 Accepted` 和 `TaskDTO`。
2. 用 `taskId` 轮询 `GET /api/tasks/{taskId}`。
3. 如果只关心最近完成任务，调用 `GET /api/tasks/recent?limit=30`。

实时更新：Web API 客户端可以同时订阅 `GET /api/events`。当前 SSE 流会发送 `hello` 连接确认、`task.updated` 任务快照事件，以及 comment heartbeat；轮询端点仍保留为断线或不支持 SSE 时的 fallback。

任务状态：

| 状态 | 含义 |
| --- | --- |
| `pending` | 已创建但未开始 |
| `running` | 运行中 |
| `completed` | 成功完成 |
| `partial_failed` | 部分失败，例如导入成功但扫描失败 |
| `failed` | 失败 |
| `cancelled` | 已取消 |

`TaskDTO.metadata` 是面向场景的扩展字段，导入任务会包含拷贝进度、目标路径、失败文件等。

## 3. 推荐客户端工作流

### 3.1 启动连接与认证

1. `GET /health` 判断服务端是否可达，并读取版本。
2. `GET /auth/status` 判断是否需要 PIN。
3. 如果 `pinEnabled=true` 且 `unlocked=false`，调用 `POST /auth/unlock`。
4. 后续所有请求都自动带 cookie。
5. 任意 protected 请求返回 `423 AUTH_LOCKED` 时，重新执行解锁流程。

示例：

```bash
curl -i http://127.0.0.1:8080/api/auth/status

curl -i \
  -H "Content-Type: application/json" \
  -d "{\"pin\":\"1234\",\"trustedForever\":true}" \
  http://127.0.0.1:8080/api/auth/unlock
```

### 3.2 浏览影片

1. `GET /library/movies?limit=50&offset=0` 获取影片页。
2. 需要搜索时加 `q`，需要筛选演员或片商时加 `actor` / `studio`。
3. 详情页调用 `GET /library/movies/{movieId}`。
4. 封面、缩略图、预览图直接使用 DTO 中的 URL；相对 URL 解析为后端绝对 URL。
5. 收藏、评分、标签、展示字段覆盖使用 `PATCH /library/movies/{movieId}`。

示例：

```bash
curl "http://127.0.0.1:8080/api/library/movies?q=ABC&limit=24&offset=0"
```

### 3.3 播放影片

1. 调用 `GET /library/movies/{movieId}/playback`。
2. 如果返回 `mode=direct`，将 `url` 传给播放器。
3. 如果返回 `mode=hls`，将 `url` 传给 HLS 播放器。
4. 播放中周期性调用 `PUT /playback/progress/{movieId}`，建议 5 到 15 秒一次或在 pause / background 时保存。
5. 为统计热力图调用 `POST /playback/watch-time/daily`，单次 `watchedSec` 必须 `0 < watchedSec <= 300`。
6. 播放到达业务意义上的“已看”阈值时调用 `POST /library/played-movies/{movieId}`。

示例：

```bash
curl http://127.0.0.1:8080/api/library/movies/MOVIE_ID/playback
```

### 3.4 导入影片

普通导入适合较小文件：

1. `GET /settings` 获取 `defaultImportLibraryPathId`。
2. 如果未配置，通过 `PATCH /settings` 设置默认导入库路径。
3. `POST /import/movies` 上传 `multipart/form-data`。
4. 收到 `TaskDTO` 后轮询任务。

大文件导入推荐分片：

1. `POST /import/movies/uploads` 创建上传会话。
2. 按返回 `chunkSize` 切分文件。
3. 每片调用 `PUT /import/movies/uploads/{uploadId}/files/{fileId}/chunks/{chunkIndex}`。
4. 全部完成后 `POST /import/movies/uploads/{uploadId}/commit`。
5. 用户取消时 `DELETE /import/movies/uploads/{uploadId}`。

### 3.5 扫描与元数据刷新

库扫描：

```bash
curl -X POST \
  -H "Content-Type: application/json" \
  -d "{\"paths\":[\"D:\\\\Library\"]}" \
  http://127.0.0.1:8080/api/scans
```

单片元数据刷新：

```bash
curl -X POST http://127.0.0.1:8080/api/library/movies/MOVIE_ID/scrape
```

按库路径批量刷新：

```bash
curl -X POST \
  -H "Content-Type: application/json" \
  -d "{\"paths\":[\"D:\\\\Library\"]}" \
  http://127.0.0.1:8080/api/library/metadata-scrape
```

### 3.6 精选帧

当前精选帧流程：

1. 播放器截帧后调用 `POST /curated-frames` 保存图片和元数据。
2. 列表页调用 `GET /curated-frames`。
3. 缩略图调用 `GET /curated-frames/{id}/thumbnail`。
4. 原图调用 `GET /curated-frames/{id}/image`。
5. 标签编辑调用 `PATCH /curated-frames/{id}/tags`。
6. 导出调用 `POST /curated-frames/export`，按响应 `Content-Type` 保存文件。

## 4. Endpoint Reference

除 2.3 中列出的公开端点外，本章所有端点都受 PIN App Lock 保护。

### 4.1 Health / Runtime

#### `GET /api/health`

用途：检查后端进程、版本、通道、数据库路径。

认证：公开。

成功：`200 HealthDTO`

字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `name` | string | `curated-dev` 或 `curated` |
| `version` | string | 构建戳、git 标识或 `unknown` |
| `channel` | string | `dev` 或 `release` |
| `installerVersion` | string | 安装包版本；开发态常为 `0.0.0` |
| `transport` | string | 当前为 `http` |
| `databasePath` | string | SQLite 数据库路径 |

#### `GET /api/dev/performance`

用途：开发态性能监控摘要。

成功：`200 DevPerformanceSummaryDTO`

```json
{
  "supported": true,
  "sampledAt": "2026-06-07T12:00:00Z",
  "systemCpuPercent": 12.5,
  "backendCpuPercent": 1.2
}
```

如果运行时没有配置 provider，会返回 `{ "supported": false }`。

### 4.2 Auth / PIN App Lock

#### `GET /api/auth/status`

用途：读取 PIN App Lock 状态和当前请求是否已解锁。

认证：公开。

成功：`200 AuthStatusDTO`

```json
{
  "pinEnabled": true,
  "unlocked": false,
  "setupRequired": false,
  "pinLength": 4,
  "trustedForever": false,
  "sessionTtlMinutes": 60,
  "lanRequiresPin": true,
  "lockOnRestart": true
}
```

`lanRequiresPin` 是旧客户端兼容字段，当前固定为 `true`；Curated 已统一采用全局 PIN 锁，不再提供“本机与 LAN 分叉”的可写策略。

#### `POST /api/auth/setup-pin`

用途：设置初始 PIN，或在已解锁状态下重设 PIN，并创建当前客户端会话。

认证：公开；如果已经启用 PIN，则请求本身必须已解锁。

Body：

```json
{
  "pin": "1234",
  "confirmPin": "1234",
  "sessionTtlMinutes": 60,
  "lockOnRestart": true,
  "trustedForever": false
}
```

约束：

- `pin` 必须是 4 到 8 位数字。
- `confirmPin` 必须一致。
- 成功时设置 `curated_auth` cookie。

成功：`200 AuthStatusDTO`

常见错误：

- `400 COMMON_BAD_REQUEST`：PIN 格式不合法或确认不一致。
- `429 AUTH_RATE_LIMITED`：同一来源连续提交无效设置请求；响应含 `Retry-After` header 与 `details.retryAfterSeconds`。
- `423 AUTH_LOCKED`：已经设置 PIN 且当前请求未解锁。

#### `POST /api/auth/unlock`

用途：校验 PIN 并创建解锁会话。

认证：公开。

Body：

```json
{
  "pin": "1234",
  "trustedForever": true
}
```

成功：`200 AuthStatusDTO`，并设置 `curated_auth` cookie。

错误：

- `401 AUTH_INVALID_PIN`
- `429 AUTH_RATE_LIMITED`：连续 PIN 失败触发指数退避；响应含 `Retry-After` header，body 的 `retryable=true` 且 `details.retryAfterSeconds` 给出建议等待秒数。成功解锁后清除当前 IP 与客户端指纹的失败计数。

#### `POST /api/auth/change-pin`

用途：已解锁状态下修改 PIN。

Body：

```json
{
  "currentPin": "1234",
  "newPin": "5678",
  "confirmPin": "5678"
}
```

成功：`200 AuthStatusDTO`

错误：

- `401 AUTH_INVALID_PIN`：当前 PIN 错误。
- `400 COMMON_BAD_REQUEST`：新 PIN 格式不合法或确认不一致。

#### `POST /api/auth/lock`

用途：撤销当前会话并清除 cookie。

认证：公开。

成功：`200 AuthStatusDTO`

说明：会把当前请求携带的 `curated_auth` 会话从服务端撤销，包括 trusted-forever 会话。

#### `PATCH /api/auth/settings`

用途：更新非秘密安全设置。`pinEnabled: false` 关闭 PIN 锁：清空已存哈希，并撤销全部解锁会话。

认证：需要已解锁会话。

Body：

```json
{
  "pinEnabled": false,
  "sessionTtlMinutes": 60,
  "lockOnRestart": true
}
```

所有字段可选；只发送要修改的字段。重新启用 PIN 必须走 `POST /api/auth/setup-pin`，不能只把 `pinEnabled` 设为 `true`。

成功：`200 AuthStatusDTO`

错误：

- `400 AUTH_PIN_INVALID`：当前 PIN 不正确。
- `400 COMMON_BAD_REQUEST`：JSON 无效，或尚未保存 PIN 哈希就尝试把 `pinEnabled` 设为 `true`。

#### `GET /api/auth/sessions`

用途：列出仍有效的 trusted-forever 会话。返回安全的 `publicId`、IP、User-Agent、创建/最近活动时间和 `current` 标识；不会返回可用作 cookie 的真实 session token。

认证：需要已解锁会话。

成功：`200 AuthSessionsDTO`

```json
{
  "items": [
    {
      "publicId": "safe-public-reference",
      "userAgent": "Mozilla/5.0 ...",
      "ip": "192.168.1.20",
      "createdAt": "2026-07-19T12:00:00Z",
      "lastSeenAt": "2026-07-19T12:30:00Z",
      "trustedForever": true,
      "current": false
    }
  ]
}
```

#### `DELETE /api/auth/sessions/{publicId}`

用途：按非秘密 `publicId` 撤销一个 trusted-forever 会话。撤销当前会话时同时清除 `curated_auth` cookie。

认证：需要已解锁会话。

成功：`200 AuthSessionsDTO`（撤销后的列表）。

错误：`404 COMMON_NOT_FOUND` 表示会话已不存在或已撤销。

#### `POST /api/auth/sessions/revoke-others`

用途：撤销除当前会话之外的所有 trusted-forever 会话；当前是普通短会话时会撤销全部 trusted-forever 会话。

认证：需要已解锁会话。

成功：`200 AuthSessionsDTO`（撤销后的列表）。

### 4.3 Connected Clients

#### `GET /api/connected-clients`

用途：列出当前后端进程生命周期内访问过 API 的客户端。

成功：`200 ConnectedClientsDTO`

```json
{
  "clients": [
    {
      "key": "client-key",
      "ip": "192.168.1.50",
      "port": 53122,
      "hostname": "phone.local",
      "userAgent": "CuratedAndroid/0.1",
      "browser": "Curated Android",
      "os": "Android",
      "osVersion": "15",
      "deviceType": "mobile",
      "accessKind": "remote",
      "isLocalMachine": false,
      "firstSeen": "2026-06-07T12:00:00.000000000Z",
      "lastSeen": "2026-06-07T12:01:00.000000000Z",
      "requestCount": 12
    }
  ],
  "total": 1,
  "localCount": 0,
  "remoteCount": 1,
  "sampledAt": "2026-06-07T12:01:00Z"
}
```

说明：

- 数据只保存在内存中，重启后端会清空。
- 当前最多保留 50 个最近客户端。
- 不采集 MAC 地址。

### 4.4 App Update

这些接口用于桌面打包应用的更新检查。Android 或其他衍生客户端通常只需要忽略或用于展示服务端桌面版本状态。

#### `GET /api/app-update/status`

用途：读取缓存的更新状态。

成功：`200 AppUpdateStatusDTO`

#### `POST /api/app-update/check`

用途：强制向 GitHub Releases 检查最新版本。

成功：`200 AppUpdateStatusDTO`

#### `POST /api/app-update/download`

用途：下载并校验最新 Windows 安装包。

成功：`200 AppUpdateStatusDTO`

错误：

- `409 APP_UPDATE_DOWNLOAD_FAILED`

#### `POST /api/app-update/install`

用途：启动已下载并验证的安装包。

Body：

```json
{
  "mode": "interactive"
}
```

`mode` 可选：`interactive`、`silent`、`verysilent`。

成功：`200 AppUpdateStatusDTO`

错误：

- `400 COMMON_BAD_REQUEST`：body 不合法。
- `409 APP_UPDATE_INSTALL_FAILED`

#### `DELETE /api/app-update/downloaded-installer`

用途：删除已下载安装包并清理状态。

成功：`200 AppUpdateStatusDTO`

`AppUpdateStatusDTO` 关键字段：

| 字段 | 说明 |
| --- | --- |
| `supported` | 当前运行时是否支持更新 |
| `status` | `unsupported`、`up-to-date`、`update-available`、`error` |
| `installedVersion` / `latestVersion` | 本地和远端版本 |
| `hasUpdate` | 是否存在更新 |
| `installerDownloadUrl` / `installerSha256` | 安装包下载和校验信息 |
| `artifactStatus` | `downloading`、`downloaded`、`verified`、`failed`、`installing`、`install-launched` |
| `downloadProgress` | 下载进度百分比 |
| `installReady` | 是否可安装 |
| `releaseNotesSnippet` | GitHub Release 文本摘要 |

### 4.5 Homepage Recommendations

#### `GET /api/homepage/recommendations`

用途：获取 UTC 当日首页推荐快照。

成功：`200 HomepageDailyRecommendationsDTO`

```json
{
  "dateUtc": "2026-06-07",
  "generatedAt": "2026-06-07T00:00:00Z",
  "generationVersion": "v8",
  "heroMovieIds": ["movie-a", "movie-b"],
  "recommendationMovieIds": ["movie-c", "movie-d"],
  "recommendations": [
    {
      "movieId": "movie-c",
      "reasons": [{ "code": "recently_added" }, { "code": "well_rated" }],
      "feedbackEffects": []
    },
    {
      "movieId": "movie-d",
      "reasons": [{ "code": "rediscovery" }],
      "feedbackEffects": [
        {
          "feedbackId": "feedback_0123",
          "targetType": "actor",
          "targetValue": "Actor A",
          "effect": "weight_reduced"
        }
      ]
    }
  ]
}
```

说明：

- 后端按 UTC 日期生成并持久化。
- 同一天重复请求会复用快照，除非算法版本变化或手动刷新。
- `recommendationMovieIds` 保留为兼容、有序 ID 列表；`recommendations` 与其逐项同序且长度相同，提供真实生成理由和命中的降权反馈。
- 每项至少一个 `reasons`。当前 code：`high_user_rating`、`favorite`、`recently_added`、`well_rated`、`rediscovery`、`catalog_discovery`；Mock 的本地偏好算法还可返回 `shared_actor`、`shared_studio`、`shared_tag` 并携带 `entityType/entityValue`。前端只翻译 code，不自行伪造原因。
- `feedbackEffects` 只记录仍保留探索资格的 `less` 降权；影片级 `not_interested` / 活跃 `snooze` 会直接排除候选，因此不会出现在已选条目里。

#### `POST /api/homepage/recommendations/refresh`

用途：强制刷新 UTC 当日推荐。

Body 可选：

```json
{
  "preserveHeroMovieIds": ["movie-a", "movie-b"],
  "excludeRecommendationMovieIds": ["movie-c", "movie-d"]
}
```

成功：`200 HomepageDailyRecommendationsDTO`

刷新只重新生成快照，不会隐式创建任何反馈。

#### `GET /api/homepage/recommendations/feedback`

用途：列出当前有效的显式推荐反馈，按创建时间倒序。过期 `snooze` 不返回。

成功：`200 RecommendationFeedbackListDTO`

```json
{
  "items": [
    {
      "id": "feedback_0123",
      "action": "less",
      "targetType": "actor",
      "targetValue": "Actor A",
      "sourceMovieId": "movie-c",
      "createdAt": "2026-07-21T01:00:00Z",
      "updatedAt": "2026-07-21T01:00:00Z"
    }
  ]
}
```

#### `POST /api/homepage/recommendations/feedback`

用途：创建显式反馈。同 `action + targetType + 规范化 target` 重复提交幂等并返回原记录；最多保留 500 条有效反馈。

请求组合：

| action | targetType | 额外字段 | 语义 |
|---|---|---|---|
| `not_interested` | `movie` | 无 | 永久排除，直到删除反馈 |
| `snooze` | `movie` | `durationDays` 1～365 | 到期前排除 |
| `less` | `actor` / `studio` / `tag` | 无 | 降低权重但保留至少 10% 探索因子 |

所有请求必须带 `sourceMovieId`；影片必须仍在活动库，演员/片商/标签必须真实属于该影片。任意字符串、回收站影片和错误 action/target 组合都会被拒绝。

```json
{
  "action": "snooze",
  "targetType": "movie",
  "targetValue": "movie-c",
  "sourceMovieId": "movie-c",
  "durationDays": 7
}
```

成功：`201 RecommendationFeedbackDTO`。

错误码：`RECOMMENDATION_FEEDBACK_INVALID`、`RECOMMENDATION_FEEDBACK_TARGET_NOT_FOUND`、`RECOMMENDATION_FEEDBACK_LIMIT_REACHED`。

#### `DELETE /api/homepage/recommendations/feedback/{feedbackId}`

用途：撤销一条反馈。成功 `204`；不存在返回 `404 RECOMMENDATION_FEEDBACK_TARGET_NOT_FOUND`。删除只影响推荐生成，不删除影片、演员、标签、评分或观看记录。

### 4.6 Movies

#### `GET /api/library/movies`

用途：分页列出影片。

Query：

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `mode` | string | 留空返回全部活动影片。`fc2` 只含 FC2。`library`、`favorites`、`recent`、`tags` 分别返回普通活动影片、普通收藏、最近 30 天入库的普通影片和普通影片标签视图。`trash` 返回两类影片的回收站。其他值返回 `400 COMMON_BAD_REQUEST` |
| `movieIds` | string | 可选。URL 编码的 JSON 字符串数组，如 `["movie-1","movie-2"]`，含 1～50 项。精确匹配 ID，与其他筛选取交集，沿用列表顺序及分页。未知 ID 无匹配，格式或数量不合规返回 400 |
| `q` | string | 子串搜索标题、番号、片商、简介，不区分大小写 |
| `tag` | string | 精确匹配元数据（INFO/nfo）或用户标签；逗号分隔或多个 `tag` 参数表示全部命中（AND） |
| `actor` | string | 精确匹配演员名；逗号分隔或多个 `actor` 参数表示全部命中（AND，须同时出演；含 alias） |
| `studio` | string | 精确匹配有效片商名；逗号分隔或多个 `studio` 参数表示命中任一（OR） |
| `playState` | string | `all` / `unwatched` / `in-progress` / `completed`；播放进度达到 95% 视为完成 |
| `userRating` | number | 用户本地评分**最低分** 0～5；不使用刮削评分替代。与 `unrated` 同时出现时以未评分为准 |
| `unrated` | boolean | `1` / `true` / `yes` 只返回没有本地用户评分的影片 |
| `resolution` | string | 精确分辨率；`4k` 同时匹配 `4K` / `2160p` / `UHD` / `3840x2160` |
| `addedAfter` | string | RFC3339 或 `YYYY-MM-DD` 入库时间下界 |
| `year` | string | 精确发行年 `YYYY`（1800–3000），或 `unknown` 表示有效年份缺失 |
| `runtime` | string | `short`（&lt;90 分钟）/ `standard`（90–150）/ `long`（&gt;150）；时长未知的影片不匹配 |
| `catalog` | string | `unscraped`：无演员且无元数据标签；`no-cover`：无封面且无缩略图 |
| `limit` | number | 默认 50 |
| `offset` | number | 默认 0 |

成功：`200 MoviesPageDTO`

```json
{
  "orderRevision": 42,
  "items": [
    {
      "id": "movie-1",
      "title": "Example Title",
      "code": "ABC-001",
      "studio": "Studio",
      "actors": ["Actor A"],
      "tags": ["metadata"],
      "userTags": ["favorite"],
      "runtimeMinutes": 120,
      "rating": 4.5,
      "userRating": 5,
      "isFavorite": true,
      "addedAt": "2026-06-07T12:00:00Z",
      "location": "D:\\Library\\ABC-001.mp4",
      "resolution": "1080p",
      "year": 2026,
      "releaseDate": "2026-01-01",
      "coverUrl": "/api/library/movies/movie-1/asset/cover?v=...",
      "thumbUrl": "/api/library/movies/movie-1/asset/thumb?v=..."
    }
  ],
  "total": 1,
  "limit": 50,
  "offset": 0
}
```

说明：

- 普通列表默认排除回收站；`mode=trash` 只返回回收站。
- 活动库按 `added_at DESC, created_at DESC, id ASC` 排序。回收站按 `trashed_at DESC, id ASC` 排序。
- `orderRevision` 为全库分页顺序版本，插入、删除、进出回收站、修改 ID 或排序时间会递增。评分、收藏和标题等字段可在同一版本内变化。客户端跨页发现版本变化时应重新读取。旧版 Server 可省略此字段，客户端回退完整读取。
- 新入库影片的 `addedAt` 为 RFC3339 UTC 时刻；升级会把仅有日期的历史 `addedAt` 回填为当时的 `created_at`。
- `rating` 是有效评分：用户评分优先，否则使用元数据评分。
- `userRating` 仅在存在用户本地评分时返回，供 Saved Views 等功能区分用户信号与刮削评分。
- `tags` 是元数据 / NFO 标签；`userTags` 是本地用户标签。
- `coverUrl`、`thumbUrl`、`previewImages` 可能为相对 API URL。

#### `GET /api/library/movies/{movieId}`

用途：获取影片详情。

成功：`200 MovieDetailDTO`

`MovieDetailDTO` 在列表字段基础上增加：

| 字段 | 说明 |
| --- | --- |
| `summary` | 简介 |
| `previewImages` | 预览图 URL 数组 |
| `previewVideoUrl` | 预览视频 URL |
| `metadataRating` | 元数据评分 |
| `userRating` | 用户评分；无覆盖时省略或为 null |
| `actorAvatarUrls` | 演员名到头像 URL 的映射 |
| `metadataProvider` | 写出当前元数据的刮削源名称；尚未刮削时省略 |

错误：

- `404 COMMON_NOT_FOUND`

#### `PATCH /api/library/movies/{movieId}`

用途：更新影片本地用户态和展示字段覆盖。

Body，所有字段可选，但至少要有一个字段：

```json
{
  "isFavorite": true,
  "rating": 4.25,
  "userTags": ["tag-a", "tag-b"],
  "metadataTags": ["nfo-a"],
  "userTitle": "自定义标题",
  "userStudio": "自定义片商",
  "userSummary": "自定义简介",
  "userReleaseDate": "2026-01-01",
  "userRuntimeMinutes": 118
}
```

清除覆盖：

```json
{
  "rating": null,
  "userTitle": null,
  "userStudio": "",
  "userSummary": null,
  "userReleaseDate": null,
  "userRuntimeMinutes": null
}
```

约束：

- `rating` 范围 `0..5`；`null` 表示清除用户评分。
- `userTags` 和 `metadataTags` 出现时是整表替换；空数组表示清空。
- 用户标签最多 64 个，每个最多 64 个 Unicode 字符，后端会 trim 和去重。
- `userReleaseDate` 必须是 `YYYY-MM-DD`。
- `userRuntimeMinutes` 必须是 `0..99999` 的整数。
- `userSummary` 最多约 120000 字符。
- 回收站影片不能 patch，返回 `409 COMMON_CONFLICT`。

成功：`200 MovieDetailDTO`

#### `DELETE /api/library/movies/{movieId}`

用途：把影片移入回收站。

成功：`204 No Content`

错误：

- `404 COMMON_NOT_FOUND`

#### `DELETE /api/library/movies/{movieId}?permanent=true`

用途：永久删除影片数据库记录和相关磁盘文件。

前置条件：影片必须已经在回收站。

成功：`204 No Content`

错误：

- `400 COMMON_BAD_REQUEST`：影片不在回收站。
- `404 COMMON_NOT_FOUND`

#### `POST /api/library/movies/{movieId}/restore`

用途：从回收站恢复影片。

成功：`204 No Content`

错误：

- `400 COMMON_BAD_REQUEST`：影片不在回收站。
- `404 COMMON_NOT_FOUND`

#### `POST /api/library/movies/{movieId}/reveal`

用途：在服务端机器文件管理器中定位影片文件。

成功：`204 No Content`

说明：这是桌面 / 本机能力。Android 或远程客户端调用只会让服务端电脑打开文件管理器。

#### `GET /api/library/movies/{movieId}/comment`

用途：读取影片备注。

成功：`200 MovieCommentDTO`

```json
{
  "body": "备注正文",
  "updatedAt": "2026-06-07T12:00:00Z"
}
```

无备注时返回：

```json
{
  "body": "",
  "updatedAt": ""
}
```

#### `PUT /api/library/movies/{movieId}/comment`

用途：新增或替换影片备注。

Body：

```json
{
  "body": "备注正文"
}
```

约束：

- 后端会 trim。
- 最多 10000 个 Unicode 字符。
- 回收站影片不能写备注，返回 `409 COMMON_CONFLICT`。

成功：`200 MovieCommentDTO`

#### `GET /api/library/movies/{movieId}/stream`

用途：直放主视频文件。

成功：`200 OK` 或 `206 Partial Content`

说明：

- 支持 `GET` 和 `HEAD`。
- 支持 Range，由 `http.ServeContent` 处理。
- 响应携带基于 `size+mtime` 的强 `ETag`，支持 `If-None-Match` / `If-Range` 再验证。
- 客户端通常不应直接拼接该 URL，而是先调用 `/playback` 获取 descriptor。

#### `GET /api/library/movies/{movieId}/asset/{kind}`

用途：获取影片封面或缩略图。

Path：

| 参数 | 可用值 |
| --- | --- |
| `kind` | `cover`、`thumb` |

成功：图片 bytes。

说明：

- 支持 `GET` 和 `HEAD`。
- `Cache-Control: private, max-age=604800, immutable`

#### `GET /api/library/movies/{movieId}/asset/preview/{index}`

用途：获取第 `index` 张预览图。

Path：

| 参数 | 说明 |
| --- | --- |
| `index` | 从 1 开始 |

成功：图片 bytes。

说明：

- 本地缓存存在时使用本地缓存。
- 本地不存在时，后端可能代理远端预览图源。
- 代理远端时 `Cache-Control: private, no-cache`。

#### `POST /api/library/movies/{movieId}/scrape`

用途：触发单片元数据刷新。

成功：`202 TaskDTO`

错误：

- `400 COMMON_BAD_REQUEST`：影片没有番号或没有视频路径。
- `404 COMMON_NOT_FOUND`
- `409 COMMON_CONFLICT`：影片在回收站。

#### `POST /api/library/metadata-scrape`

用途：按配置库路径批量刷新元数据。

Body：

```json
{
  "paths": ["D:\\Library"]
}
```

成功：`202 MetadataRefreshQueuedDTO`

```json
{
  "queued": 10,
  "skipped": 2,
  "invalidPaths": []
}
```

约束：

- `paths` 至少包含一个路径。
- 路径应匹配已配置的库根。

### 4.7 Played Movies

#### `GET /api/library/played-movies`

用途：获取已播放影片 ID 列表。

成功：`200 PlayedMoviesListDTO`

```json
{
  "movieIds": ["movie-1", "movie-2"]
}
```

#### `POST /api/library/played-movies/{movieId}`

用途：记录影片已播放。

成功：`204 No Content`

错误：

- `404 COMMON_NOT_FOUND`

### 4.8 Actors

#### `GET /api/library/actors`

用途：分页列出演员。

Query：

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `q` | string | canonical 演员名、历史 alias 或演员用户标签子串，不区分大小写 |
| `actorTag` | string | 精确匹配演员用户标签 |
| `sort` | string | `name` 默认；`movieCount` 按参演数量降序 |
| `limit` | number | 默认 50 |
| `offset` | number | 默认 0 |

成功：`200 ActorsListDTO`

```json
{
  "total": 1,
  "actors": [
    {
      "name": "Actor A",
      "avatarUrl": "/api/library/actors/Actor%20A/asset/avatar?v=...",
      "avatarRemoteUrl": "https://...",
      "avatarLocalUrl": "/api/library/actors/Actor%20A/asset/avatar?v=...",
      "hasLocalAvatar": true,
      "movieCount": 12,
      "userTags": ["favorite"]
    }
  ]
}
```

说明：只列出至少有一部 active 影片的 canonical 演员；alias 搜索命中时仍返回 canonical 演员行。

#### `GET /api/library/actors/profile?name={name}`

用途：获取演员资料。

Query：

| 参数 | 必填 | 说明 |
| --- | --- | --- |
| `name` | 是 | canonical 演员名或已归并 alias |

成功：`200 ActorProfileDTO`

```json
{
  "name": "Actor A",
  "avatarUrl": "/api/library/actors/Actor%20A/asset/avatar?v=...",
  "avatarRemoteUrl": "https://...",
  "avatarLocalUrl": "/api/library/actors/Actor%20A/asset/avatar?v=...",
  "hasLocalAvatar": true,
  "summary": "Profile summary",
  "homepage": "https://...",
  "provider": "metatube",
  "providerActorId": "123",
  "height": 160,
  "birthday": "2000-01-01",
  "profileUpdatedAt": "2026-06-07T12:00:00Z",
  "userTags": ["favorite"],
  "externalLinks": ["https://example.com"],
  "aliases": ["Old Actor Name"]
}
```

alias 请求会解析到 canonical profile；响应中的 `name` 始终是 canonical 展示名。旧演员详情 URL、资料库 `actor=` 筛选、头像、标签、外链与刮削入口使用相同解析规则。

#### `GET /api/library/actors/{name}/asset/avatar`

用途：获取本地缓存头像。

成功：图片 bytes。

说明：

- 支持 `GET` 和 `HEAD`。
- `Cache-Control: private, max-age=604800, immutable`

#### `POST /api/library/actors/scrape?name={name}`

用途：触发演员资料刮削。

成功：`202 TaskDTO`

错误：

- `400 COMMON_BAD_REQUEST`：缺少 `name`。
- `404 COMMON_NOT_FOUND`

#### `PATCH /api/library/actors/tags?name={name}`

用途：替换演员用户标签。

Body：

```json
{
  "userTags": ["tag-a", "tag-b"]
}
```

成功：`200 ActorListItemDTO`

约束：同用户标签规则，最多 64 个，每个最多 64 字符；后端 trim、去重。

#### `PATCH /api/library/actors/external-links?name={name}`

用途：替换演员外部链接列表。

Body：

```json
{
  "externalLinks": ["https://example.com/profile"]
}
```

成功：`200 ActorProfileDTO`

约束：

- 最多 16 个链接。
- 每个链接最多 2048 字符。
- 必须是合法 `http` 或 `https` URL。
- 后端 trim、去重。

#### `POST /api/library/actors/merge-preview`

用途：只读预览把一个仍存在的 canonical source 演员归并到现有 target 演员。target 可以使用 canonical 名或已存在 alias；已经归并的 alias 不能再次作为 source。

Body：

```json
{
  "sourceName": "Old Actor Name",
  "targetName": "Canonical Actor Name"
}
```

成功：`200 ActorMergePreviewDTO`

```json
{
  "previewToken": "8d62...",
  "source": {
    "id": 10,
    "name": "Old Actor Name",
    "aliases": ["Older Name"]
  },
  "target": {
    "id": 20,
    "name": "Canonical Actor Name",
    "aliases": []
  },
  "movies": {
    "sourceCount": 8,
    "targetCount": 12,
    "duplicateCount": 2,
    "resultCount": 18
  },
  "userTags": {
    "source": ["source-tag"],
    "target": ["target-tag"],
    "result": ["target-tag", "source-tag"]
  },
  "externalLinks": {
    "source": ["https://source.example"],
    "target": ["https://target.example"],
    "result": ["https://target.example", "https://source.example"]
  },
  "recommendationFeedback": {
    "sourceCount": 1,
    "targetCount": 1,
    "duplicateCount": 1,
    "resultCount": 1
  },
  "curatedFramesAffected": 3,
  "aliasesToMove": ["Old Actor Name", "Older Name"],
  "profileFields": [
    {
      "field": "summary",
      "sourceValue": "Source summary",
      "targetValue": "Target summary",
      "defaultSelection": "target",
      "conflict": true
    }
  ],
  "canApply": true,
  "blockingReasons": [],
  "requiredDecisions": ["summary"]
}
```

预览完全只读。`previewToken` 是覆盖完整预览状态的 opaque SHA-256 token，包括 source/target profile 内部状态、影片 ID、用户标签、外链、alias、演员推荐反馈与会受影响的萃取帧演员 JSON；客户端不得自行生成或解释它。外链合并后超过 16 项、alias/name 冲突等情况返回 `canApply:false` 和 `blockingReasons`，而不是写入任何数据。

#### `POST /api/library/actors/merge`

用途：明确确认并事务化应用一次刚刚预览过的演员归并。

Body：

```json
{
  "sourceName": "Old Actor Name",
  "targetName": "Canonical Actor Name",
  "previewToken": "8d62...",
  "confirm": true,
  "profileDecisions": {
    "summary": "target",
    "provider": "source",
    "providerActorId": "source"
  }
}
```

约束与行为：

- `confirm` 必须为 `true`，并且必须携带最近 preview 返回的 token。
- apply 在同一个 SQLite 事务内重新生成完整 preview；任一相关内容变化都会以 stale preview 拒绝。
- `profileDecisions` 只接受 preview 中列出的字段，值只能是 `source` 或 `target`；以 preview 的 `requiredDecisions` 为准，所有冲突必须显式选择。
- `avatarRemoteUrl` / `avatarLocalPath` 与 `provider` / `providerActorId` 分别为不可拆分的组合。同组必须选择同一侧，否则返回 `ACTOR_MERGE_CONFLICT`、事务零写入。默认整组保留 target；target 整组为空才补 source。双方组内都有资料且组合不同，则整组标记冲突（包括其中一个字段为空的情况），客户端需同时提交两项选择。头像抓取状态随所选头像组保留。
- `movie_actors`、演员用户标签、外链、profile、头像本地状态、aliases、演员推荐反馈与萃取帧演员列表按 preview 规则迁移并去重，然后才删除 source actor。
- 任何步骤失败都会回滚，零部分写入；成功后写入持久化 merge audit。
- 已经作为 target 的 canonical actor 后续仍可继续归并到另一个 canonical actor；历史 audit 保存当时的数字 ID、名称和摘要快照，不钉死活跃演员行。

成功：`200 ActorMergeAuditDTO`

```json
{
  "id": "amrg_0123456789abcdef",
  "sourceActorId": 10,
  "targetActorId": 20,
  "sourceName": "Old Actor Name",
  "targetName": "Canonical Actor Name",
  "previewToken": "8d62...",
  "summary": {
    "movies": {
      "sourceCount": 8,
      "targetCount": 12,
      "duplicateCount": 2,
      "resultCount": 18
    },
    "userTags": ["target-tag", "source-tag"],
    "externalLinks": ["https://target.example", "https://source.example"],
    "aliases": ["Old Actor Name", "Older Name"],
    "recommendationFeedback": {
      "sourceCount": 1,
      "targetCount": 1,
      "duplicateCount": 1,
      "resultCount": 1
    },
    "curatedFramesAffected": 3,
    "profileDecisions": {
      "summary": "target",
      "providerActorId": "source"
    }
  },
  "appliedAt": "2026-07-21T04:00:00Z"
}
```

#### `GET /api/library/actors/merge-audits`

用途：分页读取不可变的演员归并审计。

Query：

| 参数 | 说明 |
| --- | --- |
| `limit` | 默认 50，最大 100 |
| `offset` | 默认 0；负数归零 |

成功：`200 ActorMergeAuditListDTO`，结构为 `{ items, total, limit, offset }`。

演员归并错误码：

| HTTP | Code | 含义 |
| --- | --- | --- |
| `400` | `ACTOR_MERGE_INVALID` | body、确认、字段或 profile decision 非法 |
| `404` | `ACTOR_MERGE_NOT_FOUND` | source 或 target 不存在 |
| `409` | `ACTOR_MERGE_SELF` | source 与 target 解析为同一演员 |
| `409` | `ACTOR_MERGE_SOURCE_IS_ALIAS` | 已归并 alias 被再次作为 source |
| `409` | `ACTOR_MERGE_CONFLICT` | alias/name 或 profile decision 冲突 |
| `409` | `ACTOR_MERGE_STALE_PREVIEW` | preview 后完整相关状态已变化 |
| `409` | `ACTOR_MERGE_LINK_LIMIT` | 合并后外链超过 16 项 |

### 4.9 Playback

#### `GET /api/library/movies/{movieId}/playback`

用途：获取播放描述，客户端应以此作为播放入口。

可选 query：`startPositionSec=1200`——有限非负秒数（支持小数），优先于数据库续播点，在首次 HLS 启动前生效。省略时使用已保存进度；起点达到片长的 95% 时按播放器既有重播规则回到 0。无效值返回 `400 COMMON_BAD_REQUEST`。每次 HLS 请求创建独立 session，调用方在离开或换流后负责 DELETE；取消的请求在启动队列与准备阶段会停止。

可选 query：`clientVideoCodecs=h264,hevc`——逗号分隔的浏览器可解码 mp4 家族视频编码（`h264` / `hevc` / `av1`，别名 `avc1`、`hvc1`/`hev1` 会归一化）。提供时后端只在该集合内判定 mp4/mov 直放（未知编码视为不支持并走 HLS），未提供时保持静态白名单。Webm/Ogg 不受该参数影响。

成功：`200 PlaybackDescriptorDTO`

```json
{
  "movieId": "movie-1",
  "mode": "direct",
  "url": "/api/library/movies/movie-1/stream",
  "mimeType": "video/mp4",
  "fileName": "ABC-001.mp4",
  "durationSec": 7200,
  "resumePositionSec": 120.5,
  "canDirectPlay": true,
  "audioTracks": [],
  "subtitleTracks": []
}
```

字段说明：

| 字段 | 说明 |
| --- | --- |
| `mode` | `direct`、`hls`、`native` |
| `sessionId` | HLS / 推流会话 ID |
| `sessionKind` | 会话类型诊断字段 |
| `url` | 播放 URL，可能是相对路径 |
| `mimeType` | 媒体类型 |
| `transcodeProfile` | 转码档位 |
| `startPositionSec` | 会话媒体时间轴的实际起点；remux 会话为对齐到的关键帧时间，客户端应结合 `resumePositionSec` 做本地微调 |
| `resumePositionSec` | 本次有效续播点，可能来自显式起点或已保存进度 |
| `canDirectPlay` | 是否支持直放 |
| `reasonCode` / `reasonMessage` | 模式选择诊断。常见值：`browser_direct_play_supported`、`browser_container_unsupported`、`browser_codec_unsupported`、`force_stream_push`、`source_timestamps_unstable`（ffprobe `r_frame_rate` 与 `avg_frame_rate` 相差超过约 2%、平均帧率显式为 `0/0`/`N/A`，或片头视频包 PTS 为负；在 stream push 开启时改走 HLS，h264 优先 remux） |
| `audioTracks` / `subtitleTracks` | 音轨 / 字幕轨信息 |

#### `POST /api/library/movies/{movieId}/playback-session`

用途：显式创建播放会话，例如 HLS 推流。

Body：

```json
{
  "mode": "hls",
  "startPositionSec": 120.5
}
```

`mode` 省略时默认为 `direct`。显式 direct 始终返回原文件 `/stream` 描述符，不会因 ForceStreamPush 再启动 HLS；`canDirectPlay` 仍反映源能力，前端需结合本机 codec 能力决定是否可用。

HLS 会话不再按影片 ID 相互替换。新流可播后，调用方释放自己持有的旧 sessionId；同片多客户端不会互相抢占。Manager 默认最多同时准备 2 个、保留 8 个会话，排队与 profile 尝试共用 24 秒期限（内部 Config 可覆盖容量，暂无设置页选项）。旧 session 保留期间也计入容量；容量满时请求等待释放，超时后失败，不驱逐其他客户端。

HLS 推流为 event playlist + fMP4。转码会话会尽量等到约 4 个媒体分片（约 8 秒）进入 playlist，或最多等待 12 秒后仍返回描述符；remux 在首片就绪后即可返回。分片以临时文件写完再 rename，未完成的 `.tmp` 不会被会话文件接口提供。

成功：`201 PlaybackDescriptorDTO`

错误：

- `400 COMMON_BAD_REQUEST`：请求模式或运行时前置条件不满足。
- `404 COMMON_NOT_FOUND`

#### `POST /api/library/movies/{movieId}/native-play`

用途：让服务端机器启动外部本地播放器。

Body 可选：

```json
{
  "startPositionSec": 120.5
}
```

成功：`200 NativePlaybackLaunchDTO`

说明：远程 / Android 客户端调用时，播放器会在服务端电脑上启动，不会在手机上播放。

#### `GET /api/playback/sessions/recent`

用途：列出活跃和最近归档的播放会话。

Query：

| 参数 | 说明 |
| --- | --- |
| `limit` | 默认 20 |

成功：`200 PlaybackSessionListDTO`

#### `GET /api/playback/sessions/{sessionId}`

用途：读取播放会话状态。

成功：`200 PlaybackSessionStatusDTO`

```json
{
  "sessionId": "session-1",
  "movieId": "movie-1",
  "sessionKind": "transcode-hls",
  "transcodeProfile": "libx264",
  "startPositionSec": 120.5,
  "startedAt": "2026-06-07T12:00:00Z",
  "lastAccessedAt": "2026-06-07T12:01:00Z",
  "expiresAt": "2026-06-07T13:00:00Z",
  "state": "running",
  "encoderSpeed": "1.24x",
  "writtenDurationSec": 8.5,
  "lastSeekKind": "swap"
}
```

`encoderSpeed` / `writtenDurationSec` 来自 FFmpeg `-progress`（会话相对时间轴上已写出的时长）。`lastSeekKind` 为 `start`（从头起播）或 `swap`（中段新开会话）；窗口内复用由播放器本地记为 `reuse`，不必上报。

#### `GET /api/playback/sessions/{sessionId}/hls/{file}`

用途：读取 HLS playlist 或 segment。

成功：

- `.m3u8`：`application/vnd.apple.mpegurl`
- `.m4s` / `.mp4`：`video/mp4`（当前会话为 fMP4 HLS）
- `.ts`：`video/mp2t`（兼容旧会话）
- 其他：`http.ServeFile` 自动推断

说明：

- 支持 `GET` 和 `HEAD`。
- 设置 `Cache-Control: no-store, no-cache, must-revalidate`。

#### `DELETE /api/playback/sessions/{sessionId}`

用途：结束 / 删除播放会话。

成功：`204 No Content`

#### `GET /api/playback/progress`

用途：列出已保存播放进度。

成功：`200 PlaybackProgressListDTO`

```json
{
  "items": [
    {
      "movieId": "movie-1",
      "positionSec": 120.5,
      "durationSec": 7200,
      "updatedAt": "2026-06-07T12:00:00Z"
    }
  ]
}
```

#### `PUT /api/playback/progress/{movieId}`

用途：保存单片续播进度。

Body：

```json
{
  "fileId": "file-2",
  "positionSec": 120.5,
  "durationSec": 7200
}
```

`fileId` 可省略。查询参数 `fileId` 与正文同时出现时以查询参数为准；只在正文给出时写入该分片。两者都省略时写入上次播放分片，没有历史则写入首片。不属于该作品的 `fileId` 返回 `404`。

成功：`204 No Content`

错误：

- `404 COMMON_NOT_FOUND`

#### `DELETE /api/playback/progress/{movieId}`

用途：清除单片续播进度。

成功：`204 No Content`

#### `GET /api/playback/watch-time/daily`

用途：读取每日观看时长统计。

Query：

| 参数 | 说明 |
| --- | --- |
| `days` | 默认 91，最大 91 |

成功：`200 PlaybackWatchTimeDailyListDTO`

```json
{
  "items": [
    {
      "dayKey": "2026-06-07",
      "watchedSec": 1800
    }
  ],
  "totalWatchedSec": 1800,
  "activeDays": 1,
  "maxDayWatchedSec": 1800,
  "longestStreakDays": 1
}
```

#### `POST /api/playback/watch-time/daily`

用途：追加一段观看时长。

Body：

```json
{
  "movieId": "movie-1",
  "dayKey": "2026-06-07",
  "watchedSec": 30
}
```

约束：

- `dayKey` 必须是合法 `YYYY-MM-DD`。
- `watchedSec` 必须 `> 0` 且 `<= 300`。
- 同一天同影片会累加。

成功：`204 No Content`

### 4.10 Settings

#### `GET /api/settings`

用途：读取当前设置。

成功：`200 SettingsDTO`

关键字段：

| 字段 | 说明 |
| --- | --- |
| `libraryPaths` | 已配置库根 |
| `defaultImportLibraryPathId` | 默认导入目标库根 ID |
| `backupDirectory` | 最近一次成功创建备份所用的绝对目录；只保存目录，空字符串表示未记住 |
| `player` | 播放器设置 |
| `organizeLibrary` | 扫描后是否整理目录 |
| `autoLibraryWatch` | 是否启用目录监听扫描 |
| `autoActorProfileScrape` | 是否在影片刮削成功后及后台分批检查时自动补刮缺少头像的演员。已有简介等资料会保留。默认关闭。 |
| `autoDownloadUpdates` | 启动更新检查后是否自动下载 |
| `launchAtLogin` | 桌面端是否登录自启 |
| `launchAtLoginSupported` | 当前运行时是否支持登录自启 |
| `lanEnabled` | 是否允许局域网访问；改监听需完全退出后重新打开 |
| `lanListening` | 当前进程是否已经绑定非 loopback 地址 |
| `lanAccessUrls` | 本机私网 IPv4 的 `http://host:port` 候选 |
| `curatedFrameExportFormat` | `jpg`、`webp`、`png` |
| `metadataMovieProvider` | 单一影片元数据 provider |
| `metadataMovieProviders` | 当前可用 provider 列表 |
| `specialistMetadataUnavailable` | 可选。`true` 表示构建未包含兼容库专用来源。PATCH 修改专用 provider、来源链、策略、模式或自动演员抓取时整次请求返回 501。目录监听独立可用。字段缺失沿用旧行为 |
| `metadataMovieProviderChain` | 链式 provider 顺序 |
| `metadataMovieScrapeMode` | `auto`、`specified`、`chain` |
| `metadataMovieStrategy` | `auto-global`、`auto-cn-friendly`、`custom-chain`、`specified` |
| `proxy` | 出站代理设置 |
| `backendLog` | 后端日志设置 |

#### `PATCH /api/settings`

用途：部分更新设置。

Body 示例：

```json
{
  "defaultImportLibraryPathId": "library-path-id",
  "backupDirectory": "D:\\CuratedBackups",
  "curatedFrameExportFormat": "jpg",
  "autoLibraryWatch": true,
  "lanEnabled": false,
  "player": {
    "hardwareDecode": true,
    "hardwareEncoder": "auto",
    "nativePlayerEnabled": false,
    "streamPushEnabled": true,
    "forceStreamPush": false,
    "ffmpegCommand": "ffmpeg",
    "preferNativePlayer": false,
    "seekForwardStepSec": 10,
    "seekBackwardStepSec": 10
  },
  "metadataMovieScrapeMode": "chain",
  "metadataMovieProviderChain": ["provider-a", "provider-b"],
  "proxy": {
    "enabled": true,
    "url": "http://127.0.0.1:7890",
    "username": "",
    "password": ""
  },
  "backendLog": {
    "logDir": "D:\\CuratedLogs",
    "logFilePrefix": "curated",
    "logMaxAgeDays": 14,
    "logLevel": "info"
  }
}
```

成功：`200 SettingsDTO`

约束：

- 至少发送一个支持字段，否则 `400 COMMON_BAD_REQUEST`。
- `curatedFrameExportFormat` 必须是 `jpg`、`webp`、`png`。
- `defaultImportLibraryPathId` 非空时必须存在。
- `backupDirectory` 非空时必须是后端机器上的绝对路径；发送空字符串可清除记忆目录。
- `lanEnabled` 改绑 HTTP 监听需完全退出后重新打开；PIN 不是开启局域网访问的前置条件。
- `metadataMovieProvider` 和 `metadataMovieProviderChain` 中的 provider 必须在 `metadataMovieProviders` 中。
- `metadataMovieScrapeMode` 必须是 `auto`、`specified`、`chain`。
- `metadataMovieStrategy` 必须是 `auto-global`、`auto-cn-friendly`、`custom-chain`、`specified`。
- `proxy.enabled=true` 时 `proxy.url` 不能为空。
- 后端日志 sink 的部分变更需要重启后端才完全生效。

### 4.11 Library Paths / Storage

分支兼容字段 `libraryId` 表示影片逻辑库归属，当前 SQLite 返回 `legacy-movies`。`GET /api/settings` 中的 `libraryPaths[]`、影片目录创建及改名结果、影片列表与详情、`scan.library` 运行时任务 metadata 均可包含该字段。旧服务端可能省略。目录 `id`、影片 `id` 和分片 `fileId` 沿用旧语义。旧接口始终指向兼容库。导入任务也标记该 ID。下面的本机独立库不接受旧 API 的 `libraryId` 参数切换。

<a id="library-views"></a>

#### 组合展示（开发分支，0080）

以下接口沿用会话认证与 Server 本机直连检查，远程和转发请求返回 403。All library 是客户端的默认范围，覆盖当前能访问的来源，无需显式创建或保存。组合仅用于展示，不改变文件读写权限。

| 请求 | 返回与行为 |
| --- | --- |
| `GET /api/library-views` | `paths[]` 含 `key`、`title`、`path`、`mediaType`（`video`、`anime`、`series`、`comic` 或 `photo`）及本机来源的 `owner`。`items[]` 含 `id`、`name`、`sources`。使用响应中的完整 key 关联已有路径 |
| `POST /api/library-views` | 请求示例 `{"name":"周末","sources":["movie:example","comic:example"]}`。201 返回 `{id}` |
| `PUT /api/library-views/{id}` | 同上，全量替换名称与所选路径，200 返回 `{id}` |
| `DELETE /api/library-views/{id}` | 204，仅删除组合及其关联 |

新增视频、漫画或写真目录时会核对其他类型的目录，重复或嵌套返回 409。本机只读目录沿用已有排重检查。已登记的目录可由多个组合重复选择。

名称去首尾空白后为 1–80 字符，保留 All library。至少选择一条有效路径。重复引用、未知路径或无效名称返回 400，组合不存在返回 404，名称冲突返回 409。来源删除后保留组合，空选择显示为空。

影片列表及详情增加可选 `sourcePathIds[]`，包含各分片对应的路径 ID。漫画和写真返回可选 `sourcePathId`。Web 将其与 `movie:`、`comic:`、`photo:` 前缀组合筛选已有缓存。本机来源的 `local:` 键通过独立的根目录标识维持重绑关系。`GET /api/local-libraries/movies` 和 `GET /api/local-libraries/{libraryId}/movies` 支持可选 `viewId`，在分页及剧集分组前筛选。缺省沿用原范围，传入没有匹配记录的 ID 返回空结果。

<a id="local-library-api"></a>

#### 本机影片库（开发分支）

所有路径共用前缀 `/api/local-libraries`，经过已有身份验证和直接本机连接检查。远程和转发请求返回 `403 SERVER_SETTINGS_READ_ONLY`。跨库作品与任务返回 404。参数无效返回 400，目录重叠、重名、并发冲突、尝试移除已索引目录或删除非空库返回 409。新库禁止远程分享及原文件写入。扫描与监听均离线，只有明确授权的手动 Wikidata 请求访问网络。

| 方法与相对路径 | 约定 |
| --- | --- |
| `GET` 根路径 | `{items}`，每库含 `id,name,category,rootCategories?,roots,profile,autoScan,readNfo,readSidecars,allowWikidata,revision,total`。只返回本地库 |
| `POST` 根路径、`PUT /{libraryId}` | 创建或完整替换 `{name,category,rootCategories?,roots,profile,autoScan,readNfo,readSidecars,allowWikidata}`。`category` 可选 `video`、`anime` 或 `series`。创建时省略默认为 `video`，更新时省略保留原分类。`category` 是来源默认分类。可选 `rootCategories` 用绝对目录路径映射到单独的分类，如 `{"/Media/Animation":"anime"}`。键必须属于该来源的 `roots`，值限上述三类。省略保留已设覆盖项，传入与默认分类相同的值可清除覆盖。修改后保留路径标识和组合关联。`roots` 为 1–64 个绝对目录，新增目录必须在线，`profile` 为 `filename` 或 `title-year`。`autoScan` 控制目录监听，`readNfo` 授权同名 NFO，`readSidecars` 授权同名海报与字幕，`allowWikidata` 授权手动查询。四项默认 false，PUT 省略授权字段会撤销相应授权。返回 201 或 200 和 `{id}`。规则修改后可手动重扫 |
| `DELETE /{libraryId}` | 仅删除空库，成功 204，无媒体文件操作 |
| `POST /{libraryId}/scan` | 202 和 `TaskDTO`，类型 `scan.local`。同库运行中返回同一个任务。`metadata.libraryId` 标记归属。部分根目录不存在，或原路径的文件身份变化且已有个人记录时，保留其索引，提交其余扫描结果并报告 `partial_failed`。无个人记录的被替换文件可重新分配 ID。全部不存在时失败 |
| `GET /{libraryId}/tasks/{taskId}` | 仅本次运行的独立任务。完成前轮询，重启后可重扫 |
| `GET /movies`、`GET /{libraryId}/movies` | 分别查询全部本机库或指定库，不含兼容库。未知库 404。`q` 匹配片名、外部编号或 Wikidata 标题及 Q 编号子串。`view` 可选 `all`（默认）、`favorites`、`continue`（`0 < positionSec < durationSec`）和 `series`，其余值返回 400。`limit` 为 1–200，默认 50，`offset` 默认 0。返回 `{items,total}`，一般按片名、年份、库 ID、作品 ID 排序。`series` 按剧名搜索，返回 `{id,libraryId,title,seasons,total,completed,resumeId?}` 列表，`id` 为首集 ID，`resumeId` 为季集顺序中首个未播完且已有进度的 ID。按剧名、库 ID、首集 ID 排序 |
| `GET`、`PATCH /{libraryId}/movies/{movieId}` | 详情包含 `id,libraryId,title,year?,externalId?,hasNfo?,hasPoster?,hasSubtitle?,allowWikidata?,wikidataId?,wikidataTitle?,wikidataDescription?,isFavorite,userRating,positionSec,durationSec`。可提交片名、收藏、0–5 评分及非负秒数。空片名还原自动识别标题 |
| `GET /{libraryId}/movies/{movieId}/stream` | 按归属和根目录读取原文件，支持 HTTP Range。无转码。离线、越界或已知身份不符返回 404 |
| `POST /{libraryId}/relocate` | 提交 `{"roots":{"/old":"/new"}}`，返回 `{total,confirmation}`。核对后提交同一映射和 `confirmation`。只迁移已配置且不存在的原根，目标必须在线且路径无重叠。相对路径、文件长度、目标身份、库修订及索引清单须通过复核。目标缺失、预览过期或路径冲突时拒绝提交。成功 200，所有选中根在同一事务更新，媒体文件无移动 |
| `POST /{libraryId}/movies/{movieId}/native-play` | 严格请求体 `{"confirm":true}`。按服务端已保存的秒数启动本机配置的外部播放器，已看完则从头开始。拒绝客户端指定路径或命令。已发出启动请求返回 204，功能关闭 409，原文件不可用 404。外部播放器不回传观看进度 |
| `POST /{libraryId}/movies/{movieId}/relink` | 首次提交 `{path}`，传入同库已扫描的目标绝对路径，返回 `{from,to,confirmation}`。核对后再提交 `{path,confirmation}` 确认合并，成功返回相同结构。原文件仍存在、目标已编辑或已播放、身份不符、已知大小不同、预览过期均返回 409。目标无个人数据时保留原作品 ID，移除目标索引，不修改原文件 |
| `GET /{libraryId}/movies/{movieId}/poster` | 经授权后返回 `image/jpeg` 或 `image/png`，最多 10 MiB。无授权、文件缺失或格式不符返回 404 |
| `GET /{libraryId}/movies/{movieId}/subtitle` | 经授权后返回 `{format,text}`，格式 `vtt` 或 `srt`，UTF-8 原文最多 2 MiB。无授权或不可用返回 404 |
| `GET /{libraryId}/movies/{movieId}/subtitles` | `{items}` 内每轨含 `{language,format,text}`。无语言标记时 `language` 为空。最多 8 轨，每轨 2 MiB，原文合计 8 MiB。同语言先 `vtt` 后 `srt`。单轨接口返回首个可用结果。未授权或没有可用字幕返回 404 |
| `GET /{libraryId}/movies/{movieId}/sequence` | `{items}` 内每项为 `{id,fileName,title,positionSec,durationSec,partIndex?,season?,episode?}`，按数字排序。分片须同目录。剧集可同目录或位于同根同父目录下的 `Season 01`、`S02` 等季目录，剧名与季号须匹配。季号省略时为 0。超过 2,000 个同组文件、重复序号、孤立分片或无法识别时返回空列表 |
| `POST /{libraryId}/movies/{movieId}/wikidata` | `{entityId,language}` 指定公开 Q 编号和 `zh-CN`、`ja` 或 `en`。手动查询并保存标题与简介，返回更新后的详情。未授权 403，同库忙或授权变化 409，外部查询失败 502 |
| `DELETE /{libraryId}/movies/{movieId}/wikidata` | 只清除该影片关联的 Wikidata 资料，返回更新后的详情。无外部请求 |

开启 `readNfo` 后扫描读取[同名 NFO](docs/guide.md#local-movie-libraries)，`externalId` 形如 `imdb:tt0123`。片名依次采用手改标题、NFO、Wikidata 和文件名。撤销来源会在保存事务中移除相应的派生字段，保留手改标题与观看记录。撤销时根目录集合不变则允许设备离线。列表和详情都携带 `libraryId`，详情、修改、播放仍须使用该库的路径。

#### `POST /api/library/paths`

用途：添加库根路径，并尽量启动首次扫描。

Body：

```json
{
  "path": "D:\\Library",
  "title": "主库"
}
```

成功：`201 AddLibraryPathResponse`

```json
{
  "id": "library-path-id",
  "path": "D:\\Library",
  "title": "主库",
  "firstLibraryScanPending": true,
  "scanTask": {
    "taskId": "task-1",
    "type": "scan",
    "status": "running",
    "createdAt": "2026-06-07T12:00:00Z",
    "progress": 0
  }
}
```

错误：

- `400 COMMON_BAD_REQUEST`：路径为空或不是绝对路径。
- `409 COMMON_CONFLICT`：库路径重复。

#### `PATCH /api/library/paths/{id}`

用途：更新库路径展示标题。

Body：

```json
{
  "title": "新标题"
}
```

成功：`200 LibraryPathDTO`

#### `DELETE /api/library/paths/{id}`

用途：删除库根配置，并清理不再属于任何库根的影片记录。

成功：`204 No Content`

说明：不会删除磁盘上的库目录本身。

#### `POST /api/library/paths/{id}/reveal`

用途：在服务端机器文件管理器中打开库目录。

成功：`204 No Content`

#### `GET /api/library/paths/storage-status`

用途：读取库根存储状态快照。

成功：`200 LibraryPathStorageStatusListDTO`

```json
{
  "items": [
    {
      "libraryPathId": "library-path-id",
      "path": "D:\\Library",
      "title": "主库",
      "status": "online",
      "message": "storage is online",
      "checkedAt": "2026-06-07T12:00:00Z",
      "rootPath": "D:\\",
      "driveType": "fixed",
      "volumeLabel": "Data",
      "fileSystem": "NTFS",
      "identityConfidence": "high",
      "expectedVolumeId": "vol-a",
      "currentVolumeId": "vol-a",
      "canRescan": true,
      "canImport": true
    }
  ]
}
```

状态值：

| 值 | 含义 |
| --- | --- |
| `online` | 目录可达且卷身份匹配 |
| `offline` | 存储根不可用 |
| `volume_mismatch` | 路径解析到不同卷 |
| `path_missing` | 存储存在但库目录缺失 |
| `permission_denied` | 权限不足 |
| `unknown` | 无法分类 |

#### `POST /api/library/paths/storage-status/check`

用途：执行一次新的存储状态检测。

Body 可选：

```json
{
  "libraryPathIds": ["library-path-id"]
}
```

省略或空数组表示检测全部。

成功：`200 LibraryPathStorageStatusListDTO`

#### `POST /api/library/paths/{id}/storage-binding/rebind`

用途：把库根绑定到当前检测到的卷身份，用于恢复 `volume_mismatch`。

成功：`200 LibraryPathStorageStatusDTO`

说明：只有当前路径被识别为 `online` 时才会持久化新绑定。

### 4.12 Movie Imports

#### `POST /api/import/movies/code-check`

用途：导入前按文件名解析番号，检查活动库中是否已有相同或类似条目。只读，不复制文件。

Body：

```json
{
  "names": ["489155.com@SSIS-001-C.mp4", "folder/holiday.mp4"]
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `names` | string[] | 相对路径或文件名，最多 200 条，单条最多 512 个 Unicode 字符 |

成功：`200 ImportMovieCodeCheckDTO`

```json
{
  "items": [
    {
      "name": "489155.com@SSIS-001-C.mp4",
      "extractedCode": "SSIS-001",
      "matches": [
        {
          "movieId": "ssis-001",
          "code": "SSIS-001",
          "title": "Example",
          "matchKind": "exact"
        }
      ]
    }
  ],
  "matchedCount": 1
}
```

`matchKind` 为 `exact`（规范化后相同）或 `similar`（连字符分段前缀变体）。无法解析番号时 `extractedCode` 省略、`matches` 为空数组。回收站影片不参与匹配。无效 body 返回 `400 COMMON_BAD_REQUEST`。

#### `POST /api/import/movies`

用途：普通 multipart 导入影片文件。

Content-Type：`multipart/form-data`

Form fields：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `files` | file，重复 | 影片文件 |
| `relativePath` | string，重复 | 可在每个文件前传入，用于保留目录相对路径 |
| `totalBytes` | string / number | 可选，总字节数，用于进度与磁盘空间预检 |

成功：`202 TaskDTO`

约束与行为：

- 必须先配置 `defaultImportLibraryPathId`。
- 只接受视频扩展名：`.mp4`, `.m4v`, `.mkv`, `.avi`, `.mov`, `.wmv`, `.webm`, `.ts`, `.m2ts`, `.flv`, `.mpeg`, `.mpg`, `.ogv`, `.rmvb`, `.iso`（与目录扫描 / 监听共用同一份白名单，复制进库根的文件同样会被收录）。
- 携带 `totalBytes` 时会先做磁盘空间预检：目标卷剩余空间不足以容纳声明总量（含安全余量）时，直接返回 `400 IMPORT_NOT_ENOUGH_SPACE`，不开始复制。
- 后端复制文件到默认库根，不移动或删除客户端源文件。
- 目标文件已存在则该文件失败，不覆盖。
- 至少成功复制一个文件时会尝试启动受限扫描。
- 成功或部分失败都可能返回 `202 TaskDTO`，客户端要看 `status` 和 `metadata.errorItems`。

导入任务 `metadata` 常见字段：

| 字段 | 说明 |
| --- | --- |
| `targetLibraryPathId` | 目标库根 ID |
| `targetPath` | 目标库根路径 |
| `stage` | `copying`、`completed`、`partial_failed`、`failed` |
| `totalFiles` / `completedFiles` / `failedFiles` | 文件计数 |
| `copiedBytes` / `totalBytes` | 字节进度 |
| `currentFileName` | 当前文件名 |
| `errorItems` | 失败文件数组，含 `fileName`、`code`、`message` |
| `scanTaskId` | 后续扫描任务 ID |
| `scanError` | 扫描启动错误 |

#### `POST /api/import/movies/uploads`

用途：创建可续传 / 分片导入会话。

Body：

```json
{
  "files": [
    {
      "relativePath": "Folder/ABC-001.mp4",
      "size": 1234567890,
      "lastModified": 1710000000000
    }
  ]
}
```

成功：`201 MovieImportUploadDTO`

```json
{
  "uploadId": "upload_0123456789abcdef",
  "targetPath": "D:\\Library",
  "chunkSize": 33554432,
  "bytesReceived": 0,
  "totalBytes": 1234567890,
  "state": "uploading",
  "expiresAt": "2026-07-21T12:00:00Z",
  "recoveryStatus": "ready",
  "files": [
    {
      "fileId": "file_0123456789abcdef",
      "relativePath": "Folder\\ABC-001.mp4",
      "size": 1234567890,
      "bytesReceived": 0,
      "complete": false,
      "state": "pending"
    }
  ],
  "task": {
    "taskId": "task-1",
    "type": "import.movies",
    "status": "running",
    "createdAt": "2026-06-07T12:00:00Z",
    "progress": 0
  }
}
```

说明：

- 默认 chunk size：32 MiB。
- manifest 请求体上限为 2 MiB，最多 10,000 个文件；未知字段、尾随 JSON、重复目标路径、空文件和总大小溢出都会返回 `400 COMMON_BAD_REQUEST`。
- 创建会话前会做磁盘空间预检：目标卷剩余空间不足以容纳 manifest 总量（含安全余量）时，返回 `400 IMPORT_NOT_ENOUGH_SPACE`，不创建暂存文件。
- migration `0029_movie_import_upload_sessions.sql` 把 session、文件、已接收 chunk 范围和清理审计持久化到 SQLite。活跃会话使用 24 小时滑动有效期，每个成功分片会续期。
- `GET` 会话状态与每次 `PUT` 分片的响应中，每个文件带 `chunks` 数组（`index` / `offset` / `size`），列出服务端已持久化的分片范围；续传客户端可据此精确跳过已上传分片。
- staging 目录：`<target-library-root>/.curated-import/<uploadId>/`。
- 后端启动时会从 SQLite 恢复 `uploading` / `committing` 会话及原 task ID，并以 chunk 范围账本重新推导字节计数；不会把预分配文件长度当成已上传字节。
- `recoveryStatus` 为 `ready`、`unavailable` 或 `unrecoverable`。目标盘暂时离线时返回 `unavailable` 并保留会话；盘符恢复后，后续 GET、PUT 或 commit 会重新协调。`recoveryError` 仅在需要诊断时出现。
- janitor 每 15 分钟检查终态、确实过期的活跃会话，以及超过 24 小时且严格匹配 `.curated-import/upload_<16 lowercase hex>` 的孤立目录。每次清理都先写 `movie_import_upload_cleanup_audits`；它不会删除最终目标文件，也不会扫描或删除任意隐藏目录。

#### `GET /api/import/movies/uploads/{uploadId}`

用途：读取上传会话状态。

成功：`200 MovieImportUploadDTO`

#### `PUT /api/import/movies/uploads/{uploadId}/files/{fileId}/chunks/{chunkIndex}`

用途：上传一个文件分片。

Content-Type：`application/octet-stream`

Headers：

| Header | 必填 | 说明 |
| --- | --- | --- |
| `X-Curated-Offset` | 是 | 本分片写入文件的起始字节 offset |
| `X-Curated-Chunk-Size` | 否 | 本分片字节数；如果提供，body 实际大小必须一致 |

成功：`200 MovieImportUploadDTO`

行为：

- `chunkIndex` 必须是非负整数。
- 重复上传同一 `chunkIndex` 且 offset/size 一致时幂等返回当前状态。
- 重复上传同一 `chunkIndex` 但范围不同，返回 `409 COMMON_CONFLICT`。
- 不同 chunk index 的范围不得重叠。
- offset 越界或分片超过文件大小，返回 `400 COMMON_BAD_REQUEST`。
- 非空分片先写入指定范围并完成 `Sync` / `Close`，之后才在 SQLite 事务中记录 chunk 并更新文件与会话计数；如果进程在写盘后、记录前退出，客户端可重传同一范围。

#### `POST /api/import/movies/uploads/{uploadId}/commit`

用途：验证所有文件完整，提交 staging 文件到库根，并启动扫描。

提交前会对全部目标做不覆盖预检，并先把会话持久化为 `committing`。每个成功移动的文件都有 SQLite committed marker；后端重启后可继续未完成提交，也可识别“文件已移动但 marker 尚未写入”的中断窗口。无法安全协调的会话会标记为 `unrecoverable`，不会覆盖冲突文件。

成功：`202 TaskDTO`

错误：

- `400 COMMON_BAD_REQUEST`：上传不完整。
- `409 COMMON_CONFLICT`：会话状态不允许提交或目标文件已存在。

#### `DELETE /api/import/movies/uploads/{uploadId}`

用途：取消分片上传并删除 staging 目录。

成功：`204 No Content`

### 4.13 Scans / Tasks

#### `POST /api/scans`

用途：启动库扫描。

Body 可选：

```json
{
  "paths": ["D:\\Library"]
}
```

说明：

- `paths` 省略或空数组通常表示扫描全部配置库根。
- 如果已有扫描在运行，返回 `409 COMMON_CONFLICT`。

成功：`202 TaskDTO`

#### `GET /api/tasks/recent`

用途：列出最近结束的任务。

Query：

| 参数 | 说明 |
| --- | --- |
| `limit` | 默认 30，最多 100。完成时间降序，同秒按服务端收到终态的顺序倒排 |

成功：`200 RecentTasksDTO`

```json
{
  "tasks": [
    {
      "taskId": "task-1",
      "type": "import.movies",
      "status": "completed",
      "createdAt": "2026-06-07T12:00:00Z",
      "startedAt": "2026-06-07T12:00:01Z",
      "finishedAt": "2026-06-07T12:01:00Z",
      "progress": 100,
      "message": "Movie import completed"
    }
  ]
}
```

#### `GET /api/tasks/{taskId}`

用途：读取单个任务状态。

成功：`200 TaskDTO`

错误：

- `404 COMMON_NOT_FOUND`

#### `GET /api/events`

每个订阅保留 64 条事件。缓冲满时移除最旧事件，并在新 `task.updated` 外层标注 `resync: true`。仍应处理当前任务，同时补查 `GET /api/tasks/recent?limit=100`，按任务 ID 去重。若与上次补查的最新任务失去衔接且已满 100 条，Web 重新读取影片和漫画列表。该接口不保证重放所有历史通知。

用途：订阅后端事件流。当前事件流用于推送任务生命周期快照，前端用它驱动扫描、导入、刮削和目录监听 toast，同时保留 `/tasks/{taskId}` 与 `/tasks/recent` 轮询作为 fallback。

认证：受 PIN App Lock 保护，未解锁时返回 `423 AUTH_LOCKED`。

响应头：

| Header | 值 |
| --- | --- |
| `Content-Type` | `text/event-stream` |
| `Cache-Control` | `no-cache` |
| `Connection` | `keep-alive` |
| `X-Accel-Buffering` | `no` |

连接成功后先发送：

```text
event: hello
data: {"type":"hello"}
```

任务更新事件：

```text
event: task.updated
data: {"type":"task.updated","task":{"taskId":"task-1","type":"scan.library","status":"running","createdAt":"2026-06-28T12:00:00Z","progress":0.4}}
```

服务端还会周期性发送 comment heartbeat。客户端断开后服务端会自动取消订阅；事件投递是非阻塞的，慢客户端可能丢失中间快照，因此客户端仍应保留轮询补偿。

### 4.14 Curated Frames

#### `GET /api/curated-frames`

用途：分页查询精选帧元数据。

按 `(captured_at DESC, id DESC)` 稳定排序。响应可带 `nextCursor`；续页传 `cursor=<nextCursor>`，此时忽略 offset。续页可加 `skipTotal=true`，响应 `total=-1` 表示本页未重新统计，应沿用首屏总数。空页表示结束；非法 cursor 返回 400。

Query：

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `q` | string | 搜索标题、番号、movieId、演员 JSON、标签 JSON、捕获时间、秒数 |
| `actor` | string | 精确匹配演员名 |
| `movieId` | string | 精确匹配影片 ID |
| `tag` | string | 精确匹配标签 |
| `limit` | number | 默认 50，最大 200 |
| `offset` | number | 默认 0 |

成功：`200 CuratedFramesListDTO`

```json
{
  "items": [
    {
      "id": "frame-1",
      "movieId": "movie-1",
      "title": "Example",
      "code": "ABC-001",
      "actors": ["Actor A"],
      "positionSec": 42.5,
      "capturedAt": "2026-06-07T12:00:00Z",
      "tags": ["favorite"]
    }
  ],
  "total": 1,
  "limit": 50,
  "offset": 0
}
```

#### `GET /api/curated-frames/stats`

用途：精选帧总数。

成功：

```json
{
  "total": 123
}
```

#### `GET /api/curated-frames/tags`

用途：精选帧标签 facet。

成功：`200 CuratedFrameFacetListDTO`

#### `GET /api/curated-frames/actors`

用途：精选帧演员 facet。

成功：`200 CuratedFrameFacetListDTO`

facet 返回：

```json
{
  "items": [
    {
      "name": "Actor A",
      "count": 12
    }
  ]
}
```

#### `POST /api/curated-frames`

用途：保存精选帧。

支持两种请求格式。

JSON Body：

```json
{
  "id": "frame-1",
  "movieId": "movie-1",
  "title": "Example",
  "code": "ABC-001",
  "actors": ["Actor A"],
  "positionSec": 42.5,
  "capturedAt": "2026-06-07T12:00:00Z",
  "tags": ["favorite"],
  "imageBase64": "iVBORw0KGgo..."
}
```

Multipart：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `metadata` | string | 上述 JSON 去掉 `imageBase64` 后序列化 |
| `image` | file | 图片 bytes |

约束：

- `id` 和 `movieId` 必填。
- `image` 不能为空，最大 12 MiB。
- `imageBase64` 是标准 base64，不带 `data:image/...;base64,` 前缀。
- `movieId` 必须存在。
- PNG/JPEG 必须可解码，最多 33,177,600 像素；无效图片返回 400，不再将原始无效数据作为缩略图存入。
- 同一 `id` 且 movieId、positionSec、capturedAt、原图字节完全相同，视为重放，返回 204 和 `X-Curated-Replayed: true`；不会覆盖后来编辑的标签。相同 id、不同捕获内容仍返回 `409 COMMON_CONFLICT`。

成功：`204 No Content`

#### `GET /api/curated-frames/{id}/image`

用途：获取精选帧原图。

成功：图片 bytes，`Cache-Control: private, max-age=3600`

#### `GET /api/curated-frames/{id}/thumbnail`

用途：获取精选帧缩略图。

成功：图片 bytes，`Cache-Control: private, max-age=3600`

原图和缩略图均带内容 ETag，支持 `If-None-Match` / 304。缩略图正常路径只向 Go 返回小图，历史缺失记录回退原图。

#### `POST /api/library/movies/{movieId}/frame`

从源文件提取单帧，请求 `{ "positionSec": 42.5 }` 使用绝对媒体秒数；只读取已配置资料库内的主视频。成功为 `200 image/png`，附 `X-Frame-Width` / `X-Frame-Height`，不自动入库；前端再调用萃取帧上传接口。等待上限 20 秒，输出内存上限 32 MiB，像素上限 33,177,600，与片段共享最多 2 个编码工作槽；繁忙返回 429，不可用源返回 404，提取失败返回 422。应用 PIN 保护与其它资料库 API 相同。

#### `POST /api/library/movies/{movieId}/clips`

请求 `{ "startSec": 10, "endSec": 12, "format": "gif", "fps": 10, "width": 640, "curatedFrameId": "frame-id" }`。格式支持 gif（默认）、mp4、webm；区间 0.4–6 秒、fps 1–20、width 160–960。返回 `202 TaskDTO`，type 为 `movie_clip_gif` / `movie_clip_mp4` / `movie_clip_webm`。最多 8 个在途任务、2 个编码任务；排队与执行总期限 2 分钟，超量返回 429；FFmpeg 产物限制 128 MiB。

轮询 `GET /api/tasks/{taskId}`。成功 metadata 包含 artifactUrl/contentType/filename；关联帧产物经 `GET /api/curated-frames/{id}/motion` 获取，未关联产物经 `GET /api/tasks/{taskId}/artifact` 获取并在约 24 小时后清理。根据 contentType 渲染 GIF 图片或 MP4/WebM 视频。

#### `DELETE /api/tasks/{taskId}/clip`

取消仍在排队或编码中的片段任务，返回 204；任务不活跃返回 404。取消会终止对应 FFmpeg，并以失败终态报告；已保存静态帧保留。

#### `PATCH /api/curated-frames/{id}/tags`

用途：替换精选帧标签。

Body：

```json
{
  "tags": ["tag-a", "tag-b"]
}
```

`tags: null` 等价于空数组。

成功：`204 No Content`

#### `DELETE /api/curated-frames/{id}`

用途：删除精选帧。

成功：`204 No Content`

#### `POST /api/curated-frames/export`

用途：导出 1 到 20 张精选帧。

Body：

```json
{
  "ids": ["frame-1", "frame-2"],
  "actorName": "Actor A",
  "format": "jpg"
}
```

字段：

| 字段 | 说明 |
| --- | --- |
| `ids` | 必填；会 trim、去重；最多 20 |
| `actorName` | 可选；用于导出文件名中的演员上下文，必须属于每一帧演员列表 |
| `format` | `jpg` 默认；也支持 `jpeg` alias、`webp`、`png` |

成功响应：

| 数量 | Content-Type | 说明 |
| --- | --- | --- |
| 1 张 | `image/jpeg` / `image/png` / `image/webp` | 单图下载 |
| 多张 | `application/zip` | ZIP 包 |

响应会设置 `Content-Disposition`，客户端应从 header 解析文件名。

错误：

- `400 COMMON_BAD_REQUEST`：缺少 ids、超过 20、format 不支持。
- `400 CURATED_EXPORT_ACTOR_MISMATCH`：`actorName` 不属于某一帧。
- `404 COMMON_NOT_FOUND`：帧不存在或无图。

导出图片会写入 Curated 元数据，包括：

- `title`
- `code`
- `actors`
- `positionSec`
- `capturedAt`
- `frameId`
- `movieId`
- `tags`
- `schemaVersion`
- `exportedAt`
- `appName`
- `appVersion`

### 4.15 Providers / Proxy

#### `POST /api/providers/ping`

用途：检测单个元数据 provider 健康状态。

Body：

```json
{
  "name": "provider-name"
}
```

成功：`200 ProviderHealthDTO`

```json
{
  "name": "provider-name",
  "status": "ok",
  "latencyMs": 123,
  "message": "",
  "errorCategory": "",
  "cooldownUntil": "",
  "consecutiveFailures": 0,
  "avgLatencyMs": 100
}
```

错误：

- `400 COMMON_BAD_REQUEST`：body 不合法或 name 为空。
- `404 PROVIDER_NOT_FOUND`

`status` 可用值：`ok`、`degraded`、`fail`。

`errorCategory` 常见值：

| 值 | 含义 |
| --- | --- |
| `dns_failure` | DNS 失败 |
| `connect_timeout` | 连接超时 |
| `tls_failure` | TLS 问题 |
| `region_restricted` | 地区限制 |
| `hotlink_denied` | 防盗链 / Referer 问题 |
| `provider_empty_result` | provider 无结果 |
| `provider_invalid_content` | 内容不符合预期 |

#### `POST /api/providers/ping-all`

用途：检测所有 provider。

成功：`200 PingAllProvidersResponse`

```json
{
  "providers": [],
  "total": 0,
  "ok": 0,
  "fail": 0
}
```

#### `POST /api/proxy/ping-javbus`

用途：用草稿代理配置或已保存代理配置请求 `https://www.javbus.com/`。

Body 可选：

```json
{
  "proxy": {
    "enabled": true,
    "url": "http://127.0.0.1:7890",
    "username": "",
    "password": ""
  }
}
```

成功：`200 ProxyJavBusPingResponse`

```json
{
  "ok": true,
  "latencyMs": 300,
  "httpStatus": 200,
  "message": ""
}
```

说明：

- 如果省略 `proxy`，使用当前持久化代理设置。
- 出站请求超时约 5 秒。
- 远端连接失败通常仍返回 `200`，但 body 中 `ok=false`。
- `proxy.enabled=true` 且 URL 为空时返回 `400 COMMON_BAD_REQUEST`。

#### `POST /api/proxy/ping-google`

用途：同上，但目标为 `https://www.google.com/`。

成功：`200 ProxyJavBusPingResponse`

### 4.15b Experimental Agent（实验性）

实验性 Agent（见 `docs/plan/2026-08-18-agent-charter.md` 与 `docs/plan/2026-08-19-agent-milestone-plan.md`）。端点都在 PIN 中间件保护内；`library-config.cfg` 的 `aiProvider` 对象（`kind`/`baseUrl`/`apiKey`/`model`/`contextWindow`）经 `GET/PATCH /api/settings` 读写。contextWindow 表示服务商开放的总上下文 tokens，GET 总会返回有效值（缺省为 65536）；PATCH 可省略以保留现值，传入时必须为 32768–2097152 的整数，0/负数/越界/小数/字符串无效。旧配置文件省略或 0 使用默认。示例：`{"aiProvider":{"contextWindow":204800}}`，保存后从下一次聊天快照生效，不改变正在执行的请求。云端 provider 默认对工具结果做路径脱敏。聊天中的写工具只产生预览，应用修改需要用户通过确认接口明确提交。

#### AI 设置与治理（2026-09-06）

正式入口为 Settings → AI。以下路由均受 PIN/CORS 中间件保护，模型工具不能调用设置写入端点。现有 Provider 字段继续通过 `GET/PATCH /api/settings` 保存；`GET /api/settings` 额外返回 `aiGovernance`。

| 方法 | 路径 | 行为 |
| --- | --- | --- |
| GET | `/api/ai/settings` | 返回全局 AI 治理设置 |
| PATCH | `/api/ai/settings` | 部分更新；未知字段、错误类型、非法范围返回 `400 BAD_REQUEST` |
| GET | `/api/ai/usage` | 过滤后的汇总与分页请求记录 |
| GET | `/api/ai/audit` | 分页工具审计，仅元数据 |
| POST | `/api/ai/cleanup` | 按已保存保留期清理到期记录，返回 `{runs,audit,receipts}` 删除数量 |

设置默认值：

```json
{"enabled":false,"readOnly":false,"privacy":"auto","stepLimit":15,"writePerMinute":10,"retentionDays":30}
```

`privacy` 支持 `auto` / `minimal`；步骤 1–30、全局每分钟确认 1–60、保留天数 7–365。保存至 `library-config.cfg.aiGovernance`，并取消正在生成的请求；已接受的确认写事务先完成，再保存策略。禁用时聊天返回 SSE `error` / `AI_DISABLED`；Action/confirm 返回 `403 AI_DISABLED`。只读时写 Action/confirm 为 `403 AI_READ_ONLY`，Gateway 拒绝写预览/应用并记录审计。连通测试与治理查询仍可显式调用。旧浏览器实验开关不会自动赋予全局启用权限。

查询参数：`days`（1–365，默认 30）、`limit`（1–100，默认 25）、`offset`（0–100000，默认 0）、`channel`（省略或 chat/action/test/subtitle/mcp）、`status`。usage 的 status 为 completed/failed/partial/cancelled/needs_input；audit 为 ok/error/previewed/confirmed/rejected，或 failed（匹配 error/rejected）。非法参数返回 400。按时间及 id 降序分页；新请求可能移动 offset 边界，刷新后重新从首页浏览。

usage 返回 `{summary,items,total,limit,offset}`。summary 包含 runs/failed/partial/cancelled/modelCalls/usageCalls/toolCalls、promptTokens/completionTokens/totalTokens、avgDurationMs/avgFirstTextMs。items 包含 id/startedAt/channel/action/sessionId/provider（kind）/model/promptVersion/status/errorCode/durationMs/firstTextMs，以及相同调用数、usage 覆盖数和 token 字段。`firstTextMs` 与平均值无样本时为 null；非流式调用不提供首正文延迟。token 累加值只能在 `usageCalls>0` 时作为已知用量展示；`usageCalls<modelCalls` 表示部分缺失，零覆盖必须显示未知，不能把数字 0 当作已测消耗。此数据不是上下文估算或费用报价。

每轮 Chat、Action、连通测试在收尾记录一行。失败类别含 configuration/authentication/rate_limit/provider_http/network/timeout/cancelled/stream_interrupted/invalid_response/operation_failed/empty_response 和具体 AI 工具错误码；不保存原始错误响应。进入 App 之前被 HTTP 参数验证/PIN 拒绝的请求不计为模型轮次。结束前崩溃不保证统计落库；请求取消时使用独立最多 5 秒上下文保存。

audit 返回 `{items,total,limit,offset}`，条目为 id/createdAt/channel/sessionId/tool/permission/result/errorCode/durationMs，不返回 args_summary 或原始文本。新的审计不再保存原始参数摘要。治理查询和新请求完成会自动清理到期统计、审计及未关联聊天会话的 Action 回执；聊天正文、聊天关联回执继续由删除会话管理。清理不撤销业务修改；未用确认票据继续遵循原 TTL。

#### 只读/快照可写 MCP 服务与管理（2026-11-29）

向本机及已启用局域网中的直连 MCP 客户端（Cursor / Claude Code / Claude Desktop 等）提供 Streamable HTTP 接口。启用 MCP 后默认允许事务级行快照写入，关闭写入立即切换为只读；独立于内置 AI 聊天开关和 LLM Provider。

| 方法 | 路径 | 行为 |
| --- | --- | --- |
| GET | `/api/ai/mcp/settings` | 返回 `MCPSettingsDTO`（含启用状态、`writeEnabled`、`maxWritesPerMinute`、`maxWritesPerBatch`、脱敏级别、令牌脱敏尾号、本机管理标记与当前暴露的工具列表）；直连 LAN 时另含 `lanEndpointUrl`，由服务器 TCP 套接字地址及端口生成；远程只读并隐藏令牌信息 |
| PATCH | `/api/ai/mcp/settings` | 仅本机直连；部分更新 `enabled` / `writeEnabled` / `maxWritesPerMinute`（1–600） / `maxWritesPerBatch`（1–2000） / `privacy`（`sanitized` \| `minimal`）；首次开启且尚无令牌时自动签发并在 `issuedToken` 一次性返回 |
| POST | `/api/ai/mcp/token/rotate` | 仅本机直连；生成并替换新的随机 Bearer Token，磁盘仅保存 SHA-256 哈希，响应 `issuedToken` 一次性返回明文 |
| DELETE | `/api/ai/mcp/token` | 仅本机直连；吊销现有令牌并立即关闭 MCP，保留写入偏好 |
| GET | `/api/ai/mcp/snapshots` | 分页返回 `MCPSnapshotBatchListDTO`（`limit` 1–100，`offset` 0–100000），按创建时间降序列出 MCP 写入快照批次 |
| GET | `/api/ai/mcp/snapshots/{batchId}` | 返回 `MCPSnapshotBatchDetailDTO`，含该批次全部有序行级前后快照（`before`/`after` Diff） |
| POST | `/api/ai/mcp/snapshots/{batchId}/revert` | 仅本机直连；Body `{mode?:"batch"|"to_before", force?:bool}`，按 `id DESC` 事务热回滚整批或回退至该批次之前；默认检测人工事后修改并跳过冲突项，返回 `MCPSnapshotRevertResultDTO` |
| POST | `/api/ai/mcp/snapshots/entries/{entryId}/revert` | 仅本机直连；Body `{force?:bool}`，事务热回滚单条快照记录 |
| POST / DELETE | `/api/mcp` | 标准 MCP Streamable HTTP（JSON-RPC 2.0）；跳过浏览器 Cookie PIN 锁，改由端点强制四重校验：直连本机回环或已启用并正在监听的 LAN（拒绝 `Forwarded`/`X-Forwarded-*`）+ 拒绝非空浏览器 `Origin` + `mcp.enabled=true` + `Authorization: Bearer <token>`；`writeEnabled=false` 时仅暴露 20 个只读工具，`writeEnabled=true` 时额外开放 13 个自动快照保护的非破坏性 SQLite 写入工具（影片个人数据/评论、题材/视图、漫画/写真元数据与评论、演员标签与外链；永久排除删除/回收站/磁盘文件/想看写/系统设置）；全部调用经 `core.Gateway` 脱敏投影、读写分别限流并记入 `ai_tool_invocations`（`channel="mcp"`） |

#### `POST /api/ai/provider/test`（连通性）

用途：用草稿 provider 配置或已保存配置发起一次 chat completion，要求仅回复 pong，验证 OpenAI 兼容端点连通性。探针最多允许 1024 个输出 token、30 秒超时，给推理模型生成最终正文留出额度；空正文仍返回失败。

Body 可选：

```json
{
  "provider": {
    "kind": "openai-compatible",
    "baseUrl": "http://127.0.0.1:11434/v1",
    "apiKey": "",
    "model": "qwen3"
  }
}
```

成功：`200 AIProviderTestResponse`

```json
{
  "ok": true,
  "latencyMs": 812,
  "message": ""
}
```

说明：

- 省略 `provider` 时测试当前持久化配置；出站走已配置的代理，超时约 15 秒。
- 连接失败仍返回 `200`，body 中 `ok=false` 且 `message` 带原因（与 proxy ping 契约一致）。

#### `POST /api/ai/chat`

用途：实验性 Agent Window 的流式对话（E2：只读工具循环 + 会话）。

Body：

```json
{
  "sessionId": "ses_…",
  "locale": "zh-CN",
  "context": {
    "contextVersion": 1,
    "route": "detail",
    "movieId": "…",
    "comicId": "…",
    "photoId": "…",
    "query": "",
    "selectedMovieIds": ["…"],
    "selectedActors": ["Canonical actor name"],
    "selectedComicIds": ["…"],
    "selectedPhotoIds": ["…"],
    "activeFilters": { "query": "…", "tag": "…", "actor": "…", "playState": "unwatched", "runtime": "short", "favorite": true, "readStatus": "reading" },
    "mentions": [{ "kind": "movie", "id": "…", "label": "Hello" }]
  },
  "messages": [
    { "role": "user", "content": "这个月看了多久" }
  ]
}
```

成功：`200 text/event-stream`。事件为 `message_start`（含 `sessionId`/`messageId`）→ 若干 `context_status` / `answer_progress` / `text_delta` / `tool_call_started` / `tool_call_result` / `movie_cards` / `book_cards` / `confirm_required` → `message_done`。失败时以 `error` 事件结束（`AI_PROVIDER_UNAVAILABLE` / `AI_CHAT_FAILED` / `COMMON_NOT_FOUND`）。

说明：

- 消息数上限 50 条、单条 64K runes、总量 256K runes，且必须包含至少一条 `user` 消息，否则 `400 COMMON_BAD_REQUEST`。续聊客户端只需提交本次用户消息；服务端保存该输入后读取最近 200 条 user/assistant 候选记录（工具记录不占额度）。近期消息数为 min(200, floor(24 × W / 65536))，正文预算为输入预算的一半；默认最多 24 条、约 22.4 KiB。本次输入不会被静默截断；省略较早历史时注入范围说明。
- 模型近期窗口之外的消息使用迁移 0052 的会话检查点增量总结；摘要最多 6 KiB、输入数据最多 min(24576, I−2048) 字节，原始历史不变。摘要调用最多 45 秒，历史准备总计最多 60 秒；失败不推进检查点。同一会话的聊天请求串行，等待可取消。
- 每次任务模型调用前，以 messages 与工具 schema 的 JSON UTF-8 字节数估算请求大小；设 W 为 aiProvider.contextWindow：输出预留 O=min(32768, floor(W/4))，输入预算 I=W−O−floor(W/20)，超过 floor(I×0.8) 时自动整理，I 为硬边界。聊天与摘要请求设置 max_tokens=O；独立 Action 与连通测试保持各自限制。最新输入与系统规则原样保留，近期工具批次完整配对；明确的 provider 上下文超限可恢复一次。仍超限时返回 `needs_input` 或已有结果的 `partial`，`reasonCode=context_input_too_large`，提示缩短当前输入并继续同会话。估算不是真实 token/Provider usage。
- 新增 `context_status` 事件：`context:{phase:"compacting"|"ready"|"limited"}`。与其他事件共享单个 message_start、单调 seq；状态保存于 events_json，摘要正文不通过 SSE 公开。旧客户端可忽略此事件。检查点不授予新事实引用或写入权限。
- 省略 `sessionId` 时后端创建会话；省略 `context` 时不注入页面指代。旧 `context`（v0）保持兼容；`contextVersion: 1` 才允许 `selectedMovieIds`、`selectedActors`、`selectedComicIds`、`selectedPhotoIds` 与 `activeFilters`。选择项各最多 8 条、去重并限制长度；影片 / 漫画 / 写真 ID 必须在应用层确认存在且对应库已启用，演员名称会解析为本地规范名，未解析项不会成为本轮工具锚点。`context.mentions` 为 composer `@` 引用（`movie` / `comic` / `photo` / `actor` / `tag`），最多 8 条。
- `activeFilters` 是单次、allowlist 的页面筛选投影，只支持 `query`、`tag`、`actor`、`playState`（`all` / `unwatched` / `in-progress` / `completed`）、`runtime`（`short` / `standard` / `long`）、漫画 `favorite` 与 `readStatus`（`unread` / `reading` / `read`）；它不保存为会话记忆，也不会直接执行底层查询。未知 JSON 字段由标准 JSON 解码忽略；不支持的版本、超量或非法枚举返回 `400 COMMON_BAD_REQUEST`。书库路由只投影书 ID 与书筛选，不会把图册 ID 当作 `movieId`。
- 不再发送模型原始 `thinking_delta`。模型调用前发送 `answer_progress`（无正文），经发布校验后才发送 `text_delta`；取消/断流不发送未核实草稿。服务端每 15 秒发送 SSE 注释心跳；单次模型调用另有 2 分钟期限及 256 KiB 正文/工具参数累积上限。旧客户端忽略新增事件仍可展示最终正文。
- `submit_answer` 为内部只读终结工具，不新增 HTTP 端点。接收 `{items:[{refId,fields?,reasonFacts?}]}`（1–6 条本次查询引用），禁止传入自定义番号、标题、演员等字段值；后端从同一来源快照填入事实。也支持 `{queryRef:"user_input"}` 单独引用用户原文并标注未核实，不产生作品身份。
- 普通正文中的可识别番号/作品链接/已知作品标题必须改用引用；无效草稿最多修正一次，仍失败返回 `partial`、`reasonCode:"answer_rejected"`。正则检测不代表任意自然语言全量事实验证，独立 Action 不受这条发布链路约束。
- `message_done` 可含 `answerEvidence:{version:1,items:[{refId,movieId?,source,tool,retrievedAt,truncated?,fields}]}`；`source` 为 local/provider，`fields` 保存展示事实及来源信息，复用 `events_json` 持久化。引用只在当前请求有效，历史快照只供追溯，下一轮需重新读取。聊天 `FirstTextMs` 为首个发布正文的耗时。
- 单轮工具步数默认不限（0）；用户设置正上限后触顶返回 `partial/tool_step_limit`，不再调用模型。修正不绕过步骤和上下文预算。
- provider 未配置（缺 `baseUrl`/`model`）时以 `AI_PROVIDER_UNAVAILABLE` 的 `error` 事件返回。
- 推荐或点名具体影片优先调用 `submit_answer`。兼容 UI 投影工具 `present_movies`（最多 6 个已在本轮检索到的 `movieId`）。成功后额外发出 `movie_cards`（`movies: [{ movieId, title, code, actors, coverUrl, thumbUrl, reason }]`），前端在助手回复下渲染可点击横条卡片。未知或本轮未读取本地资料的 ID 被拒绝，不会出卡；自由文本 `reason` 不再显示。库外源站作品（`search_provider_titles` 且 `inLibrary=false`）没有 `movieId`，不能用于 `present_movies`。
- 漫画 / 写真在已配置对应路径时使用独立工具：`search_comics` / `get_comic_detail` / `present_comics`，以及 `search_photos` / `get_photo_detail` / `present_photos`。呈现成功后额外发出 `book_cards`（`books: [{ kind, comicId?, photoId?, title, coverUrl, tags }]`，最多 6 张）。书卡不包含存储路径。本轮未读取过标题或封面的 ID 被拒绝；不能把书 ID 交给 `present_movies` 或 `submit_answer`。未配置对应路径时返回 `COMIC_LIBRARY_DISABLED` / `PHOTO_LIBRARY_DISABLED`。
- `get_movie_detail` / `get_actor_profile` 在已刮削时带 `homepage`；影片另有 `metadataRating`、`metadataProvider`。
- `search_provider_titles` 只接受本轮已见的 `actorName` 和/或 `movieId`（含页面 context / `@` 引用），禁止自由文本 `query`。底层走已配置刮削源站检索并对账本地番号；失败留在工具结果内。
- `get_source_page` 只接受本轮工具结果里出现过的 https `homepage` / `externalLinks`；拒绝非 https、私网与允许名单外跳转；抽出可见文本约 32KiB。
- 写工具 `save_movie_comment` / `save_comic_comment` / `save_photo_comment` / `update_movie_display_overrides` / `update_comic_title` / `update_photo_title` / `create_saved_view` 只产生 preview。成功后额外发出 `confirm_required`（`changes` / `confirmToken` / `expiresAt` / `arguments`）并结束本轮；真正写入走 `POST /api/ai/confirm`，chat 通道的模型不能自行 apply。冲突返回 `409 AI_WRITE_CONFLICT`。

#### `POST /api/ai/actions/{name}`

用途：实验性就地 Action（E3）。`name` 为 `polish_comment`、`translate_summary`、`translate_title` 或 `insights_narrative`。无会话循环。

后端总期限为 2 分钟；Web 适配同样提供 2 分钟超时和可取消 signal。聊天流式请求由 Web 适配在连续 90 秒无数据时取消，并将缺失 `message_done` 的 EOF 视为中断；客户端保留部分回复，不自动重放确认写入。

- `polish_comment`：笔记润色，经 `save_movie_comment` / `save_comic_comment` / `save_photo_comment` preview。模型自识别原文语言并同语言润色。Body 三选一：`{ "movieId", "body?" }`、`{ "comicId", "body?" }` 或 `{ "photoId", "body?" }`。未配置对应路径时返回 `COMIC_LIBRARY_DISABLED` / `PHOTO_LIBRARY_DISABLED`。
- `translate_summary`：把当前展示简介翻译到界面语言，经 `update_movie_display_overrides` 写入 `userSummary`，永不改刮削列，也不改标题。Body：`{ "movieId", "body?", "locale?" }`。
- `translate_title`：翻译当前展示标题到界面语言，不改简介。影片走 `update_movie_display_overrides` 写 `userTitle`；漫画 / 写真走 `update_comic_title` / `update_photo_title` 写独立 `user_title`。Body 三选一：`{ "movieId", "body?", "locale?" }`、`{ "comicId", "body?", "locale?" }` 或 `{ "photoId", "body?", "locale?" }`。未配置对应路径时返回 `COMIC_LIBRARY_DISABLED` / `PHOTO_LIBRARY_DISABLED`。`translate_summary` 仍只服务影片。
- `insights_narrative`：只读解读，无确认卡。后端先调 insights 聚合再生成文本。Body：`{ "range?", "timezone?", "locale?" }`。

成功：`200 AIActionPreviewDTO`。写类含 `confirmToken`（无改动时 `noop: true`）。`insights_narrative` 只返回 `proposedText` 且 `noop: true`。未配 provider 为 `400 AI_PROVIDER_UNAVAILABLE`。未知 name 为 `404`。

#### `POST /api/ai/confirm`

用途：用户确认后执行已 preview 的写工具。Body：`{ "sessionId", "name", "arguments", "confirmToken" }`。`arguments` 须与 preview 语义一致（确认前会规范化 JSON）。

成功：`200 AIToolApplyDTO`（`ok`、`name`、`data`，重复成功确认另含 `replayed: true`）。尚未成功的 token 无效/过期/参数漂移为 `400 AI_CONFIRM_EXPIRED`；已存在回执但 session/tool/规范化参数绑定不匹配同样为 `400 AI_CONFIRM_EXPIRED`。确认前零写入。笔记、标题、简介的预览旧值由服务端绑定到确认票据；apply 在 SQLite 事务中比较，内容已变化时返回 `409 AI_WRITE_CONFLICT`，无部分写入。

成功写入与 `ai_apply_receipts` 回执在同一事务提交。相同 token/session/tool/规范化参数的重试直接返回当时结果，不重复写入，后端重启后仍可恢复；失败和过期的未执行票据不能借此重试执行。回执保存 token 的 SHA-256 而非原始 token。确认请求被接受后，即使客户端断连也会在有界写入期限内继续收口。`data` 是提交时快照：笔记含 body/updatedAt，展示字段含 id 及本次改变的 title/summary，保存视图含创建结果。`replayed: true` 时编辑器重新读取当前资料，避免用历史结果覆盖后续人工修改。删除聊天同步清除其回执；独立 Action 回执当前无自动保留期清理。

#### `GET /api/ai/sessions`

用途：列出最近的 Agent 会话（默认最多 20 条，按 `updatedAt` 降序）。

成功：`200 AIChatSessionListDTO`

#### `POST /api/ai/sessions`

用途：创建空会话。Body 可选 `{ "title": "…" }`。

成功：`201 AIChatSessionDTO`

#### `GET /api/ai/sessions/{sessionId}`

用途：读取会话消息页，每页最多 80 条存储记录。首次不传 cursor 返回最新页；将响应的 `nextCursor` 原样作为 `?cursor=…` 传回即可读取更早页，省略 `nextCursor` 表示到底。游标是不透明字符串，Web API 按 `(seq,id)` 严格向前翻页，新增消息不移动旧页边界；每页仍按时间正序展示。非法游标返回 `400 COMMON_BAD_REQUEST`。

新 assistant 记录可带 `events`（工具结果、影片卡、证据、实体解析、确认预览和完成状态）；不包含可用于写入的 confirmToken 或 arguments。确认事件可带不可执行的 `receiptId`，查询历史时根据已提交回执回填 `applied: true`。已应用预览显示已应用；其余历史预览仅展示，需要重新生成后确认。旧消息没有 events 时保持兼容，工具成功状态未知；回执实现前的历史操作不能补出可信的成功状态。

成功：`200 AIChatSessionDetailDTO`；不存在时 `404 COMMON_NOT_FOUND`。

#### `DELETE /api/ai/sessions/{sessionId}`

用途：删除一个会话、其消息及对应的 AI apply 回执；不会撤销该会话之前已确认的业务修改。

成功：`204`；不存在时 `404 COMMON_NOT_FOUND`。

### 4.16 Maintenance Backups

以下三个端点都需要已解锁的 PIN 会话，只接受运行 Curated 后端那台机器上的绝对路径。请求 body 上限为 64 KiB，未知字段、尾随 JSON、相对路径和空路径都会以 `400 BACKUP_INVALID_REQUEST` 拒绝。它们不会替换正在使用的数据库，也没有在线 restore 端点。

#### `POST /api/maintenance/backups`

用途：从运行中的 SQLite 创建一致 `.curated-backup` 包。目标文件已存在时绝不覆盖。

Body：

```json
{
  "destinationPath": "D:\\Backups\\curated-20260720.curated-backup"
}
```

成功：`201 BackupManifestDTO`

```json
{
  "format": "curated-backup",
  "formatVersion": 1,
  "createdAt": "2026-07-20T03:00:00Z",
  "appVersion": "1.4.11",
  "appChannel": "release",
  "scope": {
    "databaseIncluded": true,
    "libraryConfigIncluded": true,
    "userAssetsIncluded": false,
    "mediaFilesIncluded": false
  },
  "schemaMigrations": ["0001_init.sql"],
  "files": [
    {
      "kind": "database",
      "path": "database/curated.db",
      "sizeBytes": 1048576,
      "sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    }
  ]
}
```

错误：

- `409 BACKUP_CONFLICT`：目标包已经存在。
- `500 BACKUP_CREATE_FAILED`：快照、完整性检查、打包或落盘失败。
- `503 BACKUP_CREATE_FAILED`：备份服务未装配。

#### `POST /api/maintenance/backups/verify`

用途：验证已有包的 manifest、声明文件、大小、SHA-256、SQLite `quick_check`、`foreign_key_check` 与 migration 一致性。

Body：

```json
{
  "backupPath": "D:\\Backups\\curated-20260720.curated-backup"
}
```

成功：`200 BackupVerificationDTO`。包内容无效但仍可读取时返回 `200` 和 `valid=false`，并在 `errors` 中列出完整诊断；文件无法打开或执行验证时返回 `400 BACKUP_VERIFY_FAILED`。

```json
{
  "valid": true,
  "checkedAt": "2026-07-20T03:01:00Z",
  "manifest": {
    "format": "curated-backup",
    "formatVersion": 1,
    "createdAt": "2026-07-20T03:00:00Z",
    "appVersion": "1.4.11",
    "appChannel": "release",
    "scope": {
      "databaseIncluded": true,
      "libraryConfigIncluded": true,
      "userAssetsIncluded": false,
      "mediaFilesIncluded": false
    },
    "schemaMigrations": ["0001_init.sql"],
    "files": [
      {
        "kind": "database",
        "path": "database/curated.db",
        "sizeBytes": 1048576,
        "sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
      }
    ]
  },
  "databaseIntegrity": {
    "quickCheck": "ok",
    "foreignKeyViolations": 0
  },
  "errors": [],
  "warnings": []
}
```

#### `POST /api/maintenance/backups/preflight`

用途：在不写目标数据库的前提下，验证备份并检查当前目标数据库/配置、未来未知 migration、所需空间和可用空间。

Body 与 verify 相同。

成功：`200 BackupRestorePreflightDTO`。不满足恢复条件时仍返回结构化 `canRestore=false`、`errors` 和 `warnings`；无法读取或执行预检时返回 `400 BACKUP_PREFLIGHT_FAILED`。

```json
{
  "canRestore": true,
  "checkedAt": "2026-07-20T03:02:00Z",
  "verification": {
    "valid": true,
    "checkedAt": "2026-07-20T03:02:00Z",
    "manifest": {
      "format": "curated-backup",
      "formatVersion": 1,
      "createdAt": "2026-07-20T03:00:00Z",
      "appVersion": "1.4.11",
      "appChannel": "release",
      "scope": {
        "databaseIncluded": true,
        "libraryConfigIncluded": true,
        "userAssetsIncluded": false,
        "mediaFilesIncluded": false
      },
      "schemaMigrations": ["0001_init.sql"],
      "files": [
        {
          "kind": "database",
          "path": "database/curated.db",
          "sizeBytes": 1048576,
          "sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        }
      ]
    },
    "databaseIntegrity": {
      "quickCheck": "ok",
      "foreignKeyViolations": 0
    },
    "errors": [],
    "warnings": []
  },
  "targetDatabase": "D:\\Curated\\curated.db",
  "targetDatabaseExists": true,
  "targetConfig": "D:\\Curated\\library-config.cfg",
  "targetConfigExists": true,
  "requiredBytes": 2097152,
  "availableBytes": 10737418240,
  "availableBytesKnown": true,
  "unsupportedMigrations": [],
  "errors": [],
  "warnings": ["backup does not include media source files"]
}
```

真正恢复必须完全退出 Curated 后，通过 `curated -maintenance backup-restore ... -confirm-restore` 离线执行；成功恢复会保留 `.pre-restore-*` 数据库和配置回滚副本。

### 4.17 Library Health and Repair

以下端点都受现有 PIN 中间件保护。健康扫描默认只读；扫描与修复严格分离，不会在诊断阶段删除、覆盖、重新刮削或重扫。Settings → Maintenance 在 Web API 模式下提供扫描、JSON 导出、元数据修复确认和限定清理确认；Mock 模式明确禁用这些后端能力。

#### `POST /api/library/health/scan`

用途：生成当前时点的资料库健康快照。可选 query `findingLimit=1..5000` 控制返回的明细条数；完整分类计数不会因明细截断而丢失。

成功：`200 LibraryHealthReportDTO`

```json
{
  "scannedAt": "2026-07-20T05:45:00Z",
  "status": "attention",
  "database": {
    "quickCheckOk": true,
    "quickCheckMessages": ["ok"],
    "foreignKeyOk": true,
    "foreignKeyCount": 0
  },
  "storageStatuses": [],
  "summary": {
    "totalFindings": 1,
    "criticalFindings": 0,
    "warningFindings": 1,
    "infoFindings": 0,
    "skippedOfflineFiles": 0,
    "categoryCounts": { "metadata_failed": 1 }
  },
  "findings": [
    {
      "id": "health_0123456789abcdef01234567",
      "category": "metadata_failed",
      "severity": "warning",
      "entityType": "movie",
      "entityId": "abc-001",
      "label": "ABC-001",
      "path": "D:\\Media\\ABC-001.mp4",
      "message": "metadata provider timed out",
      "repairActions": ["rescrape_metadata", "export_diagnostics"]
    }
  ],
  "truncated": false
}
```

稳定类别包括 `database_integrity`、`foreign_key_violation`、`storage_unavailable`、`source_missing`、`source_unreadable`、`source_empty`、`asset_missing`、`asset_download_failed`、`duplicate_code`、`duplicate_source`、`orphan_user_state`、`metadata_missing`、`metadata_failed`、`movie_poster_missing`、`actor_avatar_missing` 与 `import_staging_residue`。finding ID 由类别、实体和路径稳定生成。

离线、卷不匹配、路径缺失或权限异常的库根只报告根级问题，并跳过其下影片、资源和演员头像的逐文件检查；`skippedOfflineFiles` 记录跳过量，避免把断开的外置盘误报为文件已删除。`.curated-import` 只检查第一层；只有未登记、非 symlink 且严格命名为 `upload_<16 lowercase hex>` 的目录才会得到 `cleanup_import_staging` 建议。

#### `POST /api/library/health/repairs`

用途：对当前仍存在的 `metadata_missing` / `metadata_failed` finding 启动显式确认、持久化且有界的元数据修复队列。后端每次最多 100 项，Settings 每批最多 25 项。

Body：

```json
{
  "action": "rescrape_metadata",
  "categories": ["metadata_failed"],
  "findingIds": ["health_0123456789abcdef01234567"],
  "limit": 25,
  "confirm": true
}
```

成功：`202 LibraryHealthRepairDTO`。父任务类型为 `library.health.repair`；每个影片使用独立 `scrape.movie` 子任务，`GET /api/library/health/repairs/{repairId}` 可持续读取持久化的逐项状态、child task ID、错误和时间戳。

```json
{
  "repairId": "repair-1",
  "taskId": "library.health.repair-1",
  "action": "rescrape_metadata",
  "categories": ["metadata_failed"],
  "status": "running",
  "totalItems": 1,
  "completedItems": 0,
  "succeededItems": 0,
  "failedItems": 0,
  "createdAt": "2026-07-20T05:46:00Z",
  "items": [
    {
      "ordinal": 0,
      "findingId": "health_0123456789abcdef01234567",
      "category": "metadata_failed",
      "movieId": "abc-001",
      "label": "ABC-001",
      "status": "pending"
    }
  ]
}
```

后端在入队前重新扫描并只接受仍可执行的精确 finding；健康影片不能通过任意 movie ID 加入队列。后端重启时，未完成项会被明确持久化为 `cancelled` / `HEALTH_REPAIR_INTERRUPTED`，不会永久停在 `running`。最新 scrape attempt 以影片为键，旧任务的晚到结果不能覆盖更新任务的结果。

#### `GET /api/library/health/repairs/{repairId}`

用途：读取一个持久化修复队列及其全部逐项结果。

成功：`200 LibraryHealthRepairDTO`。不存在时返回 `404 COMMON_NOT_FOUND`。

#### `POST /api/library/health/actions`

用途：对当前健康报告中的精确 finding 执行确认式清理。目前只支持 `cleanup_orphan_state` 和 `cleanup_import_staging`。

Body：

```json
{
  "action": "cleanup_import_staging",
  "findingIds": ["health_abcdef0123456789abcdef01"],
  "confirm": true
}
```

成功：`202 TaskDTO`，任务类型为 `library.health.cleanup`，逐项结果写入 task metadata。执行前会重新扫描；任一 finding 已过期、类别不匹配或不再可执行时，整个请求以 `409 HEALTH_REPAIR_NO_FINDINGS` 拒绝。

孤儿状态清理只允许 `playback_progress`、`library_movie_comments`、`library_played_movies`、`playback_daily_watch_time` 白名单，并在父影片仍不存在时于同一 SQLite 事务写入 `library_health_cleanup_audits`。暂存清理要求候选绝对路径精确位于在线配置根的 `.curated-import/upload_<16 lowercase hex>`，根与候选都不得是 symlink，且 SQLite 中仍无 upload session；删除前写入 `movie_import_upload_cleanup_audits`。最终影片文件永远不会成为候选。

确认式端点的通用错误：

- `409 HEALTH_REPAIR_CONFIRMATION_REQUIRED`：`confirm` 不是 `true`。
- `409 HEALTH_REPAIR_NO_FINDINGS`：没有仍然匹配的当前 finding，或 cleanup finding 已过期/不可执行。
- `500 HEALTH_REPAIR_PERSIST_FAILED`：修复队列、任务或审计状态无法持久化。
- `HEALTH_CLEANUP_FAILED`：清理 task 的终态错误码（`failed` / `partial_failed`）；逐项结果保留在 task metadata，而不是丢失审计上下文。

### 4.18 Saved Views

Saved Views 使用版本化白名单筛选快照。Web API 模式写入当前 SQLite 的 `library_saved_views`；Mock 模式写入独立的 `localStorage` 键 `curated-library-saved-views-v1`。任何端点都不会保存或接受 `selected`、`from`、`browse`、`back`、`autoplay`、`t` 等瞬态导航字段。

#### `GET /api/library/saved-views`

用途：按 `sortOrder ASC` 返回全部保存视图。空列表稳定返回 `{"items":[]}`。

#### `POST /api/library/saved-views`

Body：

```json
{
  "name": "未看 4K",
  "filters": {
    "schemaVersion": 1,
    "mode": "library",
    "tab": "all",
    "playState": "unwatched",
    "userRating": 4,
    "year": "2024",
    "runtime": "long",
    "catalog": "unscraped",
    "resolution": "4k",
    "addedWithinDays": 365
  }
}
```

成功：`201 SavedViewDTO`。名称 trim 后为 1～40 个 Unicode 字符，忽略大小写及首尾空白后必须唯一；每个库最多 50 个视图。筛选文本最长 200 字符，`addedWithinDays` 为 1～3650。`userRating` 表示本地评分最低分；`unrated` 为 true 时忽略 `userRating`。可选 `year`（`YYYY` 或 `unknown`）、`runtime`（`short` / `standard` / `long`）、`catalog`（`unscraped` / `no-cover`）、`sort`（`added` / `release` / `rating` / `code` / `actor` / `studio` / `year`；省略或 `added` 表示按入库时间）。`tag` 可为逗号分隔的多个标签，影片必须同时具备全部所选标签（用户标签或 INFO/nfo 标签均可）。服务端重新规范化所有字段，`2160p` / `UHD` 等保存为 `4k`。

#### `PATCH /api/library/saved-views/{savedViewId}`

可部分更新 `name` 和/或完整 `filters`；成功返回 `200 SavedViewDTO`。空 patch、未知字段、未知 schema、无效枚举或越界值返回 `400 SAVED_VIEW_INVALID`。

#### `DELETE /api/library/saved-views/{savedViewId}`

成功返回 `204` 并压紧剩余 `sortOrder`。只删除视图定义，不删除或修改影片、播放记录、评分、收藏或标签。

#### `PUT /api/library/saved-views/order`

Body：`{"ids":["view_b","view_a"]}`。必须把当前全部 ID 各提交一次；缺失、重复或未知 ID 返回 `400 SAVED_VIEW_INVALID`。成功返回重排后的 `200 SavedViewsDTO`，更新在一个 SQLite 事务内完成。

通用错误：

- `409 SAVED_VIEW_NAME_CONFLICT`：规范化名称重复。
- `409 SAVED_VIEW_LIMIT_REACHED`：已达到 50 个视图。
- `404 COMMON_NOT_FOUND`：目标视图不存在。

应用视图时前端从空 query 重建 canonical route；相对时间窗口在每次应用/计算时重新解释，不把一次性的绝对“当前时间”写入定义。

### 4.19 Personal Insights

Personal Insights 只返回有界聚合，不返回逐日或逐次完整播放历史。Web API 模式由 SQLite 在后端聚合；Mock 模式使用相同指标口径在服务适配器内部读取版本化本地观看时长和播放进度，原始行不会通过 `LibraryService` 暴露给页面。

时间范围固定为 `30d`、`90d`、`365d`、`all`。客户端应传 IANA `timezone`（例如 `Asia/Shanghai`）；省略时后端使用 `UTC`。响应总是回显实际包含首尾日的 `from`、`to`、`timezone`、生成时间 `generatedAt`，并在存在历史数据时返回 `dataSince`。后端二进制内嵌 IANA tzdata，避免 Windows 打包态依赖系统时区数据库。

#### `GET /api/insights/overview`

Query：

| 参数 | 说明 |
| --- | --- |
| `range` | 必填：`30d`、`90d`、`365d` 或 `all` |
| `timezone` | IANA 时区；省略使用 `UTC`，最长 128 字符 |

成功：`200 PersonalInsightsOverviewDTO`

```json
{
  "range": "30d",
  "from": "2026-06-23",
  "to": "2026-07-22",
  "timezone": "Asia/Shanghai",
  "generatedAt": "2026-07-21T16:30:00Z",
  "dataSince": "2026-04-01",
  "watchedSeconds": 18240,
  "startedMovies": 12,
  "completedMovies": 7,
  "completionRate": 0.5833333333,
  "completionThreshold": 0.9,
  "ratedMovies": 5,
  "averageUserRating": 4.2
}
```

指标口径：

- `watchedSeconds`：范围内 `playback_daily_watch_time.watched_sec` 按影片和日期累加后的总和。
- `startedMovies`：范围内具有正观看时长、且当前仍有影片行的不同 `movieId` 数。
- `completedMovies`：上述 started 影片中，**当前保存进度**满足 `durationSec > 0` 且 `positionSec >= durationSec × 0.9` 的数量。当前 schema 没有历史 completion event，因此该字段不声称“完成动作发生在所选范围内”。
- `completionRate`：`completedMovies / startedMovies`；分母为 0 时必须为 JSON `null`，不能返回误导性的 `0`。
- `ratedMovies` / `averageUserRating`：只统计范围内 started 影片当前存在的本地用户评分；不声称评分动作发生在该范围内。无评分分母时平均分为 `null`。

#### `GET /api/insights/breakdown`

Query：

| 参数 | 说明 |
| --- | --- |
| `range` | 与 overview 相同 |
| `timezone` | 与 overview 相同 |
| `dimension` | 必填：`actor`、`studio` 或 `tag` |
| `limit` | 可选，默认 10，范围 1～25 |

成功：`200 PersonalInsightsBreakdownDTO`

```json
{
  "range": "30d",
  "dimension": "actor",
  "from": "2026-06-23",
  "to": "2026-07-22",
  "timezone": "Asia/Shanghai",
  "generatedAt": "2026-07-21T16:30:00Z",
  "dataSince": "2026-04-01",
  "totalWatchedSeconds": 18240,
  "attribution": "full-per-entity",
  "items": [
    {
      "name": "Actor A",
      "watchedSeconds": 7200,
      "movieCount": 4,
      "shareOfTotal": 0.3947368421
    }
  ],
  "limit": 10
}
```

归因固定为 `full-per-entity`：多演员、多标签影片会把该影片完整观看时长分别计入每个关联实体；同一影片的同名 metadata/user tag 先去重。单项 `shareOfTotal = item.watchedSeconds / totalWatchedSeconds`，跨实体合计可能超过 100%，不能解释为互斥饼图。排序固定为观看时长降序、影片数降序、名称忽略大小写升序、名称升序；actor 使用 canonical actor，旧 alias 不产生独立排行。

稳定参数错误均返回 `400`：

| Code | 含义 |
| --- | --- |
| `INSIGHTS_INVALID_RANGE` | 未知或缺失的范围 |
| `INSIGHTS_INVALID_TIMEZONE` | 时区为空白规则之外、过长或无法加载 |
| `INSIGHTS_INVALID_DIMENSION` | 未知或缺失的维度 |
| `INSIGHTS_INVALID_LIMIT` | `limit` 不是整数或不在 1～25 |

### 4.20 Offline Path Migration CLI

路径迁移不是 HTTP API，也不会在运行中的 Settings 页面直接执行。盘符、挂载点或库根变化时，必须完全退出 Curated，并从 `backend/` 运行维护 CLI；自定义数据库配置需同时传 `-config <path>`。plan 获取与正常运行时相同的 `<databasePath>.runtime.lock`，读取数据库但不执行 schema migration 或数据写入：

```powershell
go run ./cmd/curated `
  -maintenance path-migrate-plan `
  -path-from D:\Media `
  -path-to E:\Media
```

apply 要求 plan 可应用、一个尚不存在的 `.curated-backup` 目标和显式确认：

```powershell
go run ./cmd/curated `
  -maintenance path-migrate-apply `
  -path-from D:\Media `
  -path-to E:\Media `
  -backup-path D:\Backups\before-path-migration.curated-backup `
  -confirm-path-migration
```

行为与安全边界：

- 源/目标必须是绝对 Windows drive、UNC 或 Unix 路径；拒绝相对路径、`..`、等价前缀以及嵌套在源前缀下的目标。
- Windows 比较忽略盘符/路径段大小写并统一 `/`、`\`；Unix 保持大小写敏感；匹配按路径段边界进行，`D:\Media` 不匹配 `D:\Media2`。
- 支持 Windows→Unix 等跨平台映射。当前操作系统无法检查目标时默认为 `unchecked` 并阻止 apply；只有显式 `-allow-missing-paths` 才放行 `missing` / `unchecked`。`wrong-type`、I/O error 和唯一性冲突始终阻止 apply。
- 只处理白名单 `library_paths.path`、`movies.location`、`scan_items.path`、`media_assets.local_path`、`actors.avatar_local_path`、`library_path_storage_bindings.root_path`、`app_update_status.downloaded_file_path`；不扫描或替换自由文本、URL 与既有审计 JSON。
- `library_path_storage_bindings` 命中时删除旧 binding，不把旧卷身份迁到新路径；Curated 下次启动时重新探测并绑定。
- apply 先通过 `VACUUM INTO` 创建且验证迁移前备份，再在一个 SQLite 事务中重新 plan、更新白名单字段、执行 `quick_check` / `foreign_key_check` 并写入 `path_migration_audits`。任何更新、完整性检查或审计写入失败都会回滚整个事务。

plan 只要成功读取数据库，就会在 stdout 写出结构化 JSON；`plan.columns` 按白名单列返回 `affectedRows`、`emptyRows`、`outsidePrefixRows`、`invalidStoredPaths`、`missingTargets`、`uncheckedTargets`、`targetErrors`、`conflicts` 和最多 5 个样例，顶层还返回汇总、`errors`、`warnings` 与 `canApply`。`canApply=false` 时 CLI 写出 plan 后以非零状态退出。apply 的事务内重新 plan 若被阻止，也会输出该结构化结果和已创建的备份路径；参数无效、未确认、锁冲突或 I/O 失败等无法形成有效 plan 的错误写到 stderr。apply 成功额外返回经过验证的备份 manifest/verification、`appliedRows`、`auditId`、`appliedAt` 和完整 apply plan。

## 5. DTO 速查

本节列出衍生客户端最常用 DTO。完整字段以 `backend/internal/contracts/contracts.go` 和 `src/api/types.ts` 为准。

### 5.1 `AppError`

```ts
interface AppError {
  code: string
  message: string
  retryable: boolean
  details?: Record<string, unknown>
}
```

### 5.2 `MovieListItemDTO`

```ts
interface MovieListItemDTO {
  id: string
  title: string
  code: string
  studio: string
  actors: string[]
  tags: string[]
  userTags?: string[]
  runtimeMinutes: number
  rating: number
  isFavorite: boolean
  addedAt: string
  location: string
  resolution: string
  year: number
  releaseDate?: string
  coverUrl?: string
  thumbUrl?: string
  trashedAt?: string
}
```

### 5.3 `MovieDetailDTO`

```ts
interface MovieDetailDTO extends MovieListItemDTO {
  summary: string
  previewImages?: string[]
  previewVideoUrl?: string
  metadataRating: number
  userRating?: number | null
  actorAvatarUrls?: Record<string, string>
}
```

### 5.4 `SettingsDTO`

```ts
interface SettingsDTO {
  libraryPaths: LibraryPathDTO[]
  defaultImportLibraryPathId?: string
  player: PlayerSettingsDTO
  organizeLibrary: boolean
  autoLibraryWatch: boolean
  autoActorProfileScrape: boolean
  autoDownloadUpdates: boolean
  launchAtLogin: boolean
  launchAtLoginSupported: boolean
  lanEnabled: boolean
  lanListening: boolean
  lanAccessUrls: string[]
  curatedFrameExportFormat: "jpg" | "webp" | "png"
  metadataMovieProvider: string
  specialistMetadataUnavailable?: boolean
  metadataMovieProviders: string[]
  metadataMovieProviderChain: string[]
  metadataMovieScrapeMode?: "auto" | "specified" | "chain"
  metadataMovieStrategy?: "auto-global" | "auto-cn-friendly" | "custom-chain" | "specified"
  proxy: ProxySettingsDTO
  backendLog: BackendLogSettingsDTO
}
```

### 5.5 `PlaybackDescriptorDTO`

```ts
type PlaybackMode = "direct" | "hls" | "native"

interface PlaybackDescriptorDTO {
  movieId: string
  mode: PlaybackMode
  sessionId?: string
  sessionKind?: string
  url: string
  mimeType?: string
  fileName?: string
  transcodeProfile?: string
  durationSec?: number
  startPositionSec?: number
  resumePositionSec?: number
  canDirectPlay: boolean
  reason?: string
  reasonCode?: string
  reasonMessage?: string
  sourceContainer?: string
  sourceVideoCodec?: string
  sourceAudioCodec?: string
  audioTracks?: { id: string; label: string; default: boolean }[]
  subtitleTracks?: { id: string; label: string; kind?: string; default: boolean }[]
}
```

### 5.6 `TaskDTO`

```ts
interface TaskDTO {
  taskId: string
  type: string
  status: "pending" | "running" | "completed" | "partial_failed" | "failed" | "cancelled"
  createdAt: string
  startedAt?: string
  finishedAt?: string
  progress: number
  message?: string
  errorCode?: string
  errorCategory?: string
  errorMessage?: string
  provider?: string
  metadata?: Record<string, unknown>
}
```

### 5.7 `TaskEventDTO`

```ts
interface TaskEventDTO {
  resync?: boolean
  type: "task.updated"
  task: TaskDTO
}
```

### 5.8 `MovieImportUploadDTO`

```ts
interface MovieImportUploadDTO {
  uploadId: string
  targetPath: string
  chunkSize: number
  bytesReceived: number
  totalBytes: number
  state: "uploading" | "committed" | "aborted" | string
  files: Array<{
    fileId: string
    relativePath: string
    size: number
    bytesReceived: number
    complete: boolean
    // 服务端已持久化的分片范围，按 index 升序；供续传客户端跳过已上传分片
    chunks?: Array<{ index: number; offset: number; size: number }>
  }>
  task: TaskDTO
}
```

### 5.9 `CuratedFrameItemDTO`

```ts
interface CuratedFrameItemDTO {
  id: string
  movieId: string
  title: string
  code: string
  actors: string[]
  positionSec: number
  capturedAt: string
  tags: string[]
}
```

### 5.10 `ActorProfileDTO`

```ts
interface ActorProfileDTO {
  name: string
  avatarUrl?: string
  avatarRemoteUrl?: string
  avatarLocalUrl?: string
  hasLocalAvatar?: boolean
  summary?: string
  homepage?: string
  provider?: string
  providerActorId?: string
  height?: number
  birthday?: string
  profileUpdatedAt?: string
  userTags?: string[]
  externalLinks?: string[]
  aliases?: string[]
}
```

### 5.11 Actor merge DTOs

```ts
interface ActorMergePreviewDTO {
  previewToken: string
  source: { id: number; name: string; aliases: string[] }
  target: { id: number; name: string; aliases: string[] }
  movies: ActorMergeAssociationSummaryDTO
  userTags: ActorMergeValuesSummaryDTO
  externalLinks: ActorMergeValuesSummaryDTO
  recommendationFeedback: ActorMergeAssociationSummaryDTO
  curatedFramesAffected: number
  aliasesToMove: string[]
  profileFields: Array<{
    field: string
    sourceValue: string
    targetValue: string
    defaultSelection: "source" | "target"
    conflict: boolean
  }>
  canApply: boolean
  blockingReasons: Array<{ code: string; message: string }>
  requiredDecisions: string[]
}

interface ActorMergeAssociationSummaryDTO {
  sourceCount: number
  targetCount: number
  duplicateCount: number
  resultCount: number
}

interface ActorMergeValuesSummaryDTO {
  source: string[]
  target: string[]
  result: string[]
}
```

## 6. 全路由清单

本清单与 `backend/internal/server/server.go` 的 `Routes()` 对齐。

| Method | Path | 响应 |
| --- | --- | --- |
| `GET` | `/api/health` | `HealthDTO` |
| `GET` | `/api/auth/status` | `AuthStatusDTO` |
| `POST` | `/api/auth/setup-pin` | `AuthStatusDTO` |
| `POST` | `/api/auth/unlock` | `AuthStatusDTO` |
| `POST` | `/api/auth/change-pin` | `AuthStatusDTO` |
| `POST` | `/api/auth/lock` | `AuthStatusDTO` |
| `PATCH` | `/api/auth/settings` | `AuthStatusDTO` |
| `GET` | `/api/connected-clients` | `ConnectedClientsDTO` |
| `GET` | `/api/dev/performance` | `DevPerformanceSummaryDTO` |
| `GET` | `/api/app-update/status` | `AppUpdateStatusDTO` |
| `POST` | `/api/app-update/check` | `AppUpdateStatusDTO` |
| `POST` | `/api/app-update/download` | `AppUpdateStatusDTO` |
| `POST` | `/api/app-update/install` | `AppUpdateStatusDTO` |
| `DELETE` | `/api/app-update/downloaded-installer` | `AppUpdateStatusDTO` |
| `POST` | `/api/maintenance/backups` | `BackupManifestDTO` |
| `POST` | `/api/maintenance/backups/verify` | `BackupVerificationDTO` |
| `POST` | `/api/maintenance/backups/preflight` | `BackupRestorePreflightDTO` |
| `POST` | `/api/library/health/scan` | `LibraryHealthReportDTO` |
| `POST` | `/api/library/health/repairs` | `LibraryHealthRepairDTO` |
| `GET` | `/api/library/health/repairs/{repairId}` | `LibraryHealthRepairDTO` |
| `POST` | `/api/library/health/actions` | `TaskDTO` |
| `GET` | `/api/homepage/recommendations` | `HomepageDailyRecommendationsDTO` |
| `POST` | `/api/homepage/recommendations/refresh` | `HomepageDailyRecommendationsDTO` |
| `GET` | `/api/homepage/recommendations/feedback` | `RecommendationFeedbackListDTO` |
| `POST` | `/api/homepage/recommendations/feedback` | `RecommendationFeedbackDTO` |
| `DELETE` | `/api/homepage/recommendations/feedback/{feedbackId}` | `204` |
| `GET` | `/api/library/played-movies` | `PlayedMoviesListDTO` |
| `POST` | `/api/library/played-movies/{movieId}` | `204` |
| `GET` | `/api/library/saved-views` | `SavedViewsDTO` |
| `POST` | `/api/library/saved-views` | `SavedViewDTO` |
| `PUT` | `/api/library/saved-views/order` | `SavedViewsDTO` |
| `PATCH` | `/api/library/saved-views/{savedViewId}` | `SavedViewDTO` |
| `DELETE` | `/api/library/saved-views/{savedViewId}` | `204` |
| `GET` | `/api/library/movies` | `MoviesPageDTO` |
| `GET` | `/api/library/actors` | `ActorsListDTO` |
| `GET` | `/api/library/actors/profile` | `ActorProfileDTO` |
| `GET` | `/api/library/actors/{name}/asset/avatar` | image |
| `POST` | `/api/library/actors/scrape` | `TaskDTO` |
| `PATCH` | `/api/library/actors/tags` | `ActorListItemDTO` |
| `PATCH` | `/api/library/actors/external-links` | `ActorProfileDTO` |
| `POST` | `/api/library/actors/merge-preview` | `ActorMergePreviewDTO` |
| `POST` | `/api/library/actors/merge` | `ActorMergeAuditDTO` |
| `GET` | `/api/library/actors/merge-audits` | `ActorMergeAuditListDTO` |
| `GET` | `/api/insights/overview` | `PersonalInsightsOverviewDTO` |
| `GET` | `/api/insights/breakdown` | `PersonalInsightsBreakdownDTO` |
| `GET` | `/api/library/movies/{movieId}/asset/preview/{index}` | image |
| `GET` | `/api/library/movies/{movieId}/asset/{kind}` | image |
| `POST` | `/api/library/movies/{movieId}/user-cover/preview` | `UserCoverPreviewDTO` |
| `GET` | `/api/library/movies/{movieId}/user-cover/preview/{token}` | image |
| `POST` | `/api/library/movies/{movieId}/user-cover` | `MovieDetailDTO` |
| `DELETE` | `/api/library/movies/{movieId}/user-cover` | `MovieDetailDTO` |
| `GET` | `/api/library/movies/{movieId}/playback` | `PlaybackDescriptorDTO` |
| `POST` | `/api/library/movies/{movieId}/playback-session` | `PlaybackDescriptorDTO` |
| `POST` | `/api/library/movies/{movieId}/native-play` | `NativePlaybackLaunchDTO` |
| `GET` | `/api/library/movies/{movieId}/stream` | video |
| `GET` | `/api/playback/sessions/recent` | `PlaybackSessionListDTO` |
| `GET` | `/api/playback/sessions/{sessionId}` | `PlaybackSessionStatusDTO` |
| `GET` | `/api/playback/sessions/{sessionId}/hls/{file}` | HLS file |
| `DELETE` | `/api/playback/sessions/{sessionId}` | `204` |
| `POST` | `/api/library/movies/{movieId}/reveal` | `204` |
| `GET` | `/api/library/movies/{movieId}/comment` | `MovieCommentDTO` |
| `PUT` | `/api/library/movies/{movieId}/comment` | `MovieCommentDTO` |
| `GET` | `/api/library/comics/books/{comicId}/comment` | `ComicCommentDTO` |
| `PUT` | `/api/library/comics/books/{comicId}/comment` | `ComicCommentDTO` |
| `GET` | `/api/library/photos/books/{photoId}/comment` | `PhotoCommentDTO` |
| `PUT` | `/api/library/photos/books/{photoId}/comment` | `PhotoCommentDTO` |
| `GET` | `/api/library/movies/{movieId}` | `MovieDetailDTO` |
| `PATCH` | `/api/library/movies/{movieId}` | `MovieDetailDTO` |
| `POST` | `/api/library/movies/{movieId}/restore` | `204` |
| `POST` | `/api/library/movies/{movieId}/scrape` | `TaskDTO` |
| `POST` | `/api/library/metadata-scrape` | `MetadataRefreshQueuedDTO` |
| `DELETE` | `/api/library/movies/{movieId}` | `204` |
| `GET` | `/api/settings` | `SettingsDTO` |
| `PATCH` | `/api/settings` | `SettingsDTO` |
| `POST` | `/api/import/movies/code-check` | `ImportMovieCodeCheckDTO` |
| `POST` | `/api/import/movies` | `TaskDTO` |
| `POST` | `/api/import/movies/uploads` | `MovieImportUploadDTO` |
| `GET` | `/api/import/movies/uploads/{uploadId}` | `MovieImportUploadDTO` |
| `DELETE` | `/api/import/movies/uploads/{uploadId}` | `204` |
| `PUT` | `/api/import/movies/uploads/{uploadId}/files/{fileId}/chunks/{chunkIndex}` | `MovieImportUploadDTO` |
| `POST` | `/api/import/movies/uploads/{uploadId}/commit` | `TaskDTO` |
| `POST` | `/api/library/paths` | `AddLibraryPathResponse` |
| `GET` | `/api/library/paths/storage-status` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/paths/storage-status/check` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/paths/{id}/reveal` | `204` |
| `POST` | `/api/library/paths/{id}/storage-binding/rebind` | `LibraryPathStorageStatusDTO` |
| `PATCH` | `/api/library/paths/{id}` | `LibraryPathDTO` |
| `DELETE` | `/api/library/paths/{id}` | `204` |
| `POST` | `/api/scans` | `TaskDTO` |
| `GET` | `/api/events` | SSE `TaskEventDTO` stream |
| `GET` | `/api/tasks/recent` | `RecentTasksDTO` |
| `GET` | `/api/tasks/{taskId}` | `TaskDTO` |
| `GET` | `/api/playback/progress` | `PlaybackProgressListDTO` |
| `PUT` | `/api/playback/progress/{movieId}` | `204` |
| `DELETE` | `/api/playback/progress/{movieId}` | `204` |
| `GET` | `/api/playback/watch-time/daily` | `PlaybackWatchTimeDailyListDTO` |
| `POST` | `/api/playback/watch-time/daily` | `204` |
| `GET` | `/api/curated-frames` | `CuratedFramesListDTO` |
| `GET` | `/api/curated-frames/stats` | `CuratedFrameStatsDTO` |
| `GET` | `/api/curated-frames/tags` | `CuratedFrameFacetListDTO` |
| `GET` | `/api/curated-frames/actors` | `CuratedFrameFacetListDTO` |
| `POST` | `/api/curated-frames` | `204` |
| `GET` | `/api/curated-frames/{id}/thumbnail` | image |
| `GET` | `/api/curated-frames/{id}/image` | image |
| `PATCH` | `/api/curated-frames/{id}/tags` | `204` |
| `DELETE` | `/api/curated-frames/{id}` | `204` |
| `POST` | `/api/curated-frames/export` | image / zip |
| `POST` | `/api/providers/ping` | `ProviderHealthDTO` |
| `POST` | `/api/providers/ping-all` | `PingAllProvidersResponse` |
| `POST` | `/api/proxy/ping-javbus` | `ProxyJavBusPingResponse` |
| `POST` | `/api/proxy/ping-google` | `ProxyJavBusPingResponse` |
| `GET/PATCH` | `/api/ai/settings` | `AIGovernanceDTO` |
| `GET` | `/api/ai/usage` | `AIReportDTO` |
| `GET` | `/api/ai/audit` | `AIAuditPageDTO` |
| `POST` | `/api/ai/cleanup` | `AICleanupDTO` |
| `POST` | `/api/ai/provider/test` | `AIProviderTestResponse` |
| `POST` | `/api/ai/chat` | SSE（`message_start`/`text_delta`/`tool_call_started`/`tool_call_result`/`movie_cards`/`book_cards`/`confirm_required`/`message_done`/`error`） |
| `GET` | `/api/ai/sessions` | `AIChatSessionListDTO` |
| `POST` | `/api/ai/sessions` | `AIChatSessionDTO` |
| `GET` | `/api/ai/sessions/{sessionId}` | `AIChatSessionDetailDTO` |
| `DELETE` | `/api/ai/sessions/{sessionId}` | `204` |
| `POST` | `/api/ai/actions/{name}` | `AIActionPreviewDTO` |
| `POST` | `/api/ai/confirm` | `AIToolApplyDTO` |
| `GET/PATCH` | `/api/ai/mcp/settings` | `MCPSettingsDTO` |
| `POST` | `/api/ai/mcp/token/rotate` | `MCPSettingsDTO`（一次性含 `issuedToken`） |
| `DELETE` | `/api/ai/mcp/token` | `MCPSettingsDTO` |
| `GET` | `/api/ai/mcp/snapshots` | `MCPSnapshotBatchListDTO` |
| `GET` | `/api/ai/mcp/snapshots/{batchId}` | `MCPSnapshotBatchDetailDTO` |
| `POST` | `/api/ai/mcp/snapshots/{batchId}/revert` | `MCPSnapshotRevertResultDTO` |
| `POST` | `/api/ai/mcp/snapshots/entries/{entryId}/revert` | `MCPSnapshotRevertResultDTO` |
| `POST/DELETE` | `/api/mcp` | MCP Streamable HTTP（JSON-RPC 2.0，本机或已启用的局域网直连 + Bearer Token，默认允许快照写入，可设为只读） |

## 7. 维护规则

后续维护或新增 API 时请同步更新：

1. `backend/internal/server/server.go` 或对应 handler 文件。
2. `backend/internal/contracts/contracts.go` 中的 DTO、错误码和注释。
3. `src/api/types.ts` 和 `src/api/endpoints.ts`。
4. 本文件 `API.md`，包括 Endpoint Reference、DTO 速查、全路由清单。
5. 如果新增端点或改变公开行为，还要按仓库规则同步 `.cursor/rules/project-facts.mdc`、`README.md`、`CLAUDE.md` 及相关 reference 文档。

兼容性建议：

- 新字段优先做可选字段，旧客户端可忽略。
- 变更枚举值前先确认前端、Android、桌面壳和脚本是否都已支持。
- 媒体端点不要改成 JSON envelope。
- `204 No Content` 接口不要新增 JSON body，除非同步所有客户端。
- 需要长耗时的操作优先返回 `202 TaskDTO`，避免客户端持有长连接。
- 新增错误场景时优先复用现有错误码；需要稳定区分时再新增错误码。
- 新增 query/body 字段时在 handler、Go DTO、TS types、本文档中同时落地。

<a id="comic-and-photo-library-beta"></a>

## Comic and photo directories

`GET /api/settings` returns `comicLibraryPaths` and `photoLibraryPaths`. For older clients, `comicLibraryEnabled` and `photoLibraryEnabled` indicate whether the corresponding directory list is nonempty. Server settings files and PATCH requests can still contain those keys, but their values are ignored. `PATCH /api/settings` persists `autoComicLibraryWatch`, `autoPhotoLibraryWatch`, `comicReader`, `photoViewer`, `comicCache`, `photoCache` and default import path IDs. Scans require configured paths. Imports require a default target. PIN and local path-management restrictions still apply.

| Method | Route | Behavior |
| --- | --- | --- |
| GET / POST | `/api/library/comics/paths`, `/api/library/photos/paths` | List or add independent roots |
| PATCH / DELETE | `/api/library/comics/paths/{id}`, `/api/library/photos/paths/{id}` | Update or remove a root |
| POST | `/api/library/comics/scans`, `/api/library/photos/scans` | Queue ZIP/CBZ scan; optional `paths` restricts to configured roots |
| POST | `/api/import/comics` | Copy uploaded archives to default comic root; preserve source and reject overwrite |
| POST | `/api/import/photos` | Upload ZIP/CBZ to default photo root; preserve source; no overwrite; queue photo scan |
| GET | `/api/library/comics`, `/api/library/photos` | List books |
| GET | `/api/library/comics/{id}`, `/api/library/photos/{id}` | Book detail |
| PATCH / DELETE | `/api/library/photos/{id}` | Photo display title (`title`), favorite (`favorite`), local rating (`ratingSet` / `ratingClear` / `rating` 0–5), or index deletion that preserves the source archive |
| PATCH / DELETE | `/api/library/comics/{id}` | Comic metadata update / delete; `title` writes the display overlay |
| POST | `/api/library/comics/books/{id}/reveal` | Reveal source archive locally |
| GET | `/api/library/comics/books/{id}/pages`, `/api/library/photos/books/{id}/pages` | Ordered page metadata |
| GET | `/api/library/{comics|photos}/books/{id}/pages/{index}/image` | Page image |
| GET | `/api/library/{comics|photos}/books/{id}/pages/{index}/thumbnail` | Thumbnail; photos return a JPEG with longest side <=420px and private ETag revalidation |
| GET / PUT / DELETE | `/api/library/comics/books/{id}/progress` | Comic reading progress |
| GET / PUT | `/api/library/comics/books/{id}/preferences` | Comic reading preferences |
| GET / PUT | `/api/library/comics/books/{id}/comment`, `/api/library/photos/books/{id}/comment` | Per-book personal notes (`{ body, updatedAt }`); empty body when none saved; 10000 Unicode scalars |
| GET | `/api/library/images/cache/status` | Local Server only. Return `disk` and `memory`, each with `maxBytes`, `usedBytes` and `entryCount` |
| POST | `/api/library/images/cache/cleanup` | Local Server only. Clear comic disk thumbnails and photo memory previews, then return the same status shape. Original files and reading progress are preserved |
| GET | `/api/library/comics/cache/status` | Independent comic cache usage |
| POST | `/api/library/comics/cache/cleanup` | Delete derived comic cache only |

Settings → Media Manager → Storage Directories shows one Image media card when any comic or photo directory exists. Each change to automatic scanning or reader defaults sends one `PATCH /api/settings` with both watch flags or both complete reader objects. An edit preserves differences in unrelated fields. Turning off automatic watching leaves manual scans and browsing available.

`comicCache.maxBytes` limits disk thumbnails. Photo previews use a separate 32 MiB memory cache. `photoCache.maxBytes` remains reserved. The default photo import target is used by the Add media photo tab. Photo per-book progress and preferences APIs are not implemented.

### Book comments

`GET/PUT /api/library/comics/books/{comicId}/comment` and `GET/PUT /api/library/photos/books/{photoId}/comment` store one personal note per book. They are independent of `library_movie_comments`.

Success: `200 ComicCommentDTO` or `200 PhotoCommentDTO`

```json
{
  "body": "备注正文",
  "updatedAt": "2026-09-12T12:00:00Z"
}
```

No saved note returns empty `body` and empty `updatedAt`. PUT trims the body and accepts at most 10000 Unicode scalars. Missing books return `404 COMIC_BOOK_NOT_FOUND` / `PHOTO_BOOK_NOT_FOUND`. Over-length bodies return `400 COMMON_BAD_REQUEST`. Deleting a comic or photo book also deletes its note.

### Book ratings

Movie, comic, and photo detail pages place the rating card below tags in the info column at 250px. Cover aspect ratios vary, so book rating cards stay out of the cover column. There is no site/metadata score on books, only a local 0–5 half-star rating.

- Comics: `PATCH /api/library/comics/{comicId}` with `ratingSet` / `ratingClear` / `rating`
- Photos: `PATCH /api/library/photos/{photoId}` with the same fields
- Missing books return `404 COMIC_BOOK_NOT_FOUND` / `PHOTO_BOOK_NOT_FOUND`
- Out-of-range ratings return `400 COMMON_BAD_REQUEST`

### Book display titles

List and detail `title` is the display overlay: `COALESCE(NULLIF(TRIM(user_title), ''), title)`. Scan still updates the source filename `title` and does not clear `user_title` (migration `0050_comic_photo_user_title.sql`).

- Comics: existing `PATCH /api/library/comics/{comicId}` `title` writes `user_title`
- Photos: `PATCH /api/library/photos/{photoId}` accepts the same `title`
- Empty titles are rejected; the limit is 500 Unicode scalars (`COMMON_BAD_REQUEST`)
- Agent `translate_title` accepts `movieId` XOR `comicId` XOR `photoId`; confirmation writes the overlay via `update_comic_title` / `update_photo_title`

### Photo archive upload (2026-09-11)

`POST /api/import/photos` accepts multipart `files` (ZIP/CBZ) and optional `totalBytes`; uses the configured `defaultPhotoImportLibraryPathId`, returns HTTP 202 with an `import.photos` TaskDTO after copying, and reports `completedFiles`, `failedFiles`, `errorItems`, and `scanTaskId` when scanning starts. A 202 response can contain `failed` or `partial_failed`; callers must inspect status. Missing target returns `PHOTO_IMPORT_TARGET_MISSING` and conflicts report `PHOTO_IMPORT_CONFLICT`. Files are copied within the configured photo root and existing archives are never overwritten. Agent can read photo import status when a photo path is configured.

### Book page previews (2026-09-11)

Photo `/thumbnail` now derives a <=420px JPEG instead of returning the original image. The independent process LRU holds at most 32 MiB of thumbnails; source archive size/mtime invalidate entries, and a matching `If-None-Match` returns 304 after access checks. Generation is serialized, with 32 MiB source-byte and 24M source-pixel bounds. Invalid/oversized preview sources return 422 `PHOTO_ARCHIVE_READ_FAILED`; `/image` still serves original bytes. No new API or persistent photo cache table writes are introduced. `photoCache.maxBytes` continues to reserve a future disk-cache policy.

The frontend preview grid replaces batches instead of accumulating an entire book: two adaptive rows, 4–20 tiles, viewport-based image loading and page-number navigation. Photo edit/delete/reveal controls are hidden because those operations have no implemented service endpoints.

## Wishlist integration

### External intake

`POST /api/integrations/wishlist/items` accepts a dedicated wishlist Bearer token. The only body field is `code`:

```http
POST /api/integrations/wishlist/items
Authorization: Bearer <wishlist-token>
Content-Type: application/json

{"code":"SSIS-001"}
```

A durable insert returns `201 {"id":"...","result":"created"}`. Duplicate and already-linked entries return 200 with result `existing` or `in_library`. Success means accepted, not that scraping has finished. Unknown fields/invalid codes are 400, invalid or revoked tokens 401, and more than 60 submissions per token per minute 429. Retry is idempotent. Re-adding does not undo user completion.

### Application routes

These use the ordinary application session rather than the intake token:

| Method | Path | Behavior |
| --- | --- | --- |
| GET | `/api/wishlist/items` | `status`, `q`, `cursor`, `limit`; returns `items`, `total`, `pendingCount`, `nextCursor` |
| GET | `/api/wishlist/items/{id}` | Metadata, enrichment state, assets, note, completion and linked movie IDs |
| PATCH | `/api/wishlist/items/{id}` | Required `version`, optional `code`, `note`, `completed`; conflict 409 |
| DELETE | `/api/wishlist/items/{id}` | Removes wish only; 204 |
| POST | `/api/wishlist/items/{id}/refresh` | Merge/enqueue enrichment; 202 |
| PUT | `/api/wishlist/items/{id}/library-links` | `{ "movieId": "...", "excluded": false }`; manual confirmation or exclusion, 204 |
| GET | `/api/wishlist/items/{id}/assets/{assetId}` | Local image; `thumbnail=1` for derivative |
| GET/POST | `/api/integrations/wishlist/tokens` | Loopback-only list/create, create body `{ "name": "Curated Plugin", "origin": "" }` |
| DELETE | `/api/integrations/wishlist/tokens/{tokenId}` | Loopback-only revocation |

Token creation returns plaintext once; listing excludes both plaintext and hash. An optional origin binds the credential to a browser extension origin. Only the intake route permits extension origins; the token grants no general library or settings access.

## AI user-tag organization and topics (2026-10-01)

All endpoints use the existing authenticated/unlocked API boundary. No endpoint below permits NFO writes.

| Method | Endpoint | Behavior |
|---|---|---|
| GET | `/api/library/topics?limit=100&offset=0` | Paged topic array `{items}` |
| GET | `/api/library/topics/{topicId}` | Topic and active member count |
| PATCH | `/api/library/topics/{topicId}` | Either `{hidden: boolean}` or `{name: string, expectedName: string}`; user-only rename preserves IDs, rejects active jobs/conflicts, retains old name as alias and records audit |
| GET | `/api/library/movies?topicId=...` | User-topic membership plus existing filters |
| GET | `/api/homepage/topics` | At most three groups of six posters `{items}` |
| GET | `/api/ai/tag-organizations` | Latest 50 persistent jobs `{items}` |
| POST | `/api/ai/tag-organizations` | `{scope:"all"|"selected",movieIds?:string[],requestId:string,locale?:"zh-CN"|"en"|"ja"}`; 202 job; selected 1–600 |
| GET | `/api/ai/tag-organizations/{jobId}` | Persistent progress/counters; frozen `locale` (default zh-CN), `vocabularyProcessed`, `vocabularyReady`; stage includes `vocabulary`, `classifying`, `applying`, `waiting_quota` |
| GET | `/api/ai/tag-organizations/{jobId}/items?limit=25&offset=0` | Paged result/evidence records `{items}` |
| POST | `/api/ai/tag-organizations/{jobId}/cancel` | Stop and retain committed results |
| POST | `/api/ai/tag-organizations/{jobId}/retry` | Resume pending/failed/conflicting items |
| POST | `/api/ai/tag-organizations/{jobId}/undo` | `{restored,conflicts}`; later manual edits are preserved |

Unknown input fields/trailing JSON return 400; disabled/read-only AI returns 403; missing job/topic 404; unavailable operation/state returns 409; GET never mutates tasks. No automatic schedule/config fields are added. AI task writes use an internal job-bound gateway, shared write budget and audit; ordinary chat/MCP cannot invoke this apply capability. Invalid or unsupported evidence does not clear user tags.

2026-10-16: `POST /api/subtitles/provider/key` explicitly reveals the saved subtitle provider API key to a direct Server-local authenticated settings client only; response `{apiKey: string}` with `Cache-Control: no-store`. Ordinary settings GET remains redacted. Remote calls return 403.

2026-10-16: subtitleProvider settings add recognitionModel: qwen-audio-3.1-asr-flash-filetrans (default) or qwen3-asr-flash-filetrans. GET returns it; PATCH validates/persists it. Each new job freezes the selected recognitionModel in metadata; old jobs default to 3.1 on resume.


## Unified task center (2026-10-17)

| Method | Endpoint | Contract |
| --- | --- | --- |
| GET | `/api/task-center/summary` | Full persisted-source counts: total/running/queued/waiting/attention/history. |
| GET | `/api/task-center/tasks` | kind=all/subtitle/organize; state=all/active/attention/history; cursor; limit=1..100 (default 30). Returns items/nextCursor/summary. |
| GET | `/api/task-center/tasks/{taskKey}` | URL-encoded subtitle:id or organize:id; common task fields and typed business data; 404 for unavailable records. |

All three require existing API authentication and return no-store. Cursor order is createdAt then stable key descending. Soft-deleted organization records are excluded. `canManage` reflects a direct Server-local request; existing business mutation endpoints still enforce their own permissions and current-state rules. No generic write endpoint, migration or new config. Subtitle provider errors are reduced to a safe category; credentials and internal paths are not part of the projection. The UI shows stage-specific units rather than invented total progress. See docs/plan/2026-10-16-ai-task-center-requirements.md §14.

2026-10-17: SubtitleJob optionally exposes `supersededBy` for failures replaced by the initial restart implementation. Such records retain their original failure details in history, with a replacement link, but are excluded from task-center attention counts/lists. Startup reconciliation only links a single matching prior failure with a `restart-` generation (same movie/file/audio/source revision); ambiguous matches stay untouched. New full restarts keep the task ID; internal attemptId isolates cache only, without a schema/config migration.

Full-restart output asset IDs also distinguish the execution attempt (opaque IDs; clients must not parse them), while legacy asset IDs continue to resolve. This prevents saved per-version subtitle timing preferences from leaking across attempts with the same task ID.

On Server startup, interrupted running subtitle records are requeued before the worker starts. Task IDs, attempts, stages/counts, timestamps and checkpoints are retained; a task becomes running only when the worker actually resumes it.
