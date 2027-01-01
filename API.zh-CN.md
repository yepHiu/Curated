<p align="center">
  <a href="API.md">English</a> · 简体中文
</p>

# Curated 后端 HTTP API 使用指南

本文档是 Curated 仓库的公开 HTTP API 指南，用于当前 Web 前端、后续 Android App、局域网客户端以及其他衍生项目对接同一个 Go 后端。

本文只描述当前 Go HTTP 后端已经实现的接口，不引入新 API 行为。

实现入口：

- 路由注册：`backend/internal/server/server.go`
- 分散 handler：`backend/internal/server/*.go`
- 后端 DTO / 错误码：`backend/internal/contracts/contracts.go`
- 当前前端调用封装：`src/api/endpoints.ts`
- 当前前端类型：`src/api/types.ts`

最后核对日期：2026-12-27。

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
  "canManageLibraryPaths": true,
  "name": "curated-dev",
  "version": "git.abcdef0",
  "buildStamp": "2026-12-27T00:00:00Z",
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
- PIN App Lock 已于 2026-12-25 下线（`GET /api/auth/status` 返回固定解锁兼容响应），常规 HTTP API 不再要求 `curated_auth` cookie；但仅本机直连管理端点（`localServerManagement` / `localLibraryPathManagement`）对非 loopback 局域网客户端会返回 `403`。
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
| `401 Unauthorized` | `/api/mcp` Bearer Token 无效或缺失（原 PIN 校验已下线） |
| `403 Forbidden` | Origin / Host 被拒、远程访问仅本机管理端点，或浏览器插件联动已关闭 |
| `404 Not Found` | 资源不存在 |
| `409 Conflict` | 状态冲突，例如扫描进行中、目标文件已存在、回收站状态冲突 |
| `423 Locked` | 保留兼容（PIN App Lock 已下线，当前不再返回） |
| `429 Too Many Requests` | 触发限流（如愿望单外部提交或 AI 写入/模型限流） |
| `500 Internal Server Error` | 后端内部错误或运行时能力未配置 |

核心错误码：

| 错误码 | 常见含义 |
| --- | --- |
| `COMMON_BAD_REQUEST` | 请求参数、JSON、文件或字段值不合法 |
| `COMMON_FORBIDDEN` | 请求的浏览器 Origin 或 Host 不在服务端允许范围内 |
| `COMMON_NOT_FOUND` | 资源不存在 |
| `COMMON_INTERNAL` | 后端内部错误 |
| `COMMON_CONFLICT` | 当前状态不允许该操作 |
| `COMMON_RATE_LIMITED` | 请求频率超过限制（如愿望单外部提交每 IP 每分钟 60 次） |
| `SERVER_SETTINGS_READ_ONLY` | 远程客户端尝试调用仅限本机直连的服务端设置/管理端点（`403`） |
| `LIBRARY_PATHS_READ_ONLY` | 远程客户端尝试修改/reveal/rebind 资料库根路径（`403`） |
| `APP_UPDATE_REMOTE_DISABLED` | 远程客户端尝试下载/安装/清理更新安装包（`403`） |
| `BROWSER_PLUGIN_DISABLED` | `browserPluginEnabled=false`，拒绝愿望单插件外部集成请求（`403`） |
| `AI_RATE_LIMITED` | AI 组织任务或网关触发限流（`429`） |
| `AUTH_LOCKED` | 保留兼容，PIN App Lock 下线后当前不再返回 |
| `AUTH_INVALID_PIN` | 保留兼容，PIN App Lock 下线后当前不再返回 |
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

### 2.3 认证与访问边界

PIN App Lock 已于 2026-12-25 平滑下线，后端已移除 `withAuthLock` 拦截以及 `POST /api/auth/setup-pin`、`POST /api/auth/unlock`、`POST /api/auth/change-pin`、`POST /api/auth/lock`、`PATCH /api/auth/settings`、`/api/auth/sessions*` 端点；`clearLegacyAuthCookie` 会自动过期客户端残留的旧 `curated_auth` cookie。`GET /api/auth/status` 仅作为公开兼容存根保留，固定返回解锁状态（见 §4.2）。

当前生效的访问边界包括：

1. **Host / CORS 安全校验**（`withRequestSecurity`，见 §2.4）：仅允许同源、loopback 开发 Origin 或 `corsAllowedOrigins` 中配置的精确 Origin；未允许的 Origin 返回 `403 COMMON_FORBIDDEN`。
2. **仅本机直连管理**（`isDirectLocalRequest`）：
   - `localServerManagement` 保护的设置、备份、健康修复、AI 管理、字幕密钥/任务控制等端点对远程客户端返回 `403 SERVER_SETTINGS_READ_ONLY`。
   - `localLibraryPathManagement` 保护的资料库根路径增删改/reveal/rebind 端点对远程客户端返回 `403 LIBRARY_PATHS_READ_ONLY`。
   - 更新下载/安装/缓存清理对远程客户端返回 `403 APP_UPDATE_REMOTE_DISABLED`。
   - `GET /api/health` 返回请求级的 `canManageLibraryPaths` 供客户端判断是否具备本机管理能力。
3. **MCP Bearer Token**：`/api/mcp` 使用独立签发的随机 Bearer Token 鉴权（见 §4.16）。
4. **浏览器插件愿望单集成**：仅 `POST /api/integrations/wishlist/items` 与 `POST /api/integrations/wishlist/status` 允许扩展 Origin（`chrome-extension://`、`moz-extension://`），并受实时开关 `browserPluginEnabled` 控制（关闭时返回 `403 BROWSER_PLUGIN_DISABLED`）。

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

### 3.1 启动连接与能力探测

1. `GET /api/health` 判断服务端是否可达，并读取版本、`buildStamp`、`channel` 和当前请求的 `canManageLibraryPaths`。
2. （可选）`GET /api/server-info` 读取稳定的 `serverId`、协议版本和服务端能力列表（`capabilities`）。
3. （可选）`GET /api/auth/status` 为旧客户端兼容存根，固定返回 `pinEnabled=false`、`unlocked=true`。

示例：

```bash
curl -i http://127.0.0.1:8080/api/health
curl -i http://127.0.0.1:8080/api/server-info
curl -i http://127.0.0.1:8080/api/auth/status
```

### 3.2 浏览影片

1. `GET /library/movies?limit=50&offset=0` 获取影片页。
2. 需要搜索时加 `q`，可用 `actor`、`studio`、`series` 分别筛选演员、片商、系列。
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
4. 全部完成后 `POST /import/movies/uploads/{uploadId}/commit?async=1`。用原任务 ID 跟踪提交，随后按 `metadata.scanTaskId` 跟踪入库。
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

## 4. 接口参考

本章所有端点受 Host/CORS 安全中间件保护（§2.4）；标明 **local** / 本机直连的端点还要求 `isDirectLocalRequest`（§2.3）。PIN App Lock 已下线（§4.2）。

### 4.1 健康检查、服务信息与发现

#### `GET /api/health`

用途：检查后端进程、版本、通道、数据库路径。

认证：公开。

成功：`200 HealthDTO`

字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `canManageLibraryPaths` | boolean | 请求级标志（`no-store`），表示当前请求是否来自本机直连、具备管理路径能力 |
| `name` | string | `curated-dev` 或 `curated` |
| `version` | string | 独立数字版号（SemVer） |
| `buildStamp` | string | UTC 构建时间戳（`vcs.time` / git 或 `unknown`） |
| `channel` | string | `dev` 或 `release` |
| `installerVersion` | string | 安装包版本；开发态常为 `0.0.0` |
| `transport` | string | 当前为 `http` |
| `databasePath` | string | SQLite 数据库路径 |

#### `GET /api/server-info`

用途：返回服务端持久身份、协议版本及能力列表（`Cache-Control: no-store`）。

成功：`200 ServerInfoDTO`

```json
{
  "product": "curated-server",
  "serverId": "00000000-0000-0000-0000-000000000000",
  "name": "Curated Server",
  "version": "2.0.1",
  "protocolVersion": 1,
  "desktopBridgeVersion": 1,
  "capabilities": ["web-ui", "movie-cards-v1", "movie-image-variants-v1"]
}
```

当服务端运行时支持原生播放解析时，`capabilities` 还会包含 `native-playback-v1`。若 `serverId` 尚未初始化，返回 `503 SERVER_IDENTITY_UNAVAILABLE`。

#### `GET /discovery/description.xml`

用途：提供 UPnP / SSDP 设备描述 XML（`deviceType` 为 `urn:curated:device:LibraryServer:1`），`Cache-Control: no-store`。

成功：`200 application/xml; charset=utf-8`

当 `lanEnabled=false`、当前监听地址为 loopback、`discoveryEnabled=false` 或 `serverId` 为空时返回 `404`。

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

### 4.2 认证 / PIN 应用锁（已下线）

PIN App Lock 已于 2026-12-25 平滑下线，待后续新隐私体系重新设计。

- 已移除：`POST /api/auth/setup-pin`、`POST /api/auth/unlock`、`POST /api/auth/change-pin`、`POST /api/auth/lock`、`PATCH /api/auth/settings`、`GET /api/auth/sessions`、`DELETE /api/auth/sessions/{publicId}`、`POST /api/auth/sessions/revoke-others`。
- 后端不再执行 `withAuthLock` 拦截，即使旧库中存在 `pin_enabled=1` 也不再返回 `423 AUTH_LOCKED`。
- 历史 SQLite 迁移（`0024`、`0025`、`0027`）与可移植快照清理逻辑保留。

#### `GET /api/auth/status`

用途：兼容旧客户端与 Desktop 的固定解锁状态响应。

认证：公开。

成功：`200 AuthStatusDTO`

```json
{
  "pinEnabled": false,
  "unlocked": true,
  "setupRequired": false,
  "pinLength": 0,
  "trustedForever": false,
  "sessionTtlMinutes": 60,
  "lanRequiresPin": false,
  "lockOnRestart": false
}
```

### 4.3 已连接客户端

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

### 4.4 应用更新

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

### 4.5 首页推荐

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

### 4.6 影片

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
| `series` | string | 按番号系列精确匹配，忽略大小写。例如 `SONE-001` 属于 `SONE` 系列。逗号分隔或多个 `series` 参数表示命中任一系列。 |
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

#### `POST /api/library/movies/summaries`

用途：按影片 ID 批量获取轻量卡片字段（`MovieCardDTO`），用于推荐栏、视图预览等仅需浏览卡片信息的场景。

Body（上限 16 KiB，拒绝尾随 JSON）：

```json
{
  "movieIds": ["movie-1", "movie-2"]
}
```

`movieIds` 需包含 1～50 个 ID；否则返回 `400 COMMON_BAD_REQUEST`。

成功：`200 MovieCardsDTO`（附 `Cache-Control: private, no-store` 与 `Server-Timing`）

```json
{
  "items": [
    {
      "id": "movie-1",
      "title": "Example Title",
      "code": "ABC-001",
      "studio": "Studio",
      "actors": ["Actor A"],
      "runtimeMinutes": 120,
      "rating": 4.5,
      "isFavorite": true,
      "hasLtx": false,
      "resolution": "1080p",
      "year": 2026,
      "coverUrl": "/api/library/movies/movie-1/asset/cover?v=...",
      "thumbUrl": "/api/library/movies/movie-1/asset/thumb?v=..."
    }
  ],
  "missingIds": ["movie-2"]
}
```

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

#### FC2 与多段影片文件选择

2026-10-04 扩展，源码已在本地验证：

- `GET /api/library/movies?mode=fc2` 仅返回 FC2 影片。显式普通浏览模式会排除 FC2；`trash` 回收站模式包含两类。省略 `mode` 时保留全库共享查询。分类筛选在分页和总数统计之前执行。保存视图筛选支持 `mode: "fc2"` 与 `favoriteOnly: true`。
- 影片列表项新增可选字段 `fileCount`；`GET /api/library/movies/{id}` 新增有序数组 `files: [{ id, partIndex, fileName, location }]`。文件 ID 在所属影片范围内稳定。相同规范化番号会追加为多文件；同一路径重扫保持幂等。
- `partIndex` 识别显式数字分片标记、如 `FC2-PPV-4942041-2.mp4` 的数字后缀，以及紧贴标准番号的单个 `A-Z` 字母（如 `STAR-684B-C.mp4` 解析为 `STAR-684` 第 2 段）。分隔的 `-C` / `-UC` 版本标记不表示分片；无编号文件记为 `0`。导入预检会对比解析后的分片序号，因此 `A` 与 `CD1` 均识别为第 1 段。
- 可向 `GET .../{id}/playback`、`GET .../{id}/stream`、`POST .../{id}/playback-session`、`POST .../{id}/native-play`、`POST .../{id}/frame`、`POST .../{id}/clips` 与 `PUT /api/playback/progress/{movieId}` 传入可选 **query 参数 `fileId`**。对于进度 `PUT`，若 query 省略则读取 JSON body 中的 `fileId`；同时提供时以 query 为准。省略 `fileId` 时保持兼容旧客户端，选择上次播放文件或第一个文件。未知或跨影片 `fileId` 在访问媒体前被拒绝。播放描述符与历史进度条目均返回实际 `fileId`。
- `POST /api/curated-frames` 元数据与列表响应支持/返回 `fileId`。省略时旧客户端默认绑定第一个文件。通过 `curatedFrameId` 关联的片段必须使用与该帧相同的影片/文件。新建截帧和播放链接应始终携带 `fileId`。JPG/PNG/WebP 导出元数据也会嵌入可选 `fileId`。
- 导入番号预检新增可选字段 `fileStatus: "same-code" | "new-part" | "part-exists"`；该字段表示编目/分片序号维度状态，独立于物理目标路径冲突检查。

迁移 `0064_movie_files.sql` 会把旧路径、进度和萃取帧绑定回原始实际文件。此前已被覆盖的旧索引路径需重新扫描；无需新增配置项或端点。按文件进度独立保存，列表历史仍为每部影片保留一条最后播放记录。

#### LTX 影片版本（REQ-0089）

- 影片列表、详情和摘要卡片暴露 `hasLtx`。详情与已回收文件暴露 `ltxAuto` 与 `ltxManual`。任一来源命中即视为 LTX。已回收文件保留其标记但不计入 `hasLtx`；失踪（`vanished`）文件保留版本状态。
- `GET /api/library/movies?ltxOnly=1` 在计数和分页前过滤。保存视图的可选字段 `ltxOnly` 为布尔值。两者均遵循已有分类及其他筛选条件。
- `PUT /api/library/movies/{movieId}/files/{fileId}/ltx` 接受 `{"manual":true}` 或 `{"manual":false}`，返回 `{ movieId, fileId, ltxAuto, ltxManual, hasLtx }`。写入幂等。非法输入返回 `400`，不存在或归属不匹配返回 `404`，影片或文件处于回收站返回 `409`。清除手动标记后保留自动检测结果。
- `POST /api/import/movies/code-check` 按输入顺序在每行返回 `ltxAuto` 与可选 `suggestedPath`。相对目标路径仅为建议；用户确认后客户端在上传与断点续传清单中保持一致使用。发布时绝不覆盖已被占用的路径。

#### 单文件回收站（REQ-0090）

- `GET /api/library/trashed-movie-files?offset=0` 以每页 50 条返回 `{ items, hasMore }`。每项包含文件详情及 `movieId`、`code`、`trashedAt`、`movieTrashed`、`purgePending`。
- `DELETE /api/library/movies/{movieId}/files/{fileId}` 回收单个文件。最后一个活动文件必须通过影片菜单处理。已回收路径保留在磁盘上，并从活动列表、计数、扫描和播放中排除。
- `POST /api/library/movies/{movieId}/files/{fileId}/restore?trashedAt={stamp}` 恢复文件。`DELETE /api/library/movies/{movieId}/files/{fileId}?permanent=true&trashedAt={stamp}` 永久删除文件。调用方需原样传入列表返回的 URL 编码时间戳。永久删除需二次确认；挂起的清理任务可用相同身份与时间戳重试。
- 写操作成功返回 `204`。返回 `409` 时，`MOVIE_FILE_LAST`、`MOVIE_FILE_BUSY`、`MOVIE_FILE_CHANGED`、`MOVIE_FILE_CONFLICT` 分别表示受保护的最后文件、正在播放、媒体不可用或已被替换、以及状态过期。遇冲突请刷新后重试；管理处于回收站父影片下的单文件前，请先恢复父影片。

#### 精选帧自定义封面

2026-12-01 新增。每部影片最多可设置一张可选自定义封面，与刮削得到的 `media_assets` 分开保存。HTTP API 不限于 FC2；当前详情页入口仅在 FC2 中展示。

- `POST /api/library/movies/{movieId}/user-cover/preview` 将 2–8 张精选帧合成为预览图。Body：`{ canvasWidth, canvasHeight, items: [{ frameId, x, y, width, height, z }] }`。画布边长范围 `64–4096`，元素须落在画布内。响应：`{ previewToken, width, height, imagePath }`。预览图在进程内存中保留 15 分钟。
- `GET /api/library/movies/{movieId}/user-cover/preview/{token}` 返回该预览 JPEG，响应头为 `Cache-Control: private, no-store`。token 不存在或已过期时返回 `409 USER_COVER_PREVIEW_EXPIRED`。
- `POST /api/library/movies/{movieId}/user-cover` 保存自定义封面。单帧模式：`{ sourceKind: "single_frame", frameId, crop }`；合成模式：`{ sourceKind: "composition", previewToken, crop }`。`crop` 为相对于原图归一化的 `{ x, y, width, height }`，且比例须为 `2:3`。响应为更新后的 `MovieDetailDTO`。
- `DELETE /api/library/movies/{movieId}/user-cover` 移除自定义封面，并返回恢复刮削海报 URL 后的 `MovieDetailDTO`。未设置自定义封面时返回 `404 COMMON_NOT_FOUND`。
- 选用的帧必须已属于该影片（可来自该影片的任一文件）。跨影片帧返回 `404 USER_COVER_FRAME_NOT_FOUND`；非法裁剪或布局返回 `400 USER_COVER_INVALID`。
- 存在自定义封面时，`GET .../asset/cover` 返回完整单帧或合成图，`GET .../asset/thumb` 返回 `2:3` JPEG。列表与详情海报 URL（含派生宽度变体）均使用这些字节。刮削得到的封面和缩略图仍保留在 `media_assets` 中；刷新元数据可替换刮削文件，但不会覆盖自定义封面。启用时详情 DTO 的 `userCover` 为 `{ sourceKind, updatedAt }`。
- 迁移 `0072_movie_user_covers.sql`。无新增 `library-config.cfg` 配置项。预览图本身不能作为封面源再次选择。

#### 元数据字段保护与刮削历史（2026-12-21）

PIN App Lock 已下线（见 §4.2）。标明 **本机** 的写端点要求直连 loopback 访问（`isDirectLocalRequest`）。

| Method / Path | 契约说明 |
| --- | --- |
| `POST /api/library/movies/{movieId}/field-protection` | **本机**。对 9 个受追踪刮削字段之一（`title`、`studio`、`summary`、`release_date`、`runtime_minutes`、`director`、`rating`、`metadata_tags`、`actors`）执行保护（`confirm`）、解锁（`unlock`）或保护性清空（`clear`）。返回含 `fieldProvenance` 的刷新后 `MovieDetailDTO`。 |
| `GET /api/metadata/scrape-batches?limit=&offset=` | 列出已记录的元数据刮削批次及其应用/跳过/撤销计数。 |
| `GET /api/metadata/scrape-batches/{batchId}` | 返回单个批次头信息、字段级 diff 以及因保护而跳过的原因。 |
| `POST /api/metadata/scrape-batches/{batchId}/revert` | **本机**。按修订号校验、幂等撤销选中的 `changeIds`（省略时撤销全部已应用改动）。自动跳过刮削后又被人工修改的字段。 |

### 4.7 已看影片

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

### 4.8 演员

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

#### 演员个人标签与写真模特关联

- `GET /api/library/actors/tags` 返回 `{name, count}` 数组，统计有在库影片的演员。`GET /api/library/actors` 可重复传 `actorTag`，分页前要求同时命中全部所选标签。
- `GET /api/library/actors/curation` 传演员主名 `name` 查询个人标签，或传 `photoId` 与原署名 `model` 查询单条关联。返回 `{current, head, changes}`，每页最多 50 条，按最新在前排列。用末条变更 ID 作为 `cursor` 继续查询。变更含 `id`、`source`、`createdAt`、`before` 和 `after`。状态包含 `tags` 或 `actorId`、`actorName`，空状态为 `{}`。
- `PATCH /api/library/actors/curation` 的 JSON 请求体传相同对象标识及上次读取的 `head`（初始为 0）。传 `tags` 数组替换标签，传字符串 `actorId` 改绑（空串解除），或传 `restoreId` 和 `side`（`before` 或 `after`）恢复。成功返回 `200 {}`，版本过期返回 `409 COMMON_CONFLICT`。恢复只影响该对象，并追加变更。已合并消失的演员 ID 无法恢复。
- `POST /api/library/photos/link-models?after=…` 仅限 Server 本机直连。首次省略 `after`，每次事务检查最多 100 册有模特署名的在库写真，返回 `{checked, linked, next}`。用 `after=next` 继续，直到 `next` 为空。保留已有关系及主动解除的记录。
- `GET /api/library/photos?actorId=…` 按演员查询相关写真，按册去重并沿用原分页。写真相关操作需启用写真库。AI 与 MCP 保存资料时按规范化完整主名或别名唯一匹配并保留原署名。写真详情 `modelActorMatches` 基于已保存关联返回。漫画不参与。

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

### 4.9 播放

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

### 4.10 设置

#### `GET /api/settings`

用途：读取当前设置。

成功：`200 SettingsDTO`

关键字段：

| 字段 | 说明 |
| --- | --- |
| `libraryPaths` | 已配置库根 |
| `defaultImportLibraryPathId` | 默认导入目标库根 ID |
| `backupDirectory` | 最近一次成功创建备份所用的绝对目录；只保存目录，空字符串表示未记住 |
| `player` | 播放器设置。`hardwareEncoder` 支持 `auto`、`qsv`、`vaapi`（Linux Intel）、`nvenc`、`amf`、`videotoolbox`、`software`。硬件偏好允许启动失败后回退。 |
| `player.encoderStatus` | 可选只读缓存，不接受 PATCH。`platform` 为 Server 操作系统。`state` 为 `disabled`、`checking`、`no_device`（Linux 未发现可访问的 Intel 节点）、`unavailable` 或 `ready`。`available` 可列出通过试编码的编码器，如 `["qsv","vaapi"]`。当前会话实际编码器见播放描述符 `transcodeProfile`。 |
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

#### `POST /api/settings/logs/reveal`

用途：在运行 Server 的本机文件管理器中打开默认日志目录。无请求体，不接受任意路径参数。

限制：仅本机直连桌面操作（`localServerManagement` + 本机桌面校验）；远程或不支持环境返回 `403`。

成功：`204 No Content`

### 4.11 资料库路径与存储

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

#### `POST /api/library/transfers`

仅允许 Server 本机直连。请求为不超过 4096 字节的单个 JSON 对象，拒绝未知字段和客户端路径。成功返回 `200 TransferReport[]`，除历史列表外只含一项。运行中回执表示已启动后台任务，关闭客户端不会停止任务。

| `action` | 其他字段 | 行为 |
| --- | --- | --- |
| `preview` | `sourceId`、`targetId`、可选 `merge`（默认 false） | 只读预览。两个影片库根须不同且互不包含。默认保留来源子目录，合并时省去此层。跳过冲突。 |
| `start` | 同上并带 64 位预览 `token` | 重算清单并检查容量。验证目标硬链接能力、备份资料库、复制并校验 SHA-256 后逐部切换。保留原件。 |
| `status` | 可选 `jobId` | 省略时按新到旧列出历史，指定时查进度或详细报告。意外中断显示暂停。 |
| `pause`、`cancel`、`resume` | `jobId` | 请求暂停、停止或重试未完成的复制。已完成的切换和删除不回退。 |
| `review` | `jobId` | 复核两端内容、身份及引用，轮询至复核完成。不删除。 |
| `clean` | `jobId`、复核 `token`、`confirm: true` | 消耗复核回执，再次核验后永久删除合格的源视频。保留附件与目录。中断后重新复核。 |

使用返回的 `id` 作为 `jobId`。报告包含 `state`（preview、running、paused、cancelled、partial、completed、reviewed）、`operation`、`phase`、`processed/planned`、`source/target`、字节数 `total/free/bytes/copied`、`movies/videos/assets`、`done/failed`、`eligible/cleaned/retained`、`cleanBytes` 及带番号、路径和原因的 `issues[]`。可选字段包括 `problem`、`current`、`backup`、`originals` 和 `token`。完成后仍须检查跳过项。清理只能使用详细复核报告授权。

请求格式错误返回 `400`，远程请求 `403`，繁忙、清单变化或状态无效 `409`，内部错误 `500`，服务不可用 `503`。迁移执行期间尝试移除影片库根也返回 `409`。

#### `POST /api/library/paths/{id}/directory-repair`

只允许 Server 本机直连。对已配置的单个影片库根目录发送 `{"action":"preview"}` 获取只读预览。确认后发送 `{"action":"apply","previewId":"…"}`，使用预览返回的 64 位十六进制标识。Server 重新计算预览，不接收客户端源路径或目标路径。只移动根目录直下的视频，重名追加序号。仅在番号与 NFO 匹配且图片存在时更新图片引用。

成功返回 `200 DirectoryRepairReport`。请求格式错误返回 `400`，远程请求返回 `403`，扫描占用、目录不可用或预览过期返回 `409`。逐项提交，检查每项结果，连接中断后重新预览。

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

### 4.12 影片导入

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
- 至少成功复制一个文件时会尝试把已发布文件排入扫描队列。同类扫描忙时子任务可以是 `pending`。漫画、写真也按各自库 ID 和本批已发布文件入队。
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
  "maxParallelChunks": 2,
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
- 活动会话的 `GET` 和默认 `PUT` 响应中，每个文件带 `chunks` 数组（`index` / `offset` / `size`），列出服务端已持久化的分片范围；续传客户端可据此精确跳过已上传分片。
- staging 目录：`<target-library-root>/.curated-import/<uploadId>/`。
- 后端启动时会从 SQLite 恢复 `uploading` / `committing` 会话及原 task ID，并以 chunk 范围账本重新推导字节计数；不会把预分配文件长度当成已上传字节。
- `recoveryStatus` 为 `ready`、`unavailable` 或 `unrecoverable`。目标盘暂时离线时返回 `unavailable` 并保留会话；盘符恢复后，后续 GET、PUT 或 commit 会重新协调。`recoveryError` 仅在需要诊断时出现。
- janitor 每 15 分钟检查终态、确实过期的活跃会话，以及超过 24 小时且严格匹配 `.curated-import/upload_<16 lowercase hex>` 的孤立目录。每次清理都先写 `movie_import_upload_cleanup_audits`；它不会删除最终目标文件，也不会扫描或删除任意隐藏目录。

#### `GET /api/import/movies/uploads/{uploadId}`

用途：读取上传会话状态。`committing` 可继续查询或重复提交，无需再传分片。提交结束后 24 小时内可读取 `committed` 回执，含原 `task` 和汇总字节，`files` 为空数组。过期且会话已清理时返回 404。

成功：`200 MovieImportUploadDTO`

#### `PUT /api/import/movies/uploads/{uploadId}/files/{fileId}/chunks/{chunkIndex}`

用途：上传一个文件分片。

Content-Type：`application/octet-stream`

Headers：

| Header | 必填 | 说明 |
| --- | --- | --- |
| `X-Curated-Offset` | 是 | 本分片写入文件的起始字节 offset |
| `X-Curated-Chunk-Size` | 否 | 本分片字节数；如果提供，body 实际大小必须一致 |

默认成功返回 `200 MovieImportUploadDTO`。带 `?ack=minimal` 时，写入成功及相同范围的重复确认均返回 `204 No Content`。

- `maxParallelChunks` 为会话允许同时写入的分片数，当前为 2。缺少该字段时客户端串行发送。服务端写入前检查已登记及在途范围，提交和取消等待在途写入结束。
- `chunkIndex` 必须是非负整数。
- 重复上传同一 `chunkIndex` 且 offset/size 一致时幂等返回当前状态。
- 重复上传同一 `chunkIndex` 但范围不同，返回 `409 COMMON_CONFLICT`。
- 不同 chunk index 的范围不得重叠。
- offset 越界或分片超过文件大小，返回 `400 COMMON_BAD_REQUEST`。
- 非空分片先写入指定范围并完成 `Sync` / `Close`，之后才在 SQLite 事务中记录 chunk 并更新文件与会话计数；如果进程在写盘后、记录前退出，客户端可重传同一范围。

#### `POST /api/import/movies/uploads/{uploadId}/commit`

用途：验证所有文件完整，提交 staging 文件到库根，并将成功发布的文件交给扫描队列。

`?async=1` 在提交意图落库后即返回 `202 TaskDTO`，首次返回的任务可能仍为 `running`。默认首次调用等待提交完成。重复请求返回同一任务，提交完成后的回执保留 24 小时。响应丢失时先 GET 会话确认状态，再按需重试。在 `committing` 阶段无法 DELETE。

提交前会对全部目标做不覆盖预检，并先把会话持久化为 `committing`。每个成功移动的文件都有 SQLite committed marker；后端重启后可继续未完成提交，也可识别“文件已移动但 marker 尚未写入”的中断窗口。无法安全协调的会话会标记为 `unrecoverable`，不会覆盖冲突文件。

成功：`202 TaskDTO`

错误：

- `400 COMMON_BAD_REQUEST`：上传不完整。
- `409 COMMON_CONFLICT` 表示会话状态不允许提交。预检发现已有目标时返回 `409 IMPORT_CONFLICT`。异步受理后发生的错误请读任务的 `status` 和 `errorCode`。

#### `DELETE /api/import/movies/uploads/{uploadId}`

用途：取消分片上传并删除 staging 目录。

成功：`204 No Content`

### 4.13 扫描、任务与统一任务中心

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

列出最近结束的任务。可选字段 `scrapeQueue` 返回共享刮削槽位的实时统计，不受 `limit` 限制。`running` 为占用槽位数，`waiting` 为等待数，`finished` 为本次队列从开始繁忙起已结束的数量，含失败及取消。队列空闲时三项归零。旧版服务可能省略该字段。

Query：

| 参数 | 说明 |
| --- | --- |
| `limit` | 默认 30，最多 100。完成时间降序，同秒按服务端收到终态的顺序倒排 |

成功：`200 RecentTasksDTO`

```json
{
  "scrapeQueue": { "running": 2, "waiting": 3, "finished": 4 },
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

认证：受 Host/CORS 安全校验保护（PIN App Lock 已下线）。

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

#### 统一任务中心（2026-10-17）

| Method | Endpoint | 契约说明 |
| --- | --- | --- |
| GET | `/api/task-center/summary` | 全量持久化数据源计数：`total` / `running` / `queued` / `waiting` / `attention` / `history`。 |
| GET | `/api/task-center/tasks` | 参数：`kind=all/subtitle/organize`、`state=all/active/attention/history`、`cursor`、`limit=1..100`（默认 `30`）。返回 `items` / `nextCursor` / `summary`。 |
| GET | `/api/task-center/tasks/{taskKey}` | URL 编码后的 `subtitle:<id>` 或 `organize:<id>`；返回通用任务字段与强类型业务数据；记录不可用时返回 `404`。 |

以上三个端点均返回 `Cache-Control: no-store`，遵循现有 Host/CORS 访问边界（PIN App Lock 已下线）。游标按 `createdAt` 及稳定键降序排列。已软删除的整理记录会被排除。`canManage` 反映是否为 Server 本机直连请求；既有业务写端点仍各自执行权限与当前状态校验。无通用写端点、数据库迁移或新配置项。字幕 provider 错误会收敛为安全分类，投影中不包含凭证与内部路径。界面展示分阶段计数单位，不虚构全局百分比。详见 `docs/plan/2026-10-16-ai-task-center-requirements.md` §14。

### 4.14 精选帧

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

从源文件提取单帧，请求 `{ "positionSec": 42.5 }` 使用绝对媒体秒数；只读取已配置资料库内的主视频。成功为 `200 image/png`，附 `X-Frame-Width` / `X-Frame-Height`，不自动入库；前端再调用萃取帧上传接口。等待上限 20 秒，输出内存上限 32 MiB，像素上限 33,177,600，与片段共享最多 2 个编码工作槽；繁忙返回 429，不可用源返回 404，提取失败返回 422。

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

### 4.15 元数据 Provider 与代理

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

### 4.16 专项 AI、MCP 与智能整理

内置对话和会话管理路由已退役。外部客户端只使用 `/api/mcp`，不能读取旧聊天、接管任务授权或调用页面内确认接口。专项操作、模型管理和治理路由沿用 Host/CORS 校验与本机管理限制（PIN App Lock 已下线）。

`library-config.cfg` 的 `aiProvider` 对象（`kind`/`baseUrl`/`apiKey`/`model`/`contextWindow`）经 `GET/PATCH /api/settings` 读写。contextWindow 表示服务商开放的总上下文 tokens，GET 总会返回有效值（缺省为 65536）；PATCH 可省略以保留现值，传入时必须为 32768–2097152 的整数，0/负数/越界/小数/字符串无效。旧配置文件省略或 0 使用默认。示例：`{"aiProvider":{"contextWindow":204800}}`，保存后用于后续模型请求。

#### AI 设置与治理（2026-09-06）

正式入口为 Settings → AI。以下路由均受 Host/CORS 中间件保护，模型工具不能调用设置写入端点。现有 Provider 字段继续通过 `GET/PATCH /api/settings` 保存；`GET /api/settings` 额外返回 `aiGovernance`。

| 方法 | 路径 | 行为 |
| --- | --- | --- |
| GET | `/api/ai/settings` | 返回全局 AI 治理设置 |
| PATCH | `/api/ai/settings` | 部分更新；未知字段、错误类型、非法范围返回 `400 BAD_REQUEST` |
| GET | `/api/ai/usage` | 过滤后的汇总与分页请求记录。可选 `breakdown=hour` 或 `breakdown=day`，`timezone` 为 IANA 时区，默认 UTC。有记录时附带分页前的 `breakdown.trend`、`models` 和 `channels`。时间键分别为 `YYYY-MM-DDTHH` 和 `YYYY-MM-DD`。 |
| GET | `/api/ai/audit` | 分页工具审计，仅元数据 |
| POST | `/api/ai/cleanup` | 按已保存保留期清理到期记录，返回 `{runs,audit,receipts}` 删除数量 |

设置默认值：

```json
{"enabled":false,"readOnly":false,"privacy":"auto","stepLimit":0,"writePerMinute":10000,"retentionDays":30}
```

`privacy` 支持 `auto` / `minimal`。`stepLimit` 仅兼容旧配置（0–30），不限制专项任务和 MCP。写入上限为每分钟 1–1,000,000，保留期为 7–365 天。策略保存在 `library-config.cfg.aiGovernance`，修改后停止受控的模型生成，字幕翻译由字幕任务管理。关闭专项 AI 时 Action/confirm 返回 `403 AI_DISABLED`。只读时写 Action/confirm 返回 `403 AI_READ_ONLY`。

查询参数：`days`（1–365，默认 30）、`limit`（1–100，默认 25）、`offset`（0–100000，默认 0）、`channel`（省略或 chat/action/test/subtitle/mcp）、`status`。usage 的 status 为 completed/failed/partial/cancelled/needs_input；audit 为 ok/error/previewed/confirmed/rejected，或 failed（匹配 error/rejected）。非法参数返回 400。按时间及 id 降序分页；新请求可能移动 offset 边界，刷新后重新从首页浏览。

usage 返回 `{summary,items,total,limit,offset}`。summary 包含 runs/failed/partial/cancelled/modelCalls/usageCalls/toolCalls、promptTokens/completionTokens/totalTokens、avgDurationMs/avgFirstTextMs。items 包含 id/startedAt/channel/action/sessionId/provider（kind）/model/promptVersion/status/errorCode/durationMs/firstTextMs，以及相同调用数、usage 覆盖数和 token 字段。`firstTextMs` 与平均值无样本时为 null；非流式调用不提供首正文延迟。token 累加值只能在 `usageCalls>0` 时作为已知用量展示；`usageCalls<modelCalls` 表示部分缺失，零覆盖必须显示未知，不能把数字 0 当作已测消耗。此数据不是上下文估算或费用报价。

专项操作、字幕翻译和连通测试在收尾记录一行。失败类别含 configuration/authentication/rate_limit/provider_http/network/timeout/cancelled/stream_interrupted/invalid_response/operation_failed/empty_response 和具体 AI 工具错误码；不保存原始错误响应。进入 App 之前被 HTTP 参数验证/权限校验拒绝的请求不计为模型轮次。结束前崩溃不保证统计落库；请求取消时使用独立最多 5 秒上下文保存。

audit 返回 `{items,total,limit,offset}`，条目为 id/createdAt/channel/sessionId/tool/permission/result/errorCode/durationMs，不返回 args_summary 或原始文本。新的审计不再保存原始参数摘要。治理查询和新请求完成会自动清理到期统计、审计及未关联聊天会话的 Action 回执；旧聊天和关联回执仅在明确执行离线清理时移除。清理不撤销业务修改；未用确认票据继续遵循原 TTL。

#### 复制给 Agent（REQ-0092）

Web 和 Desktop 使用以下 Server 接口。同库短码固定一组对象及顺序，有效期 24 小时。MCP 客户端仍须独立令牌。服务端不提供列举所有引用的接口。

| 方法 | 路径 | 行为 |
| --- | --- | --- |
| GET | `/api/agent-selections` | 返回库标识 `scope`、MCP 开关 `enabled`、可用类型 `kinds`。 |
| POST | `/api/agent-selections` | 发送 `{kind, ids, requestId, revokeKey}`。`ids` 是有序且唯一的字符串数组。后两项分别使用独立的随机 UUID。相同请求重试复用有效组。返回 `{code, kind, count, createdAt, expiresAt}`，时间为 UTC。 |
| GET | `/api/agent-selections/{code}` | 返回组信息和 `items`，每项有从 1 开始的 `index`、`status`、`target` 及可选预览 `label`、`caption`、`thumbnail`。 |
| DELETE | `/api/agent-selections/{code}` | 通过 `X-Selection-Revoke` 传创建端持有的撤销凭据。返回 `{"revoked":true}`。服务端仅存凭据哈希。 |

`core.catalog` 只读工具 `selections_resolve` 接收 `{code, offset?, limit?}`。从 0 开始，按 `nextOffset` 继续直到 null，默认 20 项，最多 50 项。仅愿望单保留番号与状态摘要。`available` 提供对应工具可用的目标，`missing`、`trashed`、`merged` 保留原编号，目标为 null。愿望单入库后仍引用原条目。引用不授予写权限。演员列表和详情带字符串 `actorId`。`actors_get` 与 `actors_update` 可传 ID 或姓名，同时传入时须匹配。

| 类型 | 前缀 | 目标 | 上限 | 所需能力包 |
| --- | --- | --- | --- | --- |
| movie | MV | movieId | 100 | core.catalog |
| frame | FR | frameId | 20 | media.visual |
| comic | CM | comicId | 100 | books.library 且漫画库开启 |
| photo | PH | photoId | 100 | books.library 且写真库开启 |
| actor | AC | actorId | 100 | core.catalog |
| wishlist | WL | itemId | 100 | discovery.wishlist |

每组至少 1 项。参数无效或创建时成员不存在返回 400，功能关闭返回 403，引用失效或撤销凭据错误返回 404，超过每库每分钟 60 个新组的限额返回 429。撤销后停止解析。已读取的 ID 与已完成的修改仍然保留。

#### MCP v2 服务与治理管理（2026-12-21 更新）

向本机及已启用局域网中的直连 MCP 客户端提供 Streamable HTTP（JSON-RPC 2.0）接口，采用 `<domain>_<verb>` 正交命名、7 大 Capability Packs 动态裁剪（`core.catalog` / `core.curation` / `discovery.wishlist` / `media.subtitles` / `media.visual` / `books.library` Beta 动态门控 / `ops.control`）与 Execution Tiers（`tier0_read`、`tier1_snapshot_write`、`tier2_action` 显式开关默认关闭）；独立于专项 AI 开关和 LLM Provider。

| 方法 | 路径 | 行为 |
| --- | --- | --- |
| GET | `/api/ai/mcp/settings` | 返回 `MCPSettingsDTO`（含启用状态、`writeEnabled`、`actionsEnabled`、`enabledPacks`、`availablePacks`、`maxWritesPerMinute`、`maxWritesPerBatch`、脱敏级别、令牌脱敏尾号、本机管理标记与当前暴露的工具列表含 `pack`/`tier`）；直连 LAN 时另含 `lanEndpointUrl`；远程只读并隐藏令牌信息 |
| PATCH | `/api/ai/mcp/settings` | 仅本机直连；部分更新 `enabled` / `writeEnabled` / `actionsEnabled` / `enabledPacks`（`core.catalog` 常驻） / `maxWritesPerMinute`（1–999） / `maxWritesPerBatch`（1–999） / `privacy`（`sanitized` \| `minimal`）；首次开启且尚无令牌时自动签发并在 `issuedToken` 一次性返回 |
| POST | `/api/ai/mcp/token/rotate` | 仅本机直连；生成并替换新的随机 Bearer Token，磁盘仅保存 SHA-256 哈希，响应 `issuedToken` 一次性返回明文 |
| DELETE | `/api/ai/mcp/token` | 仅本机直连；吊销现有令牌并立即关闭 MCP，保留写入偏好 |
| GET | `/api/ai/mcp/snapshots` | 分页返回 `MCPSnapshotBatchListDTO`（`limit` 1–100，`offset` 0–100000），按创建时间降序列出 MCP 写入快照批次 |
| GET | `/api/ai/mcp/snapshots/{batchId}` | 返回 `MCPSnapshotBatchDetailDTO`，含该批次全部有序行级前后快照（`before`/`after` Diff） |
| POST | `/api/ai/mcp/snapshots/{batchId}/revert` | 仅本机直连；Body `{mode?:"batch"|"to_before", force?:bool}`，按 `id DESC` 事务热回滚整批或回退至该批次之前；默认检测人工事后修改并跳过冲突项，返回 `MCPSnapshotRevertResultDTO` |
| POST | `/api/ai/mcp/snapshots/entries/{entryId}/revert` | 仅本机直连；Body `{force?:bool}`，事务热回滚单条快照记录 |
| POST / DELETE | `/api/mcp` | 标准 MCP Streamable HTTP（JSON-RPC 2.0，支持 `initialize` / `ping` / `tools/list` / `tools/call` / `resources/list` / `resources/templates/list` / `resources/read` / `prompts/list` / `prompts/get`）；支持原生 `image` content block（受控缩放 JPEG，≤512 KiB）与 `2025-06-18` `structuredContent`；`subtitles_read`/`subtitles_search` 在 `minimal` 隐私模式下拒绝返回台词正文；全部调用经 `core.Gateway` 校验、脱敏投影、读写限流并记入 `ai_tool_invocations`（`channel="mcp"`） |

新增只读工具均通过 `tools/call` 调用。列表参数 `limit` 默认 20，上限 50，`offset` 从 0 开始。结果中的 `nextCursor` 为下一页的十进制偏移量。

| 工具 | 参数 | 返回 |
| --- | --- | --- |
| `run_saved_view` | `viewId`、分页 | 视图筛选和排序后的影片、总数 |
| `get_topic_organization_status` | `includeIssues` 默认 false、分页 | 整理统计，可附待处理影片与原因码 |
| `list_resume_candidates` | 可选 `maxRemainingMinutes`、分页 | 各未完成分片的进度和 `remainingSec`，未知时为 null。指定分钟数时仅包含已知时长 |
| `list_metadata_gaps` | `field` 可为 `all`、`cover`、`summary`，支持分页 | 匹配影片总数、每部影片的缺失字段 |
| `preview_movie_topic_changes` | `movieIds`（1–50 个）及 `setTopics`、`addTopics`、`removeTopics` 中的操作 | 去重后会变化、已符合与未找到的影片数量及 ID。显式 `setTopics: []` 可预览清空用户标签 |

#### `POST /api/ai/provider/models`（获取模型）

限本机直连。请求体为 `{"baseUrl":"http://127.0.0.1:11434/v1","apiKey":""}`。Server 通过当前代理策略访问草稿地址下的 `GET /models`，只使用请求提供的密钥，不跟随重定向。超时 15 秒，响应上限 4 MiB。成功示例为 `{"models":["example-chat"]}`，空列表可省略 models。服务错误以 HTTP 200 返回 `errorCode`，可取 `configuration`、`network`、`authentication`、`rate_limit`、`provider_http` 或 `invalid_response`。获取列表不发送聊天请求，也不修改设置。

`GET/PATCH /api/settings` 的 `aiProvider` 顶层仍代表当前模型。可选 `name` 为显示名，`alternatives` 是同结构的备用配置数组，不递归嵌套，每项需有地址和模型 ID。PATCH 省略数组保留原值，传数组整体替换，传空数组清空。切换时一次提交新当前模型与新备用数组。远程读取隐藏显示名、地址、密钥和备用配置。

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

- 省略 `provider` 时测试当前持久化配置，使用已配置的代理，超时为 30 秒。
- 连接失败仍返回 `200`，body 中 `ok=false` 且 `message` 带原因（与 proxy ping 契约一致）。

#### `POST /api/ai/actions/{name}`

执行单次页面内操作。后端和 Web 端均设 2 分钟超时。`sessionId` 标识一次独立操作，仅用于确认与回执校验。

- `recognize_book_metadata` 识别漫画或写真资料，返回可确认的修改建议。
- `polish_comment`：笔记润色，经 `save_movie_comment` / `save_comic_comment` / `save_photo_comment` preview。模型自识别原文语言并同语言润色。Body 三选一：`{ "movieId", "body?" }`、`{ "comicId", "body?" }` 或 `{ "photoId", "body?" }`。对应库未启用时返回 `COMIC_LIBRARY_DISABLED` / `PHOTO_LIBRARY_DISABLED`。
- `translate_summary`：把当前展示简介翻译到界面语言，经 `update_movie_display_overrides` 写入 `userSummary`，永不改刮削列，也不改标题。Body：`{ "movieId", "body?", "locale?" }`。
- `translate_title`：翻译当前展示标题到界面语言，不改简介。影片走 `update_movie_display_overrides` 写 `userTitle`；漫画 / 写真走 `update_comic_title` / `update_photo_title` 写独立 `user_title`。Body 三选一：`{ "movieId", "body?", "locale?" }`、`{ "comicId", "body?", "locale?" }` 或 `{ "photoId", "body?", "locale?" }`。对应书库未启用时返回 `COMIC_LIBRARY_DISABLED` / `PHOTO_LIBRARY_DISABLED`。`translate_summary` 仍只服务影片。
- `insights_narrative`：只读解读，无确认卡。后端先调 insights 聚合再生成文本。Body：`{ "range?", "timezone?", "locale?" }`。

成功：`200 AIActionPreviewDTO`。写类含 `confirmToken`（无改动时 `noop: true`）。`insights_narrative` 只返回 `proposedText` 且 `noop: true`。未配 provider 为 `400 AI_PROVIDER_UNAVAILABLE`。未知 name 为 `404`。

#### `POST /api/ai/confirm`

用途：用户确认后执行已 preview 的写工具。Body：`{ "sessionId", "name", "arguments", "confirmToken" }`。`arguments` 须与 preview 语义一致（确认前会规范化 JSON）。

成功：`200 AIToolApplyDTO`（`ok`、`name`、`data`，重复成功确认另含 `replayed: true`）。尚未成功的 token 无效/过期/参数漂移为 `400 AI_CONFIRM_EXPIRED`；已存在回执但 session/tool/规范化参数绑定不匹配同样为 `400 AI_CONFIRM_EXPIRED`。确认前零写入。笔记、标题、简介的预览旧值由服务端绑定到确认票据；apply 在 SQLite 事务中比较，内容已变化时返回 `409 AI_WRITE_CONFLICT`，无部分写入。

成功写入与 `ai_apply_receipts` 回执在同一事务提交。相同 token/session/tool/规范化参数的重试直接返回当时结果，不重复写入，后端重启后仍可恢复；失败和过期的未执行票据不能借此重试执行。回执保存 token 的 SHA-256 而非原始 token。确认请求被接受后，即使客户端断连也会在有界写入期限内继续收口。`data` 是提交时快照：笔记含 body/updatedAt，展示字段含 id 及本次改变的 title/summary，保存视图含创建结果。`replayed: true` 时编辑器重新读取当前资料，避免用历史结果覆盖后续人工修改。独立操作回执按治理保留期清理。

#### AI 用户标签整理与题材（2026-10-01）

所有端点遵循标准 Host/CORS 与 AI 治理校验（PIN App Lock 已下线）。以下端点均不允许写入 NFO。

| Method | Endpoint | 行为 |
| --- | --- | --- |
| GET | `/api/library/topics?limit=100&offset=0` | 分页返回题材数组 `{items}` |
| GET | `/api/library/topics/{topicId}` | 获取单个题材及活动成员数 |
| PATCH | `/api/library/topics/{topicId}` | 传 `{hidden: boolean}` 或 `{name: string, expectedName: string}`；仅用户可重命名，保留 ID、拒绝进行中任务/冲突、将旧名留作别名并记录审计 |
| GET | `/api/library/movies?topicId=...` | 按用户题材成员筛选（可叠加现有筛选参数） |
| GET | `/api/homepage/topics` | 最多返回 3 组、每组 6 张海报 `{items}` |
| GET | `/api/ai/tag-organizations` | 返回最近 50 条持久化整理任务 `{items}` |
| GET | `/api/ai/tag-organizations/stats` | 返回带来源感知的覆盖统计 `TagOrganizationStatsDTO`（`total`、`organized`、`unorganized`、`outdated`、`unresolved`、`needsAttention`），`Cache-Control: no-store` |
| GET | `/api/ai/tag-organizations/issues?limit=&offset=` | 只读分页返回待处理条目 `{items: TagOrganizationItemDTO[]}`，`Cache-Control: no-store`；不会触发重试 |
| POST | `/api/ai/tag-organizations/preview` | 只读 `{scope:"selected",movieIds,locale?}`（1–600 部影片）。返回 `{tags,title,summary}` 计数，不启动任务也不调用模型。执行时会再次核验 |
| POST | `/api/ai/tag-organizations` | `{scope,movieIds?,requestId,locale?,tasks?,forceRefresh?}`。返回 `202` 任务。`scope` 支持 `all`、`selected`、`unorganized`、`outdated`、`issues`。`selected` 支持 1–600 个 ID、`tasks`（`tags`/`title`/`summary`）及显式绕过持久化缓存；全量重整始终重新计算。任务计数 `reusedTags` 和 `reusedTranslations` 分别统计复用的影片数和字段数 |
| GET | `/api/ai/tag-organizations/{jobId}` | 持久化进度/计数；冻结 `locale`（默认 `zh-CN`）、`vocabularyProcessed`、`vocabularyReady`；阶段包含 `vocabulary`、`classifying`、`applying`、`waiting_quota` |
| DELETE | `/api/ai/tag-organizations/{jobId}` | 删除整理任务记录，返回 `204` |
| GET | `/api/ai/tag-organizations/{jobId}/items?limit=25&offset=0` | 分页返回结果与证据记录 `{items}` |
| POST | `/api/ai/tag-organizations/{jobId}/cancel` | 停止任务并保留已提交结果 |
| POST | `/api/ai/tag-organizations/{jobId}/retry` | 继续处理待处理/失败/冲突条目 |
| POST | `/api/ai/tag-organizations/{jobId}/undo` | `{restored,conflicts}`；保留后续人工编辑 |

未知输入字段或尾随 JSON 返回 `400`；AI 已关闭或只读返回 `403`；任务或题材不存在返回 `404`；当前状态不可执行操作返回 `409`；`GET` 绝不修改任务状态。不新增自动调度或配置文件字段。AI 任务写入经内部任务绑定网关、共享写入预算与审计执行；MCP 不能调用该 apply 能力。无效或缺乏证据的结果不会清空用户标签。

#### 书籍元数据 AI 整理（2026-10-17，2026-12-27 更新）

所有写端点均要求 Server 本机直连访问（`localServerManagement`）。读端点返回 `Cache-Control: no-store`。

| Method | Endpoint | 行为 |
| --- | --- | --- |
| GET | `/api/ai/book-organizations?kind=comic\|photo&limit=50` | 返回最近的书籍整理任务 `{ jobs: BookOrganizationJob[] }` |
| GET | `/api/ai/book-organizations/stats?kind=comic\|photo` | 返回活动（`detached=0`）书籍的互斥覆盖统计 `BookOrganizationStatsDTO`（`total`、`organized`、`unorganized`、`needsAttention`） |
| GET | `/api/ai/book-organizations/issues?kind=comic\|photo&limit=25&offset=0` | 分页返回最近一次整理失败或冲突且无结构化元数据的书籍 `{ items: BookOrganizationIssueDTO[] }` |
| POST | `/api/ai/book-organizations` | **本机**。`{ kind: "comic"\|"photo", scope?: "selected"\|"unorganized"\|"issues"\|"all", bookIds?: string[], locale, requestId }`；返回 `202 BookOrganizationJob` |
| GET | `/api/ai/book-organizations/{jobId}/items?limit=25&offset=0` | 返回持久化的单册原值、元数据、证据、状态和修订号 `{ items: BookOrganizationItem[] }`；绝不调用模型 |
| POST | `/api/ai/book-organizations/{jobId}/{operation}` | **本机**。`operation` 支持 `cancel`、`retry`、`review`（`review` body 为 `{ bookId, revision, decision: "apply"\|"discard" }`）；返回 `200 BookOrganizationJob` |

### 4.17 AI 字幕

PIN App Lock 已下线（见 §4.2）。以下写操作、测试和定位文件端点要求 Server 本机直连访问；远程客户端仅可读取和下载。`fileId` 必须属于所选影片。翻译模型可选：`configured-ai`、`qwen-flash`、`qwen-plus`。

| Method / Path | 契约说明 |
| --- | --- |
| `GET /api/subtitles/settings` | 脱敏设置：`enabled`、`apiKeyConfigured`、`translationModel`、`recognitionModel`、`configuredModel` 及请求级 `canManage`。绝不返回密钥。 |
| `PATCH /api/settings` | 可选 `subtitleProvider`：`enabled`、`apiKey`、`translationModel`、`recognitionModel`。省略 `apiKey` 保留原值；显式传空字符串可清除。仅本机直连。 |
| `POST /api/subtitles/provider/key` | 仅本机直连；显式向本机设置客户端返回已保存的字幕 provider API Key：`{ apiKey: string }`，响应头 `Cache-Control: no-store`。普通 `GET /api/settings` 仍保持脱敏。远程调用返回 `403`。 |
| `POST /api/subtitles/provider/test` | 本机直连；仅检查已保存密钥的临时上传授权，不上传音频也不调用 ASR。 |
| `GET /api/library/movies/{movieId}/subtitle-audio-tracks?fileId=…` | 音轨相对索引及语言/标题/编码/声道信息。 |
| `POST /api/library/movies/{movieId}/subtitle-jobs` | 本机直连；JSON 含 `requestId`（8–128 字符）、`fileId`、`translationModel`、`audioTrack`（音轨相对索引）。返回 `202` 任务；同一 `requestId` / 文件会复用已有任务。 |
| `GET /api/library/movies/{movieId}/subtitle-jobs` | 返回单部影片的持久化字幕任务与已校验产物元数据（`SubtitleJob[]`）。 |
| `GET /api/subtitle-jobs` | 返回全库所有影片的持久化字幕任务（`SubtitleJob[]`）。 |
| `GET /api/subtitle-jobs/{jobId}` | 状态、阶段、当前阶段 `completed`/`total`、错误、时间戳和产物列表。 |
| `POST /api/subtitle-jobs/{jobId}/{cancel or retry}` | 本机直连；持久化取消或从检查点重试。 |
| `POST /api/subtitle-jobs/{jobId}/restart` | 本机直连；用原任务 ID/文件/音轨和创建时间将 failed/blocked/cancelled 任务重新排队至 `preparing`。清空进度/错误/过期时间，冻结当前字幕默认设置与提示词，并使用全新的检查点命名空间。保留已有产物；允许过期检查点。已活跃时原样返回；同一文件已有其他活跃任务或队列已满时返回 `409`。已被替代的旧失败记录不能 retry/restart。 |
| `GET /api/library/movies/{movieId}/subtitles?fileId=…` | 返回所选文件最新可用的已完成字幕产物。 |
| `GET /api/subtitles/{assetId}/content` | UTF-8 字幕/文本正文；可选 `download=1` 作为附件下载。仅接受元数据登记的 ID，并校验大小/哈希/来源。 |
| `POST /api/subtitles/{assetId}/reveal` | 本机直连；在系统文件管理器中定位已登记产物，不接受路径输入。 |

任务状态：`queued`、`running`、`completed`、`failed`、`partial_failed`、`blocked`、`cancelled`。阶段：`preparing`、`extracting`、`uploading`、`recognizing`、`translating`、`saving`、`done`。进度计数归属当前阶段，不虚构全局百分比。关闭弹窗不会取消任务。字幕任务不投射到通用任务中心的 SSE 流，客户端通过轮询持久化元数据获取进展（Web UI 每 2 秒一次）。

迁移 `0066` 在 `subtitle_jobs` 表中保存元数据；cue/音频为临时缓存检查点。最终字幕文件保存在视频同级 `sub/` 目录下。

- **识别模型（2026-10-16）**：`subtitleProvider` 新增 `recognitionModel`，支持 `qwen-audio-3.1-asr-flash-filetrans`（默认）和 `qwen3-asr-flash-filetrans`。`GET` 返回该字段，`PATCH` 负责校验与持久化。每个新建任务会在元数据中冻结所选 `recognitionModel`；旧任务恢复时默认使用 `3.1`。
- **完整重启与启动恢复（2026-10-17）**：`SubtitleJob` 可选包含 `supersededBy`，用于标记被初版重启实现替代的失败记录；这些记录在历史中保留原失败详情和替代链接，但排除出任务中心待处理计数与列表。启动对账仅在匹配到唯一一条 `restart-` 先前失败记录（同影片/文件/音轨/源版本）时写入关联，存在歧义时保持不动。新完整重启保留原任务 ID；内部 `attemptId` 仅用于隔离缓存，无需迁移表结构或配置。输出产物 ID（不透明 ID，客户端不得解析）也会区分执行尝试，同时旧版产物 ID 仍可解析，避免同任务 ID 跨尝试泄漏字幕时间偏移偏好。Server 启动时，在 worker 启动前会将中断的 `running` 字幕记录重新置为排队状态，保留任务 ID、尝试、阶段计数、时间戳与检查点；仅当 worker 实际恢复执行时才重新变为 `running`。

### 4.18 维护、备份、资料库迁移与文件恢复

以下备份与迁移端点均要求本机直连管理权限（`localServerManagement`）。其中 JSON 接口只接受运行 Curated 后端那台机器上的绝对路径，请求 body 上限为 64 KiB，未知字段、尾随 JSON、相对路径和空路径都会以 `400 BACKUP_INVALID_REQUEST` 拒绝。它们不会替换正在使用的数据库，也没有在线 restore 端点。

#### `GET /api/maintenance/backups/latest`

用途：只读扫描已配置备份目录及其 `imports/` 子目录，返回最新的常规非符号链接 `.curated-backup` 文件绝对路径。不会验证、修改或恢复该包。

成功：`200 BackupFileSelectionDTO`（无匹配时返回 `{}`）

```json
{
  "backupPath": "D:\\Backups\\curated-20261227.curated-backup"
}
```

#### `POST /api/maintenance/backups/inspect-file`

用途：接受单个 `multipart/form-data` 字段 `file`（扩展名必须为 `.curated-backup`，上限 8 GiB），流式写入备份目录 `imports/` 下的私有临时文件并执行恢复预检。仅在 `verification.valid=true` 时保留为 `import-*.curated-backup` 并返回 `backupPath`；无效或失败上传会被自动删除。

成功：`200 BackupFileInspectionDTO`

```json
{
  "preflight": { "...": "BackupRestorePreflightDTO" },
  "backupPath": "D:\\Backups\\imports\\import-123456.curated-backup"
}
```

超过 8 GiB 返回 `413`；表单非法或预检失败返回 `400`。

#### 资料库迁移

`GET /api/maintenance/migration` 返回 `state.active`、可选的 `state.pending`、`state.previous`、`state.prepared` 和准备或接入时的报告。`original` 表示 B 的初始库。`database` 和 `movies` 对应当前开放的库。接口要求 Server 直连本机管理权限。

`POST /api/maintenance/migration/{action}` 接受单个 JSON 对象。默认在操作完成时返回结果。追加 `?async=1` 时返回 HTTP 202 和任务 `id`，可轮询 `GET /api/maintenance/migration/jobs/{id}` 读取阶段、已处理数、总数，以及终态的 `result` 或 `error`。同一安装同时执行一项迁移，忙时返回 409。任务结果保存在当前进程中，重启后通过迁移状态读取已准备或已切换的资料库。路径使用 Server 可见的绝对路径。

| action | 请求 | 结果 |
|---|---|---|
| `inventory` / `export` | `{}` / `{"path":"/writable/drive"}` | `library` 的作品、文件与字节清点。导出另含包路径和快照 ID |
| `inspect` | `{"path":"/media"}` | 读取迁移清单并按文件样本建议目录 |
| `check` / `prepare` | `path`、`snapshot`、`bindings` | 每个根键都需指定目录或空字符串。检查返回 `report`，准备成功返回 `candidate` |
| `activate` | `candidate`、`confirm: true` | 将已经准备的库登记为待切换 |
| `rollback` / `cancel` | `{"confirm":true}` | 预约切回上次使用的库或取消当前预约 |
| `reconnect` | 活动 `candidate`、`confirm: true` 和本次补接的 `bindings` | 核验后改绑当前库中的待接盘文件 |

切换在 Server 下次启动时生效。使用 `GET` 重新确认当前状态。 [操作示例](docs/guide.md#moving-an-existing-movie-library-to-another-server)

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

#### 失踪文件恢复与升级维护（2026-12-21）

以下写端点要求 Server 本机直连访问（`isDirectLocalRequest`）。

| Method / Path | 契约说明 |
| --- | --- |
| `GET /api/maintenance/file-recovery/candidates` | 只读快照，列出 `vanished` 状态的 `movie_files` 及待处理/已处理的恢复候选。 |
| `POST /api/maintenance/file-recovery/candidates/{candidateId}/confirm` | **本机**。重新核验候选文件在磁盘上存在且大小一致，然后原子重链，保留原 `file_id`、进度、萃取帧和字幕关联。 |
| `POST /api/maintenance/file-recovery/candidates/{candidateId}/reject` | **本机**。将候选标记为已拒绝，保持失踪记录与新文件各自独立。 |

播放处于 `vanished` 状态的文件会返回 `409 MOVIE_FILE_VANISHED`。离线 CLI 支持 `-maintenance upgrade-status`、`-maintenance upgrade-verify` 和 `-maintenance upgrade-rollback-check`。

### 4.19 资料库健康检查与修复

以下端点均要求本机直连管理权限（`localServerManagement`）。健康扫描默认只读；扫描与修复严格分离，不会在诊断阶段删除、覆盖、重新刮削或重扫。Settings → Maintenance 在 Web API 模式下提供扫描、JSON 导出、元数据修复确认和限定清理确认；Mock 模式明确禁用这些后端能力。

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

### 4.20 保存视图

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

可选字段 `filters.series` 以逗号分隔，统一保存为大写。例如 `"series": "SONE,START"` 会匹配两个系列中的任意一个，其他筛选条件同时生效。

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

### 4.21 个人洞察

Personal Insights 只返回有界聚合，不返回逐日或逐次完整播放历史。Web API 模式由 SQLite 在后端聚合；Mock 模式使用相同指标口径在服务适配器内部读取版本化本地观看时长和播放进度，原始行不会通过 `LibraryService` 暴露给页面。

时间范围固定为 `30d`、`90d`、`365d`、`all`。客户端应传 IANA `timezone`（例如 `Asia/Shanghai`）；省略时后端使用 `UTC`。响应总是回显实际包含首尾日的 `from`、`to`、`timezone`、生成时间 `generatedAt`，并在存在历史数据时返回 `dataSince`。后端二进制内嵌 IANA tzdata，避免 Windows 打包态依赖系统时区数据库。

#### `GET /api/insights/captures`

必填参数 `range`（`30d`、`90d`、`365d` 或 `all`），可选 IANA `timezone`（默认 `UTC`）。返回 `total`、`movies`、`actors`、`tags`、`enabled` 与 `canEdit`。每个排行榜最多包含 25 行，字段为 `name`、`movies`、`frames`、`positions`、`days`、`watched`、`covered`（`covered` 统计窗口内已观看且仍保留萃取帧的影片数）。不返回帧正文或具体时间戳。

#### `PUT /api/insights/captures/recommendations`

仅限 Server 本机直连请求。发送 `{"enabled":true}` 或 `{"enabled":false}`，响应以相同对象返回已保存布尔值。非法 body 返回 `400`，远程写入返回 `403`。默认关闭；开启后每日推荐快照使用 `v8-captures`，并可能包含带 `entityType` 与 `entityValue` 的 `capture_actor` 或 `capture_tag` 推荐理由。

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

### 4.22 漫画与写真资料库（Beta）

两个资料库默认均为关闭状态。`GET/PATCH /api/settings` 读写独立的 `comicLibraryEnabled`、`photoLibraryEnabled`、`autoComicLibraryWatch`、`autoPhotoLibraryWatch`、`comicReader`、`photoViewer`、`comicCache`、`photoCache` 及默认导入路径 ID。`GET` 还会返回 `comicLibraryPaths` 和 `photoLibraryPaths`。启用时无需先配置路径；扫描要求对应库已启用且已配置根目录。遵循标准 Host/CORS 与仅本机管理规则（PIN App Lock 已下线）。未启用时的内容或扫描请求返回结构化错误 `COMIC_LIBRARY_DISABLED` / `PHOTO_LIBRARY_DISABLED`（HTTP `400`）；设置与路径管理接口始终可用。

| Method | Route | 行为 |
| --- | --- | --- |
| GET / POST | `/api/library/comics/paths`, `/api/library/photos/paths` | 列出或新增独立根目录（新增仅本机直连） |
| PATCH / DELETE | `/api/library/comics/paths/{id}`, `/api/library/photos/paths/{id}` | 更新或移除根目录（仅本机直连） |
| GET | `/api/library/comics/paths/storage-status`, `/api/library/photos/paths/storage-status` | 查询漫画/写真已配置根目录的无状态存储可用性（`LibraryPathStorageStatusListDTO`） |
| POST | `/api/library/comics/paths/storage-status/check`, `/api/library/photos/paths/storage-status/check` | 执行实时存储探测；可选 body `{ libraryPathIds?: string[] }`（`LibraryPathStorageStatusListDTO`） |
| POST | `/api/library/comics/scans`, `/api/library/photos/scans` | 排队执行 ZIP/CBZ 扫描；可选 `paths` 限制在已配置根目录内 |
| POST | `/api/import/comics` | 将上传归档复制到默认漫画根目录；保留源文件并拒绝覆盖 |
| POST | `/api/import/photos` | 上传 ZIP/CBZ 到默认写真根目录；需启用写真 Beta；保留源文件、拒绝覆盖并排队扫描 |
| GET | `/api/library/comics`, `/api/library/photos` | 分页列出漫画或写真册 |
| GET | `/api/library/comics/{id}`, `/api/library/photos/{id}` | 获取单册详情（写真详情可能包含 `modelActorMatches`） |
| PATCH / DELETE | `/api/library/photos/{id}` | 更新写真展示标题（`title`）、收藏（`favorite`）、本地评分（`ratingSet` / `ratingClear` / `rating` 0–5），或删除索引（保留源归档） |
| PATCH | `/api/library/photos/books/{photoId}/tags` | 使用 `{ tags: string[] }` 替换个人标签（最多 64 个，每个不超过 64 字符）；需启用写真 Beta；返回更新后的 `PhotoBookDetailDTO`（含 `modelActorMatches`） |
| PATCH / DELETE | `/api/library/comics/{id}` | 更新漫画元数据 / 删除索引；`title` 写入展示标题覆盖层 |
| POST | `/api/library/comics/books/{id}/reveal` | 在本机文件管理器中定位源归档 |
| GET | `/api/library/comics/books/{id}/pages`, `/api/library/photos/books/{id}/pages` | 获取有序页面元数据 |
| GET | `/api/library/comics/books/{id}/pages/{index}/image`, `/api/library/photos/books/{id}/pages/{index}/image` | 获取页面原图 |
| GET | `/api/library/comics/books/{id}/pages/{index}/thumbnail`, `/api/library/photos/books/{id}/pages/{index}/thumbnail` | 获取页面缩略图；写真返回最长边 `<=420px` 的 JPEG 并支持私有 ETag 校验 |
| GET / PUT / DELETE | `/api/library/comics/books/{id}/progress` | 漫画阅读进度 |
| GET / PUT | `/api/library/comics/books/{id}/preferences` | 漫画阅读偏好 |
| GET / PUT | `/api/library/comics/books/{id}/comment`, `/api/library/photos/books/{id}/comment` | 单册个人备注（`{ body, updatedAt }`）；未保存时为空字符串；上限 10000 Unicode 标量；需启用对应 Beta |
| GET | `/api/library/comics/cache/status` | 查询独立漫画缓存占用 |
| POST | `/api/library/comics/cache/cleanup` | 仅清理漫画派生缓存 |

写真单册进度/偏好 API 与具体磁盘缓存清理尚未实现；`photoCache.maxBytes` 仍为预留项。默认写真导入目标供「添加媒体 → 写真」标签页使用。关闭 Beta 会保留设置、索引和归档并停止目录监听。UI 配置仅位于「设置 → 资料库」对应库启用时可见。

#### 书籍备注

`GET/PUT /api/library/comics/books/{comicId}/comment` 与 `GET/PUT /api/library/photos/books/{photoId}/comment` 为每册保存一条个人备注，独立于 `library_movie_comments`，并要求对应 Beta 开关开启。

成功：`200 ComicCommentDTO` 或 `200 PhotoCommentDTO`

```json
{
  "body": "备注正文",
  "updatedAt": "2026-09-12T12:00:00Z"
}
```

无保存备注时返回空 `body` 与空 `updatedAt`。`PUT` 会 trim 正文，最多接受 `10000` 个 Unicode 标量。Beta 未启用返回 `400 COMIC_LIBRARY_DISABLED` / `PHOTO_LIBRARY_DISABLED`；书籍不存在返回 `404 COMIC_BOOK_NOT_FOUND` / `PHOTO_BOOK_NOT_FOUND`；正文超长返回 `400 COMMON_BAD_REQUEST`。删除漫画或写真时会一并删除其备注。

#### 书籍评分

影片、漫画与写真详情页的评分卡片均位于信息列标签下方（宽度 `250px`）。由于封面比例不一，书籍评分卡片不放在封面列。书籍无站点/元数据评分，仅支持本地 `0–5` 半星评分。

- 漫画：`PATCH /api/library/comics/{comicId}`，字段 `ratingSet` / `ratingClear` / `rating`
- 写真：`PATCH /api/library/photos/{photoId}`，使用相同字段
- Beta 未启用返回 `400 COMIC_LIBRARY_DISABLED` / `PHOTO_LIBRARY_DISABLED`
- 书籍不存在返回 `404 COMIC_BOOK_NOT_FOUND` / `PHOTO_BOOK_NOT_FOUND`
- 分值越界返回 `400 COMMON_BAD_REQUEST`

#### 书籍展示标题

列表与详情的 `title` 为展示覆盖值：`COALESCE(NULLIF(TRIM(user_title), ''), title)`。扫描仍更新源文件名 `title`，不会清空 `user_title`（迁移 `0050_comic_photo_user_title.sql`）。

- 漫画：沿用 `PATCH /api/library/comics/{comicId}` 的 `title` 写入 `user_title`
- 写真：`PATCH /api/library/photos/{photoId}` 接受相同 `title` 字段
- 拒绝空标题，上限为 `500` 个 Unicode 标量（`COMMON_BAD_REQUEST`）
- `translate_title` action 接受 `movieId` / `comicId` / `photoId` 三选一；确认后经 `update_comic_title` / `update_photo_title` 写入覆盖层

#### 写真归档上传（2026-09-11）

`POST /api/import/photos` 接受 multipart `files`（ZIP/CBZ）及可选 `totalBytes`；使用已配置的 `defaultPhotoImportLibraryPathId`，复制完成后返回 HTTP `202` 与 `import.photos` `TaskDTO`，并报告 `completedFiles`、`failedFiles`、`errorItems` 及启动扫描后的 `scanTaskId`。`202` 响应可能为 `failed` 或 `partial_failed`，调用方必须检查状态。缺少目标路径返回 `PHOTO_IMPORT_TARGET_MISSING`，未启用 Beta 返回 `PHOTO_LIBRARY_DISABLED`，冲突返回 `PHOTO_IMPORT_CONFLICT`。文件仅复制至已配置写真根目录且绝不覆盖现有归档。MCP 不可发起写真导入；启用写真 Beta 后，`get_task_status` 可读取 `import.photos`。

#### 书籍页面预览（2026-09-11）

写真 `/thumbnail` 现派生最长边 `<=420px` 的 JPEG，不再直接返回原图。独立进程内 LRU 缓存上限为 `32 MiB`；源归档大小/mtime 变化会使条目失效，通过访问校验后匹配的 `If-None-Match` 返回 `304`。生成过程串行化，受 `32 MiB` 源字节与 `24M` 源像素上限约束。无效或超限源返回 `422 PHOTO_ARCHIVE_READ_FAILED`；`/image` 仍返回原始字节。无新增 API 或持久化写真缓存表写入；`photoCache.maxBytes` 继续预留给未来磁盘缓存策略。

前端预览网格按批替换而不累积整册：自适应两行、4–20 格、基于视口的图片加载与页码导航。因未实现对应服务端端点，写真编辑/删除/定位入口保持隐藏（注：后端现已支持标签、标题、收藏、评分与索引删除）。

### 4.23 愿望单集成

#### 外部浏览器插件集成

以下两个集成端点均要求设置项 `browserPluginEnabled=true`（否则返回 `403 BROWSER_PLUGIN_DISABLED`）。不再使用 Bearer Token；旧版 `/api/integrations/wishlist/tokens` 管理端点已移除。仅这两个 `POST` 端点允许浏览器扩展 Origin（`chrome-extension://` 与 `moz-extension://`）。

- `POST /api/integrations/wishlist/items`：严格 JSON（上限 `64 KiB`，拒绝未知字段），含必填 `code` 与可选 `sourceUrl`（无凭证的 HTTP/HTTPS URL）：

```http
POST /api/integrations/wishlist/items
Content-Type: application/json

{"code":"SSIS-001","sourceUrl":"https://javdb.com/v/example"}
```

持久写入成功返回 `201 {"id":"...","result":"created"}`。重复或已关联条目返回 `200`，`result` 为 `existing` 或 `in_library`。成功表示已受理入队，不代表刮削已完成。未知字段或非法番号返回 `400 WISHLIST_INVALID_INPUT`；同一客户端 IP 每分钟超过 60 次提交返回 `429 COMMON_RATE_LIMITED`（`Retry-After: 60`）。重试幂等，重新添加不会撤销用户的完成标记。

- `POST /api/integrations/wishlist/status`：严格 JSON `{ "codes": string[] }`（1–100 个番号）。返回 `200 WishlistStatusDTO`（`Cache-Control: no-store`），结构为 `{ "statusMap": { "<code>": { "added": boolean } } }`。使用愿望单身份别名匹配；已删除条目报告为未添加。

#### 应用内路由

使用普通应用 HTTP API 访问边界：

| Method | Path | 行为 |
| --- | --- | --- |
| GET | `/api/wishlist/items` | 参数：`status`、`q`、`cursor`、`limit`；返回 `items`、`total`、`pendingCount`、`nextCursor` |
| GET | `/api/wishlist/items/{id}` | 元数据、补充状态、资产、备注、`sourceUrl`、完成状态及关联影片 ID |
| GET | `/api/wishlist/items/{id}/playback` | 按需检测固定站点可用性（`Jable`、`MISSAV`；经已配置代理 8 秒超时，最多 3 次同主机 HTTPS 重定向，`Cache-Control: no-store`）；返回 `{ results: [{ site, status: "available" \| "missing" \| "blocked" \| "unknown", url? }] }` |
| PATCH | `/api/wishlist/items/{id}` | 必填 `version`，可选 `code`、`note`、`completed`；版本冲突返回 `409` |
| DELETE | `/api/wishlist/items/{id}` | 仅删除愿望单条目，返回 `204` |
| POST | `/api/wishlist/items/{id}/refresh` | 合并/入队元数据补充任务，返回 `202` |
| PUT | `/api/wishlist/items/{id}/library-links` | `{ "movieId": "...", "excluded": false }`；手动确认或排除关联，返回 `204` |
| GET | `/api/wishlist/items/{id}/assets/{assetId}` | 获取本地缓存图片；`thumbnail=1` 返回缩略图 |

### 4.24 离线路径迁移 CLI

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
  hasLtx: boolean
  coverVariants?: ImageVariantDTO[]
  thumbVariants?: ImageVariantDTO[]
  fileCount: number
  id: string
  title: string
  code: string
  studio: string
  actors: string[]
  tags: string[]
  userTags?: string[]
  runtimeMinutes: number
  rating: number
  userRating?: number | null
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
  previewVariants?: Record<string, ImageVariantDTO[]>
  files?: MovieFileDTO[]
  summary: string
  previewImages?: string[]
  previewVideoUrl?: string
  metadataRating: number
  userRating?: number | null
  actorAvatarUrls?: Record<string, string>
  metadataProvider?: string
  director?: string
  homepage?: string
  fieldProvenance?: MovieFieldProvenanceDTO[]
  userCover?: MovieUserCoverDTO
}
```

### 5.4 `SettingsDTO`

```ts
interface SettingsDTO {
  subtitleProvider: SubtitleSettings
  discoveryEnabled: boolean
  libraryPaths: LibraryPathDTO[]
  defaultImportLibraryPathId?: string
  backupDirectory: string
  player: PlayerSettingsDTO
  organizeLibrary: boolean
  comicLibraryEnabled: boolean
  autoComicLibraryWatch: boolean
  comicLibraryPaths: ComicLibraryPathDTO[]
  defaultComicImportLibraryPathId?: string
  comicReader: ComicReaderSettingsDTO
  comicCache: ComicCacheSettingsDTO
  photoLibraryEnabled: boolean
  autoPhotoLibraryWatch: boolean
  photoLibraryPaths: PhotoLibraryPathDTO[]
  defaultPhotoImportLibraryPathId?: string
  photoViewer: PhotoViewerSettingsDTO
  photoCache: PhotoCacheSettingsDTO
  autoLibraryWatch: boolean
  autoActorProfileScrape: boolean
  autoDownloadUpdates: boolean
  launchAtLogin: boolean
  launchAtLoginSupported: boolean
  lanEnabled: boolean
  browserPluginEnabled: boolean
  lanListening: boolean
  lanAccessUrls: string[]
  curatedFrameExportFormat: "jpg" | "webp" | "png"
  curatedFrameExportMode: "raw" | "watermarked"
  metadataMovieProvider: string
  metadataMovieProviders: string[]
  metadataMovieProviderChain: string[]
  metadataMovieScrapeMode: "auto" | "specified" | "chain"
  metadataMovieStrategy?: "auto-global" | "auto-cn-friendly" | "custom-chain" | "specified"
  proxy: ProxySettingsDTO
  aiProvider: AIProviderSettingsDTO
  aiGovernance?: AIGovernanceDTO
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
  maxParallelChunks?: number
  uploadId: string
  targetPath: string
  chunkSize: number
  bytesReceived: number
  totalBytes: number
  state: "uploading" | "committing" | "committed" | "aborted" | string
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

### 5.12 `DirectoryRepairReport`

`previewId` 和 `items[]`。每项返回 `source`、可选 `target`（相对路径）、`status`，可选图片计数 `images`、`unresolved` 和字幕警告 `subtitleWarning`。预览状态为 `ready`、`relink`、`unknown` 或 `blocked`。执行后可操作项变为 `moved`、`linked`、`retained`（路径已更新，源文件仍在）或 `failed`。

## 6. 全路由清单

本清单与 `backend/internal/server/server.go`、`wishlist_handlers.go`、`subtitle_handlers.go`、`task_center_handlers.go` 当前注册的全部 **235** 条路由 1:1 对齐（`POST/DELETE /api/mcp` 对应一条无方法限定的 `HandleFunc("/api/mcp")` 注册）。

| Method | Path | 响应 |
| --- | --- | --- |
| `GET` | `/api/health` | `HealthDTO`（含 `canManageLibraryPaths`、`buildStamp`） |
| `GET` | `/api/server-info` | `ServerInfoDTO` |
| `GET` | `/discovery/description.xml` | `application/xml` UPnP 设备描述（未启用发现或 loopback 返回 `404`） |
| `GET` | `/api/auth/status` | `AuthStatusDTO`（兼容存根，固定返回解锁状态） |
| `GET` | `/api/connected-clients` | `ConnectedClientsDTO`（仅本机直连） |
| `GET` | `/api/events` | SSE `TaskEventDTO` stream |
| `GET` | `/api/dev/performance` | `DevPerformanceSummaryDTO` |
| `GET` | `/api/app-update/status` | `AppUpdateStatusDTO` |
| `POST` | `/api/app-update/check` | `AppUpdateStatusDTO` |
| `POST` | `/api/app-update/download` | `AppUpdateStatusDTO` |
| `POST` | `/api/app-update/install` | `AppUpdateStatusDTO` |
| `DELETE` | `/api/app-update/downloaded-installer` | `AppUpdateStatusDTO` |
| `GET` | `/api/maintenance/migration/jobs/{id}` | 后台迁移任务（仅本机直连） |
| `GET` | `/api/maintenance/migration` | `portable.Result`（仅本机直连） |
| `POST` | `/api/maintenance/migration/{action}` | `portable.Result` 或 `202` 后台任务（仅本机直连；action: `inventory`/`export`/`inspect`/`check`/`prepare`/`activate`/`rollback`/`cancel`/`reconnect`） |
| `GET` | `/api/maintenance/backups/latest` | `BackupFileSelectionDTO`（仅本机直连） |
| `POST` | `/api/maintenance/backups/inspect-file` | `BackupFileInspectionDTO`（仅本机直连，multipart 最大 8 GiB） |
| `POST` | `/api/maintenance/backups` | `BackupManifestDTO`（仅本机直连） |
| `POST` | `/api/maintenance/backups/verify` | `BackupVerificationDTO`（仅本机直连） |
| `POST` | `/api/maintenance/backups/preflight` | `BackupRestorePreflightDTO`（仅本机直连） |
| `POST` | `/api/library/health/scan` | `LibraryHealthReportDTO`（仅本机直连） |
| `POST` | `/api/library/health/repairs` | `LibraryHealthRepairDTO`（仅本机直连） |
| `GET` | `/api/library/health/repairs/{repairId}` | `LibraryHealthRepairDTO`（仅本机直连） |
| `POST` | `/api/library/health/actions` | `TaskDTO`（仅本机直连） |
| `GET` | `/api/metadata/scrape-batches` | `MetadataScrapeBatchListDTO` |
| `GET` | `/api/metadata/scrape-batches/{batchId}` | `MetadataScrapeBatchDetailDTO` |
| `POST` | `/api/metadata/scrape-batches/{batchId}/revert` | 批次/部分撤销结果（仅本机直连） |
| `GET` | `/api/maintenance/file-recovery/candidates` | `FileRecoverySnapshotDTO` |
| `POST` | `/api/maintenance/file-recovery/candidates/{candidateId}/confirm` | 确认恢复关联（仅本机直连） |
| `POST` | `/api/maintenance/file-recovery/candidates/{candidateId}/reject` | 拒绝候选（仅本机直连） |
| `GET` | `/api/library/topics` | `{ items: LibraryTopicDTO[] }` |
| `GET` | `/api/library/topics/{topicId}` | `LibraryTopicDTO` |
| `PATCH` | `/api/library/topics/{topicId}` | `LibraryTopicDTO` |
| `GET` | `/api/homepage/topics` | `{ items: HomepageTopicGroupDTO[] }` |
| `GET` | `/api/ai/tag-organizations` | `{ items: TagOrganizationJobDTO[] }` |
| `GET` | `/api/ai/tag-organizations/stats` | `TagOrganizationStatsDTO` |
| `GET` | `/api/ai/tag-organizations/issues` | `{ items: TagOrganizationItemDTO[] }` |
| `POST` | `/api/ai/tag-organizations` | `202 TagOrganizationJobDTO` |
| `POST` | `/api/ai/tag-organizations/preview` | `OrganizationPreviewDTO` |
| `GET` | `/api/ai/tag-organizations/{jobId}` | `TagOrganizationJobDTO` |
| `DELETE` | `/api/ai/tag-organizations/{jobId}` | `204` |
| `GET` | `/api/ai/tag-organizations/{jobId}/{operation}` | `{ items: TagOrganizationItemDTO[] }`（operation: `items`） |
| `POST` | `/api/ai/tag-organizations/{jobId}/{operation}` | `TagOrganizationJobDTO` 或 `TagOrganizationUndoDTO`（operation: `cancel`/`retry`/`undo`） |
| `GET` | `/api/ai/book-organizations` | `{ jobs: BookOrganizationJob[] }` |
| `GET` | `/api/ai/book-organizations/stats` | `BookOrganizationStatsDTO` |
| `GET` | `/api/ai/book-organizations/issues` | `{ items: BookOrganizationIssueDTO[] }` |
| `POST` | `/api/ai/book-organizations` | `202 BookOrganizationJob`（仅本机直连） |
| `GET` | `/api/ai/book-organizations/{jobId}/items` | `{ items: BookOrganizationItem[] }` |
| `POST` | `/api/ai/book-organizations/{jobId}/{operation}` | `BookOrganizationJob`（仅本机直连；operation: `cancel`/`retry`/`review`） |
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
| `POST` | `/api/library/movies/summaries` | `MovieCardsDTO` |
| `GET` | `/api/library/actors` | `ActorsListDTO` |
| `GET` | `/api/library/actors/profile` | `ActorProfileDTO` |
| `GET` | `/api/library/actors/{name}/asset/avatar` | image |
| `POST` | `/api/library/actors/scrape` | `TaskDTO` |
| `GET` | `/api/library/actors/tags` | `ActorTagOption[]` |
| `GET` | `/api/library/actors/curation` | `CurationHistory` |
| `PATCH` | `/api/library/actors/curation` | `{}` |
| `POST` | `/api/library/photos/link-models` | `PhotoLinkBatch` |
| `PATCH` | `/api/library/actors/tags` | `ActorListItemDTO` |
| `PATCH` | `/api/library/actors/external-links` | `ActorProfileDTO` |
| `POST` | `/api/library/actors/merge-preview` | `ActorMergePreviewDTO` |
| `POST` | `/api/library/actors/merge` | `ActorMergeAuditDTO` |
| `GET` | `/api/library/actors/merge-audits` | `ActorMergeAuditListDTO` |
| `GET` | `/api/insights/captures` | `CaptureInsights` |
| `PUT` | `/api/insights/captures/recommendations` | `{ enabled: boolean }`（仅本机直连） |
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
| `GET` | `/api/library/movies/{movieId}` | `MovieDetailDTO` |
| `PATCH` | `/api/library/movies/{movieId}` | `MovieDetailDTO` |
| `POST` | `/api/library/movies/{movieId}/field-protection` | `MovieDetailDTO`（仅本机直连） |
| `PUT` | `/api/library/movies/{movieId}/files/{fileId}/ltx` | `MovieFileLTXDTO` |
| `GET` | `/api/library/trashed-movie-files` | `{ items: TrashedMovieFileDTO[], hasMore: boolean }` |
| `DELETE` | `/api/library/movies/{movieId}/files/{fileId}` | `204` |
| `POST` | `/api/library/movies/{movieId}/files/{fileId}/restore` | `204` |
| `POST` | `/api/library/movies/{movieId}/restore` | `204` |
| `POST` | `/api/library/movies/{movieId}/scrape` | `TaskDTO` |
| `POST` | `/api/library/movies/{movieId}/clips` | `202 TaskDTO` |
| `POST` | `/api/library/movies/{movieId}/frame` | `image/png` |
| `DELETE` | `/api/tasks/{taskId}/clip` | `204` |
| `POST` | `/api/library/metadata-scrape` | `MetadataRefreshQueuedDTO` |
| `DELETE` | `/api/library/movies/{movieId}` | `204` |
| `GET` | `/api/settings` | `SettingsDTO` |
| `PATCH` | `/api/settings` | `SettingsDTO`（仅本机直连） |
| `POST` | `/api/settings/logs/reveal` | `204`（仅本机直连） |
| `POST` | `/api/import/movies` | `TaskDTO` |
| `POST` | `/api/import/movies/code-check` | `ImportMovieCodeCheckDTO` |
| `POST` | `/api/import/movies/uploads` | `MovieImportUploadDTO` |
| `GET` | `/api/import/movies/uploads/{uploadId}` | `MovieImportUploadDTO` |
| `DELETE` | `/api/import/movies/uploads/{uploadId}` | `204` |
| `PUT` | `/api/import/movies/uploads/{uploadId}/files/{fileId}/chunks/{chunkIndex}` | `MovieImportUploadDTO` 或 `?ack=minimal` 返回 `204` |
| `POST` | `/api/import/movies/uploads/{uploadId}/commit` | `TaskDTO` |
| `POST` | `/api/import/comics` | `202 TaskDTO` |
| `POST` | `/api/import/photos` | `202 TaskDTO` |
| `POST` | `/api/library/paths` | `AddLibraryPathResponse`（仅本机直连） |
| `GET` | `/api/library/paths/storage-status` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/paths/storage-status/check` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/transfers` | `TransferReport[]`（仅本机直连） |
| `POST` | `/api/library/paths/{id}/directory-repair` | `DirectoryRepairReport`（仅本机直连） |
| `POST` | `/api/library/paths/{id}/reveal` | `204`（仅本机直连） |
| `POST` | `/api/library/paths/{id}/storage-binding/rebind` | `LibraryPathStorageStatusDTO`（仅本机直连） |
| `PATCH` | `/api/library/paths/{id}` | `LibraryPathDTO`（仅本机直连） |
| `DELETE` | `/api/library/paths/{id}` | `204`（仅本机直连） |
| `POST` | `/api/scans` | `TaskDTO` |
| `GET` | `/api/library/comics/paths` | `ComicLibraryPathDTO[]` |
| `GET` | `/api/library/comics/paths/storage-status` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/comics/paths/storage-status/check` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/comics/paths` | `AddComicLibraryPathResponse`（仅本机直连） |
| `PATCH` | `/api/library/comics/paths/{id}` | `ComicLibraryPathDTO`（仅本机直连） |
| `DELETE` | `/api/library/comics/paths/{id}` | `204`（仅本机直连） |
| `GET` | `/api/library/photos/paths` | `PhotoLibraryPathDTO[]` |
| `GET` | `/api/library/photos/paths/storage-status` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/photos/paths/storage-status/check` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/photos/paths` | `AddPhotoLibraryPathResponse`（仅本机直连） |
| `PATCH` | `/api/library/photos/paths/{id}` | `PhotoLibraryPathDTO`（仅本机直连） |
| `DELETE` | `/api/library/photos/paths/{id}` | `204`（仅本机直连） |
| `POST` | `/api/library/photos/scans` | `202 TaskDTO` |
| `GET` | `/api/library/photos` | `PhotoBooksPageDTO` |
| `GET` | `/api/library/photos/{photoId}` | `PhotoBookDetailDTO` |
| `PATCH` | `/api/library/photos/{photoId}` | `PhotoBookDetailDTO` |
| `DELETE` | `/api/library/photos/{photoId}` | `204` |
| `PATCH` | `/api/library/photos/books/{photoId}/tags` | `PhotoBookDetailDTO` |
| `GET` | `/api/library/photos/books/{photoId}/comment` | `PhotoCommentDTO` |
| `PUT` | `/api/library/photos/books/{photoId}/comment` | `PhotoCommentDTO` |
| `GET` | `/api/library/photos/books/{photoId}/pages` | `PhotoPageDTO[]` |
| `GET` | `/api/library/photos/books/{photoId}/pages/{pageIndex}/image` | image |
| `GET` | `/api/library/photos/books/{photoId}/pages/{pageIndex}/thumbnail` | JPEG image（`<=420px`，支持 ETag/304） |
| `POST` | `/api/library/comics/scans` | `202 TaskDTO` |
| `GET` | `/api/library/comics/cache/status` | `ComicCacheStatusDTO` |
| `POST` | `/api/library/comics/cache/cleanup` | `ComicCacheStatusDTO`（仅本机直连） |
| `GET` | `/api/library/comics` | `ComicBooksPageDTO` |
| `GET` | `/api/library/comics/{comicId}` | `ComicBookDetailDTO` |
| `PATCH` | `/api/library/comics/{comicId}` | `ComicBookDetailDTO` |
| `DELETE` | `/api/library/comics/{comicId}` | `204` |
| `POST` | `/api/library/comics/books/{comicId}/reveal` | `204` |
| `GET` | `/api/library/comics/books/{comicId}/pages` | `ComicPageDTO[]` |
| `GET` | `/api/library/comics/books/{comicId}/pages/{pageIndex}/image` | image |
| `GET` | `/api/library/comics/books/{comicId}/pages/{pageIndex}/thumbnail` | image |
| `GET` | `/api/library/comics/books/{comicId}/progress` | `ComicReadingProgressDTO` |
| `PUT` | `/api/library/comics/books/{comicId}/progress` | `ComicReadingProgressDTO` |
| `DELETE` | `/api/library/comics/books/{comicId}/progress` | `204` |
| `GET` | `/api/library/comics/books/{comicId}/preferences` | `ComicReadingPreferencesDTO` |
| `PUT` | `/api/library/comics/books/{comicId}/preferences` | `ComicReadingPreferencesDTO` |
| `GET` | `/api/library/comics/books/{comicId}/comment` | `ComicCommentDTO` |
| `PUT` | `/api/library/comics/books/{comicId}/comment` | `ComicCommentDTO` |
| `GET` | `/api/tasks/recent` | `RecentTasksDTO` |
| `GET` | `/api/tasks/{taskId}/artifact` | GIF / MP4 / WebM artifact |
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
| `GET` | `/api/curated-frames/{id}/motion` | GIF motion artifact |
| `GET` | `/api/curated-frames/{id}/image` | image |
| `PATCH` | `/api/curated-frames/{id}/tags` | `204` |
| `DELETE` | `/api/curated-frames/{id}` | `204` |
| `POST` | `/api/curated-frames/export` | image / zip |
| `POST` | `/api/providers/ping` | `ProviderHealthDTO`（仅本机直连） |
| `POST` | `/api/providers/ping-all` | `PingAllProvidersResponse`（仅本机直连） |
| `POST` | `/api/proxy/ping-javbus` | `ProxyJavBusPingResponse`（仅本机直连） |
| `POST` | `/api/proxy/ping-google` | `ProxyJavBusPingResponse`（仅本机直连） |
| `POST` | `/api/subtitles/provider/key` | `{ apiKey: string }`（仅本机直连，`no-store`） |
| `GET` | `/api/library/movies/{movieId}/subtitle-audio-tracks` | `SubtitleAudioTrack[]` |
| `POST` | `/api/subtitles/provider/test` | `{ ok, uploadPolicyVerified }`（仅本机直连） |
| `GET` | `/api/subtitles/settings` | `SubtitleSettings` |
| `POST` | `/api/library/movies/{movieId}/subtitle-jobs` | `202 SubtitleJob`（仅本机直连） |
| `GET` | `/api/library/movies/{movieId}/subtitle-jobs` | `SubtitleJob[]` |
| `GET` | `/api/subtitle-jobs` | `SubtitleJob[]` |
| `GET` | `/api/library/movies/{movieId}/subtitles` | `SubtitleAsset[]` |
| `GET` | `/api/subtitle-jobs/{jobId}` | `SubtitleJob` |
| `POST` | `/api/subtitle-jobs/{jobId}/{action}` | `SubtitleJob`（仅本机直连；action: `cancel`/`retry`/`restart`） |
| `GET` | `/api/subtitles/{assetId}/content` | UTF-8 subtitle/text body |
| `POST` | `/api/subtitles/{assetId}/reveal` | `{ ok: true }`（仅本机直连） |
| `GET` | `/api/task-center/summary` | `TaskCenterSummary` |
| `GET` | `/api/task-center/tasks` | `TaskCenterPage` |
| `GET` | `/api/task-center/tasks/{taskKey}` | `TaskCenterTask` |
| `POST` | `/api/ai/provider/models` | `AIModelsResponse`（仅本机直连） |
| `POST` | `/api/ai/provider/test` | `AIProviderTestResponse`（仅本机直连） |
| `POST` | `/api/ai/actions/{name}` | `AIActionPreviewDTO` |
| `POST` | `/api/ai/confirm` | `AIToolApplyDTO` |
| `GET` | `/api/ai/settings` | `AIGovernanceDTO` |
| `PATCH` | `/api/ai/settings` | `AIGovernanceDTO`（仅本机直连） |
| `GET` | `/api/ai/usage` | `AIReportDTO`（仅本机直连） |
| `GET` | `/api/ai/audit` | `AIAuditPageDTO`（仅本机直连） |
| `POST` | `/api/ai/cleanup` | `AICleanupDTO`（仅本机直连） |
| `GET` | `/api/ai/mcp/settings` | `MCPSettingsDTO` |
| `PATCH` | `/api/ai/mcp/settings` | `MCPSettingsDTO`（仅本机直连） |
| `POST` | `/api/ai/mcp/token/rotate` | `MCPSettingsDTO`（仅本机直连，一次性含 `issuedToken`） |
| `DELETE` | `/api/ai/mcp/token` | `MCPSettingsDTO`（仅本机直连） |
| `GET` | `/api/ai/mcp/snapshots` | `MCPSnapshotBatchListDTO` |
| `GET` | `/api/ai/mcp/snapshots/{batchId}` | `MCPSnapshotBatchDetailDTO` |
| `POST` | `/api/ai/mcp/snapshots/{batchId}/revert` | `MCPSnapshotRevertResultDTO`（仅本机直连） |
| `POST` | `/api/ai/mcp/snapshots/entries/{entryId}/revert` | `MCPSnapshotRevertResultDTO`（仅本机直连） |
| `POST/DELETE` | `/api/mcp` | MCP Streamable HTTP（JSON-RPC 2.0，Bearer Token 鉴权） |
| `POST` | `/api/integrations/wishlist/items` | `201 { id, result: "created" }` 或 `200 { id, result: "existing" \| "in_library" }`（需 `browserPluginEnabled=true`） |
| `POST` | `/api/integrations/wishlist/status` | `WishlistStatusDTO`（需 `browserPluginEnabled=true`） |
| `GET` | `/api/wishlist/items` | `WishlistPageDTO` |
| `GET` | `/api/wishlist/items/{id}` | `WishlistItemDTO` |
| `GET` | `/api/wishlist/items/{id}/playback` | `{ results: [{ site, status, url? }] }` |
| `PATCH` | `/api/wishlist/items/{id}` | `WishlistItemDTO` |
| `DELETE` | `/api/wishlist/items/{id}` | `204` |
| `POST` | `/api/wishlist/items/{id}/refresh` | `202` |
| `PUT` | `/api/wishlist/items/{id}/library-links` | `204` |
| `GET` | `/api/wishlist/items/{id}/assets/{assetId}` | local image |

## 7. 维护规则

后续维护或新增 API 时请同步更新：

1. `backend/internal/server/server.go` 或对应 handler 文件。
2. `backend/internal/contracts/contracts.go`（及对应子包契约文件）中的 DTO、错误码和注释。
3. `src/api/types.ts` 和 `src/api/endpoints.ts`。
4. **同时**更新 `API.md`（英文）与 `API.zh-CN.md`（简体中文），保持两份文档的 1–7 章节结构、Endpoint Reference、DTO 速查与全路由清单完全同步。
5. 如果新增端点或改变公开行为，还要按仓库规则同步 `.cursor/rules/project-facts.mdc`、`README.md`、`README.zh-CN.md`、`CLAUDE.md`、`docs/guide.md` 及相关 reference 文档。

兼容性建议：

- 新字段优先做可选字段，旧客户端可忽略。
- 变更枚举值前先确认前端、Android、桌面壳和脚本是否都已支持。
- 媒体端点不要改成 JSON envelope。
- `204 No Content` 接口不要新增 JSON body，除非同步所有客户端。
- 需要长耗时的操作优先返回 `202 TaskDTO`，避免客户端持有长连接。
- 新增错误场景时优先复用现有错误码；需要稳定区分时再新增错误码。
- 新增 query/body 字段时在 handler、Go DTO、TS types 及两份 API 文档中同时落地。
