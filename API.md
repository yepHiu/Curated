<p align="center">
  English · <a href="API.zh-CN.md">简体中文</a>
</p>

# Curated Backend HTTP API Guide

This document is the public HTTP API guide for the Curated repository, serving the Web frontend, Android app, LAN clients, and other derivative clients connecting to the same Go backend.

It describes only endpoints currently implemented by the Go HTTP backend and introduces no new API behavior.

Implementation entry points:

- Route registration: `backend/internal/server/server.go`
- Split handlers: `backend/internal/server/*.go`
- Backend DTOs / error codes: `backend/internal/contracts/contracts.go`
- Frontend API wrappers: `src/api/endpoints.ts`
- Frontend types: `src/api/types.ts`

Last verified: 2026-12-27.

## 1. Quick Start

### 1.1 Base URL

All HTTP API endpoints are mounted under the `/api` prefix (except the optional UPnP discovery XML at `/discovery/description.xml`).

Common addresses:

| Scenario | API Base URL |
| --- | --- |
| Go backend dev mode | `http://127.0.0.1:8080/api` |
| Vite frontend proxy | Same-origin `/api`, proxied by Vite to `127.0.0.1:8080` |
| Packaged local backend | Usually `http://127.0.0.1:8081/api`, per release config |
| Android / LAN clients | `http://<server-host-ip>:<port>/api`, e.g. `http://192.168.1.23:8080/api` |

Derivative clients should make the Base URL configurable and strip any trailing `/` before saving.

### 1.2 Minimal Connectivity Check

```bash
curl http://127.0.0.1:8080/api/health
```

Typical response:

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

### 1.3 Android / Non-Browser Client Notes

When using OkHttp, Retrofit, Ktor Client, or another HTTP client on Android:

- Point the Base URL at the Server machine IP: `http://<server-ip>:8080/api`.
- During development over plain HTTP, allow cleartext traffic for that IP in Android's network security config.
- PIN App Lock was retired on 2026-12-25 (`GET /api/auth/status` returns a fixed unlocked compatibility payload). Regular HTTP APIs no longer require a `curated_auth` cookie; however, direct-local-only management endpoints (`localServerManagement` / `localLibraryPathManagement`) return `403` for non-loopback LAN clients.
- Media URLs in DTOs may be relative paths, e.g. `/api/library/movies/{id}/stream`. Resolve them against the backend origin: `http://<server-ip>:8080/api/...`.
- Always URL-encode path parameters, especially actor names, movie IDs, curated frame IDs, and HLS filenames.
- Do not parse large uploads, video streams, image assets, or export downloads as JSON.

## 2. General Protocol Conventions

### 2.1 Success Responses Have No Envelope

Successful HTTP API calls return the DTO directly rather than wrapping it in `{ "ok": true, "data": ... }`.

Example:

```json
{
  "items": [],
  "total": 0,
  "limit": 50,
  "offset": 0
}
```

Empty success responses use `204 No Content` (for example deletes, restores, recording played movies, and updating playback progress).

### 2.2 Error Responses

Failed requests return an `AppError` JSON payload:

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

Fields:

| Field | Meaning |
| --- | --- |
| `code` | Stable machine-readable error code |
| `message` | Brief caller-facing description |
| `retryable` | Derived by the backend from status code; `5xx` is typically `true` |
| `details` | Optional structured debug details |

Common HTTP statuses:

| Status | Scenario |
| --- | --- |
| `200 OK` | Standard query or update returning a DTO |
| `201 Created` | Created upload session, library path, or playback session |
| `202 Accepted` | Async task accepted (scan, import, scrape, etc.) |
| `204 No Content` | Operation succeeded with no response body |
| `400 Bad Request` | Invalid parameter, JSON, file, or business precondition |
| `401 Unauthorized` | Invalid or missing Bearer Token on `/api/mcp` (legacy PIN checks are retired) |
| `403 Forbidden` | Rejected Origin / Host, remote call to a local-only management endpoint, or disabled browser plugin integration |
| `404 Not Found` | Resource not found |
| `409 Conflict` | State conflict (e.g. scan in progress, target file exists, trash conflict) |
| `423 Locked` | Reserved for compatibility (PIN App Lock is retired; no longer returned) |
| `429 Too Many Requests` | Rate limit reached (e.g. wishlist external intake or AI write/model limits) |
| `500 Internal Server Error` | Internal backend error or unconfigured runtime capability |

Core error codes:

| Error code | Typical meaning |
| --- | --- |
| `COMMON_BAD_REQUEST` | Invalid query param, JSON, file, or field value |
| `COMMON_FORBIDDEN` | Browser Origin or Host is not permitted by the server |
| `COMMON_NOT_FOUND` | Resource not found |
| `COMMON_INTERNAL` | Internal backend error |
| `COMMON_CONFLICT` | Operation not allowed in current state |
| `COMMON_RATE_LIMITED` | Rate limit exceeded (e.g. 60 wishlist intake submissions/min per IP) |
| `SERVER_SETTINGS_READ_ONLY` | Remote client called a local-only server settings/management endpoint (`403`) |
| `LIBRARY_PATHS_READ_ONLY` | Remote client tried to modify/reveal/rebind library root paths (`403`) |
| `APP_UPDATE_REMOTE_DISABLED` | Remote client tried to download/install/clear an update installer (`403`) |
| `BROWSER_PLUGIN_DISABLED` | `browserPluginEnabled=false`; rejects browser plugin wishlist integration requests (`403`) |
| `AI_RATE_LIMITED` | AI organization job or gateway hit a rate limit (`429`) |
| `AUTH_LOCKED` | Reserved compatibility code; no longer returned after PIN App Lock retirement |
| `AUTH_INVALID_PIN` | Reserved compatibility code; no longer returned after PIN App Lock retirement |
| `AUTH_PIN_REQUIRED_FOR_LAN` | Reserved compatibility code; LAN access is independent of PIN |
| `IMPORT_TARGET_NOT_CONFIGURED` | No default import library path is configured |
| `IMPORT_TARGET_UNAVAILABLE` | Default import library path is unavailable |
| `IMPORT_CONFLICT` | Target file already exists |
| `IMPORT_NOT_ENOUGH_SPACE` | Insufficient disk space |
| `IMPORT_COPY_FAILED` | Import copy failed |
| `IMPORT_SCAN_FAILED` | File imported, but follow-up scan failed to start |
| `IMPORT_UPLOAD_PERSIST_FAILED` | Chunk written to disk, but range or session state failed to persist; safe to retry the same range |
| `IMPORT_UPLOAD_UNRECOVERABLE` | Upload staging file or commit result cannot be safely reconciled with SQLite |
| `IMPORT_UPLOAD_EXPIRED` | Upload session exceeded its sliding TTL and entered expiry cleanup |
| `APP_UPDATE_DOWNLOAD_FAILED` | Update installer download failed |
| `APP_UPDATE_INSTALL_FAILED` | Update installer failed to launch |
| `CURATED_EXPORT_ACTOR_MISMATCH` | `actorName` does not belong to one of the exported curated frames |
| `PROVIDER_NOT_FOUND` | Metadata provider name does not exist |
| `PROVIDER_PING_FAILED` | Provider connectivity check failed |

### 2.3 Authentication and Access Boundaries

PIN App Lock was retired on 2026-12-25. The backend removed `withAuthLock` along with `POST /api/auth/setup-pin`, `POST /api/auth/unlock`, `POST /api/auth/change-pin`, `POST /api/auth/lock`, `PATCH /api/auth/settings`, and `/api/auth/sessions*`. `clearLegacyAuthCookie` automatically expires any stale `curated_auth` cookie sent by clients. `GET /api/auth/status` remains only as a public compatibility stub returning an unlocked status (see §4.2).

Active access boundaries:

1. **Host / CORS security middleware** (`withRequestSecurity`, see §2.4): permits only same-origin, loopback development origins, or exact origins listed in `corsAllowedOrigins`. Disallowed origins receive `403 COMMON_FORBIDDEN`.
2. **Direct loopback local management** (`isDirectLocalRequest`):
   - `localServerManagement`-guarded endpoints (settings, backups, health repairs, AI admin, subtitle key/job controls, etc.) return `403 SERVER_SETTINGS_READ_ONLY` for remote clients.
   - `localLibraryPathManagement`-guarded root path create/update/delete/reveal/rebind endpoints return `403 LIBRARY_PATHS_READ_ONLY` for remote clients.
   - Update download/install/cache-delete return `403 APP_UPDATE_REMOTE_DISABLED` for remote clients.
   - `GET /api/health` exposes request-local `canManageLibraryPaths` so clients know whether local management is available.
3. **MCP Bearer Token**: `/api/mcp` authenticates with a separately issued random Bearer Token (see §4.16).
4. **Browser plugin wishlist integration**: only `POST /api/integrations/wishlist/items` and `POST /api/integrations/wishlist/status` allow browser extension origins (`chrome-extension://`, `moz-extension://`), gated by the live `browserPluginEnabled` setting (`403 BROWSER_PLUGIN_DISABLED` when off).

### 2.4 CORS and Client Identification Headers

CORS behavior:

- Only three classes of browser `Origin` are allowed: same-origin requests, `localhost` / loopback development origins, and exact origins configured in `corsAllowedOrigins` in the main runtime JSON.
- Allowed origins receive matching `Access-Control-Allow-Origin` and `Access-Control-Allow-Credentials: true`; arbitrary origins are never echoed and wildcard `*` is never returned.
- Disallowed origins return `403 COMMON_FORBIDDEN` and cannot read API responses.
- Non-browser clients may omit `Origin`; `Host` must still match the current loopback / LAN listener policy to prevent DNS rebinding.
- Allowed methods: `GET, POST, PUT, PATCH, DELETE, OPTIONS`

Allowed request headers:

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

Derivative clients may send:

```text
X-Curated-Client: android
X-Curated-Client-Version: 0.1.0
X-Curated-OS: Android
X-Curated-OS-Version: 15
```

These headers identify the client type in `/api/connected-clients` and are not used for authentication.

### 2.5 URLs, Timestamps, and Pagination

Path parameters:

- Always URL-encode `movieId`, `sessionId`, `uploadId`, `fileId`, `id`, `name`, and `file`.
- Actor names containing spaces, slashes, Japanese, or Chinese characters must be URL-encoded.

Timestamps:

- Most backend timestamps are RFC3339 or RFC3339Nano strings.
- `dayKey` uses local calendar date `YYYY-MM-DD`.
- Homepage recommendations use UTC date `dateUtc`.

Pagination:

| Field | Meaning |
| --- | --- |
| `limit` | Page size; default varies by resource |
| `offset` | Zero-based offset |
| `total` | Total count under current filters |

Default list limits:

| Endpoint | Default `limit` | Cap |
| --- | --- | --- |
| `GET /library/movies` | 50 | Not currently capped by HTTP handler |
| `GET /library/actors` | 50 | Not currently capped by HTTP handler |
| `GET /library/actors/merge-audits` | 50 | 100 |
| `GET /insights/breakdown` | 10 | 25 |
| `GET /curated-frames` | 50 | 200 |
| `GET /tasks/recent` | 30 | Max 100 |
| `GET /playback/sessions/recent` | 20 | Not currently capped by HTTP handler |
| `GET /playback/watch-time/daily` | 91 days | 91 days |

### 2.6 Media, Blobs, and Range Requests

These endpoints do not return JSON:

| Endpoint | Content type |
| --- | --- |
| `GET /api/library/movies/{movieId}/stream` | Video file via `http.ServeContent`, supports Range / 206 |
| `GET /api/library/movies/{movieId}/asset/{kind}` | Local cover / thumbnail |
| `GET /api/library/movies/{movieId}/asset/preview/{index}` | Preview image, from local cache or remote proxy |
| `GET /api/library/actors/{name}/asset/avatar` | Actor avatar |
| `GET /api/playback/sessions/{sessionId}/hls/{file}` | HLS playlist / segment |
| `GET /api/events` | Server-Sent Events (`text/event-stream`) |
| `GET /api/curated-frames/{id}/image` | Curated frame original image |
| `GET /api/curated-frames/{id}/thumbnail` | Curated frame thumbnail |
| `POST /api/curated-frames/export` | Single image: `image/jpeg` / `image/png` / `image/webp`; multiple: `application/zip` |

Playback client recommendations:

- Call `/library/movies/{movieId}/playback` first instead of manually constructing a stream URL.
- For `mode=direct`, play `url`; resolve relative URLs against the backend origin.
- For `mode=hls`, pass the `.m3u8` `url` to an HLS player and let it fetch segments under the same session.
- On Android, Media3 / ExoPlayer is recommended; direct URLs support Range requests and HLS URLs use standard HLS playback.

### 2.7 Async Tasks

Scans, imports, metadata scrapes, and some update download workflows use `TaskDTO`.

Standard flow:

1. Call the trigger endpoint and receive `202 Accepted` with a `TaskDTO`.
2. Poll `GET /api/tasks/{taskId}` using `taskId`.
3. To inspect recently finished tasks only, call `GET /api/tasks/recent?limit=30`.

Real-time updates: Web API clients can also subscribe to `GET /api/events`, which sends `hello`, `task.updated` snapshots, and comment heartbeats. Polling endpoints remain the fallback when SSE disconnects or is unsupported.

Task states:

| State | Meaning |
| --- | --- |
| `pending` | Created, not yet started |
| `running` | In progress |
| `completed` | Completed successfully |
| `partial_failed` | Partially failed (e.g. import succeeded, follow-up scan failed) |
| `failed` | Failed |
| `cancelled` | Cancelled |

`TaskDTO.metadata` carries scenario-specific fields; import tasks include copy progress, destination path, failed files, etc.

## 3. Recommended Client Workflows

### 3.1 Connect and Probe Capabilities

1. Call `GET /api/health` to verify reachability and read version, `buildStamp`, `channel`, and request-local `canManageLibraryPaths`.
2. (Optional) Call `GET /api/server-info` to read the stable `serverId`, protocol version, and `capabilities`.
3. (Optional) `GET /api/auth/status` is retained as a legacy compatibility stub always returning `pinEnabled=false` and `unlocked=true`.

Example:

```bash
curl -i http://127.0.0.1:8080/api/health
curl -i http://127.0.0.1:8080/api/server-info
curl -i http://127.0.0.1:8080/api/auth/status
```

### 3.2 Browse Movies

1. Call `GET /library/movies?limit=50&offset=0` for a page of movies.
2. Add `q` to search, or use `actor`, `studio` or `series` to filter.
3. Call `GET /library/movies/{movieId}` for detail view.
4. Use cover, thumb, and preview URLs from the DTO directly; resolve relative URLs against the backend origin.
5. Update favorite, rating, tags, and display overrides with `PATCH /library/movies/{movieId}`.

Example:

```bash
curl "http://127.0.0.1:8080/api/library/movies?q=ABC&limit=24&offset=0"
```

### 3.3 Play Movies

1. Call `GET /library/movies/{movieId}/playback`.
2. For `mode=direct`, pass `url` to the player.
3. For `mode=hls`, pass `url` to the HLS player.
4. Periodically call `PUT /playback/progress/{movieId}` during playback (every 5–15 seconds, plus on pause/background).
5. Report watch-time deltas via `POST /playback/watch-time/daily` (`0 < watchedSec <= 300`).
6. Mark the movie as played via `POST /library/played-movies/{movieId}` once your threshold is reached.

Example:

```bash
curl http://127.0.0.1:8080/api/library/movies/MOVIE_ID/playback
```

### 3.4 Import Movies

Standard upload (smaller files):

1. Call `GET /settings` to read `defaultImportLibraryPathId`.
2. If unset, configure it via `PATCH /settings`.
3. Upload `multipart/form-data` to `POST /import/movies`.
4. Poll the returned `TaskDTO`.

Resumable chunked upload (large files):

1. Call `POST /import/movies/uploads` to create an upload session.
2. Split each file according to the returned `chunkSize`.
3. Upload each chunk with `PUT /import/movies/uploads/{uploadId}/files/{fileId}/chunks/{chunkIndex}`.
4. Call `POST /import/movies/uploads/{uploadId}/commit?async=1` when complete. Track commit via the original task ID, then follow `metadata.scanTaskId` for indexing.
5. Call `DELETE /import/movies/uploads/{uploadId}` to cancel.

### 3.5 Scan and Metadata Refresh

Library scan:

```bash
curl -X POST \
  -H "Content-Type: application/json" \
  -d "{\"paths\":[\"D:\\\\Library\"]}" \
  http://127.0.0.1:8080/api/scans
```

Single movie metadata refresh:

```bash
curl -X POST http://127.0.0.1:8080/api/library/movies/MOVIE_ID/scrape
```

Batch refresh by library paths:

```bash
curl -X POST \
  -H "Content-Type: application/json" \
  -d "{\"paths\":[\"D:\\\\Library\"]}" \
  http://127.0.0.1:8080/api/library/metadata-scrape
```

### 3.6 Curated Frames

Typical workflow:

1. Capture a frame in the player and upload image + metadata via `POST /curated-frames`.
2. List frames with `GET /curated-frames`.
3. Load thumbnails via `GET /curated-frames/{id}/thumbnail`.
4. Load full images via `GET /curated-frames/{id}/image`.
5. Edit tags via `PATCH /curated-frames/{id}/tags`.
6. Export via `POST /curated-frames/export` and save according to `Content-Type`.

## 4. Endpoint Reference

All endpoints in this chapter are guarded by the Host/CORS security middleware (§2.4); endpoints marked **local** / direct-local also require `isDirectLocalRequest` (§2.3). PIN App Lock is retired (§4.2).

### 4.1 Health, Server Info & Discovery

#### `GET /api/health`

Purpose: inspect backend process identity, version, channel, and database path.

Auth: public.

Success: `200 HealthDTO`

Fields:

| Field | Type | Description |
| --- | --- | --- |
| `canManageLibraryPaths` | boolean | Request-local flag (`no-store`) indicating direct-local path management permission |
| `name` | string | `curated-dev` or `curated` |
| `version` | string | Independent numeric Server SemVer |
| `buildStamp` | string | UTC build timestamp (`vcs.time` / git or `unknown`) |
| `channel` | string | `dev` or `release` |
| `installerVersion` | string | Installer version; often `0.0.0` in dev builds |
| `transport` | string | Currently `http` |
| `databasePath` | string | SQLite database path |

#### `GET /api/server-info`

Purpose: return persistent server identity, protocol version, and capability list (`Cache-Control: no-store`).

Success: `200 ServerInfoDTO`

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

Includes `native-playback-v1` when the runtime supports native playback resolution. Returns `503 SERVER_IDENTITY_UNAVAILABLE` if `serverId` is not initialized.

#### `GET /discovery/description.xml`

Purpose: serve UPnP / SSDP device description XML (`deviceType`: `urn:curated:device:LibraryServer:1`), with `Cache-Control: no-store`.

Success: `200 application/xml; charset=utf-8`

Returns `404` when `lanEnabled=false`, the listen address is loopback, `discoveryEnabled=false`, or `serverId` is empty.

#### `GET /api/dev/performance`

Purpose: development-only CPU performance summary.

Success: `200 DevPerformanceSummaryDTO`

```json
{
  "supported": true,
  "sampledAt": "2026-06-07T12:00:00Z",
  "systemCpuPercent": 12.5,
  "backendCpuPercent": 1.2
}
```

Returns `{ "supported": false }` when no provider is configured at runtime.

### 4.2 Auth / PIN App Lock (Retired)

PIN App Lock was retired on 2026-12-25 ahead of a redesigned privacy system.

- Removed endpoints: `POST /api/auth/setup-pin`, `POST /api/auth/unlock`, `POST /api/auth/change-pin`, `POST /api/auth/lock`, `PATCH /api/auth/settings`, `GET /api/auth/sessions`, `DELETE /api/auth/sessions/{publicId}`, `POST /api/auth/sessions/revoke-others`.
- The backend no longer enforces `withAuthLock` and never returns `423 AUTH_LOCKED`, even against legacy databases containing `pin_enabled=1`.
- Historical SQLite migrations (`0024`, `0025`, `0027`) and portable snapshot scrubbing remain intact.

#### `GET /api/auth/status`

Purpose: compatibility stub returning a fixed unlocked payload for Desktop and older clients.

Auth: public.

Success: `200 AuthStatusDTO`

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

### 4.3 Connected Clients

#### `GET /api/connected-clients`

Purpose: list clients that accessed the HTTP API during this backend process lifetime (direct-local only).

Success: `200 ConnectedClientsDTO`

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

Notes:

- Stored in memory only; cleared on backend restart.
- Retains at most the 50 most recent clients.
- Does not collect MAC addresses.

### 4.4 App Update

Used for update checks on packaged desktop builds. Android and other derivative clients can ignore these or display the server version status.

#### `GET /api/app-update/status`

Purpose: read cached update status.

Success: `200 AppUpdateStatusDTO`

#### `POST /api/app-update/check`

Purpose: force a fresh check against GitHub Releases.

Success: `200 AppUpdateStatusDTO`

#### `POST /api/app-update/download`

Purpose: download and SHA-256 verify the latest Windows installer (direct-local only).

Success: `200 AppUpdateStatusDTO`

Errors:

- `409 APP_UPDATE_DOWNLOAD_FAILED`

#### `POST /api/app-update/install`

Purpose: launch the downloaded and verified installer (direct-local only).

Body:

```json
{
  "mode": "interactive"
}
```

Allowed `mode` values: `interactive`, `silent`, `verysilent`.

Success: `200 AppUpdateStatusDTO`

Errors:

- `400 COMMON_BAD_REQUEST`: invalid request body.
- `409 APP_UPDATE_INSTALL_FAILED`

#### `DELETE /api/app-update/downloaded-installer`

Purpose: remove the downloaded installer file and reset artifact status (direct-local only).

Success: `200 AppUpdateStatusDTO`

Key `AppUpdateStatusDTO` fields:

| Field | Description |
| --- | --- |
| `supported` | Whether updates are supported in the current runtime |
| `status` | `unsupported`, `up-to-date`, `update-available`, `error` |
| `installedVersion` / `latestVersion` | Local and remote versions |
| `hasUpdate` | Whether a newer version exists |
| `installerDownloadUrl` / `installerSha256` | Download URL and SHA-256 digest |
| `artifactStatus` | `downloading`, `downloaded`, `verified`, `failed`, `installing`, `install-launched` |
| `downloadProgress` | Download progress percentage |
| `installReady` | Whether the installer is ready to launch |
| `releaseNotesSnippet` | GitHub Release text excerpt |

### 4.5 Homepage Recommendations

#### `GET /api/homepage/recommendations`

Purpose: fetch the persisted UTC-day homepage recommendation snapshot.

Success: `200 HomepageDailyRecommendationsDTO`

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

Notes:

- Generated and persisted per UTC calendar day.
- Repeated requests on the same day reuse the snapshot unless the generation version changes or a refresh is triggered.
- `recommendationMovieIds` is retained as a compatible ordered ID list; `recommendations` matches it item-for-item with truthful reason codes and any active down-ranking feedback.
- Each item carries at least one `reasons` entry. Current codes: `high_user_rating`, `favorite`, `recently_added`, `well_rated`, `rediscovery`, `catalog_discovery` (Mock mode may also emit `shared_actor`, `shared_studio`, `shared_tag` with `entityType`/`entityValue`). Clients should localize codes rather than invent reasons.
- `feedbackEffects` records only `less` down-ranking that still preserves exploration eligibility; movie-level `not_interested` and active `snooze` exclude candidates outright.

#### `POST /api/homepage/recommendations/refresh`

Purpose: force-regenerate the current UTC-day recommendation snapshot.

Optional body:

```json
{
  "preserveHeroMovieIds": ["movie-a", "movie-b"],
  "excludeRecommendationMovieIds": ["movie-c", "movie-d"]
}
```

Success: `200 HomepageDailyRecommendationsDTO`

Refreshing only regenerates the snapshot and never creates implicit feedback.

#### `GET /api/homepage/recommendations/feedback`

Purpose: list active explicit recommendation feedback, ordered newest first. Expired `snooze` entries are omitted.

Success: `200 RecommendationFeedbackListDTO`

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

Purpose: create explicit feedback. Duplicate `action + targetType + normalized target` submissions are idempotent and return the existing record; up to 500 active entries are retained.

Allowed combinations:

| `action` | `targetType` | Extra fields | Semantics |
| --- | --- | --- | --- |
| `not_interested` | `movie` | none | Permanently excluded until feedback is removed |
| `snooze` | `movie` | `durationDays` 1–365 | Excluded until expiry |
| `less` | `actor` / `studio` / `tag` | none | Down-ranked with at least a 0.1 exploration floor |

Every request must include `sourceMovieId`; the movie must be active and the actor/studio/tag must actually belong to it. Arbitrary strings, trashed movies, and invalid combinations are rejected.

```json
{
  "action": "snooze",
  "targetType": "movie",
  "targetValue": "movie-c",
  "sourceMovieId": "movie-c",
  "durationDays": 7
}
```

Success: `201 RecommendationFeedbackDTO`

Error codes: `RECOMMENDATION_FEEDBACK_INVALID`, `RECOMMENDATION_FEEDBACK_TARGET_NOT_FOUND`, `RECOMMENDATION_FEEDBACK_LIMIT_REACHED`.

#### `DELETE /api/homepage/recommendations/feedback/{feedbackId}`

Purpose: remove one feedback record. Returns `204`; missing ID returns `404 RECOMMENDATION_FEEDBACK_TARGET_NOT_FOUND`. Deleting feedback only affects recommendation generation and never deletes movies, actors, tags, ratings, or watch history.

### 4.6 Movies

#### `GET /api/library/movies`

Purpose: list movies with pagination and filters.

Query parameters:

| Param | Type | Description |
| --- | --- | --- |
| `mode` | string | Omit for all active movies. `fc2` returns FC2 only. `library`, `favorites`, `recent`, and `tags` return ordinary active movies, ordinary favorites, ordinary movies added in the last 30 days, and ordinary movie tag views respectively. `trash` returns recycled movies of both categories. Any other value returns `400 COMMON_BAD_REQUEST`. |
| `movieIds` | string | Optional. URL-encoded JSON string array such as `["movie-1","movie-2"]` (1–50 items). Exact ID match intersected with other filters, preserving list ordering and pagination. Unknown IDs yield no match; invalid format or count returns `400`. |
| `q` | string | Case-insensitive substring search across title, code, studio, and summary |
| `tag` | string | Exact match against metadata (INFO/NFO) or user tags; comma-separated or repeated `tag` params require ALL to match (AND) |
| `actor` | string | Exact match against actor names (including aliases); comma-separated or repeated `actor` params require ALL to match (AND) |
| `studio` | string | Exact match against effective studio name; comma-separated or repeated `studio` params match ANY (OR) |
| `series` | string | Exact code series, case-insensitive. `SONE-001` matches `SONE`. Use comma-separated values or repeated `series` parameters to match any selected series. |
| `playState` | string | `all` / `unwatched` / `in-progress` / `completed`; progress >= 95% counts as completed |
| `userRating` | number | Minimum **local user rating** `0..5` (does not fall back to scraped rating). Ignored if `unrated` is also set |
| `unrated` | boolean | `1` / `true` / `yes` returns only movies without a local user rating |
| `resolution` | string | Exact resolution; `4k` also matches `4K` / `2160p` / `UHD` / `3840x2160` |
| `addedAfter` | string | RFC3339 or `YYYY-MM-DD` lower bound for `addedAt` |
| `year` | string | Exact release year `YYYY` (1800–3000), or `unknown` for missing effective year |
| `runtime` | string | `short` (&lt;90 min) / `standard` (90–150) / `long` (&gt;150); unknown runtimes do not match |
| `catalog` | string | `unscraped` (no actors and no metadata tags) or `no-cover` (no cover and no thumb) |
| `ltxOnly` | boolean | `1` filters to movies with at least one active LTX file (applied before counting and pagination) |
| `topicId` | string | Filter by user topic membership |
| `limit` | number | Default 50 |
| `offset` | number | Default 0 |

Success: `200 MoviesPageDTO`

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
      "hasLtx": false,
      "fileCount": 1,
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

Notes:

- Normal queries exclude the recycle bin; `mode=trash` returns only recycled movies.
- Active library ordering is `added_at DESC, created_at DESC, id ASC`. Trash ordering is `trashed_at DESC, id ASC`.
- `orderRevision` is the library-wide pagination ordering revision; it increments on inserts, deletes, trash/restore, ID changes, or sort-time changes. Fields like rating, favorite, and title can change within the same revision. Clients should reload if `orderRevision` changes across pages. Older servers may omit it.
- Newly indexed movies store `addedAt` as an RFC3339 UTC timestamp; upgrades backfill date-only historical values from `created_at`.
- `rating` is the effective rating (local user rating preferred, else metadata rating).
- `userRating` is emitted only when a local user rating exists so features like Saved Views can distinguish user signal from scraped score.
- `tags` are metadata / NFO tags; `userTags` are local user tags.
- `coverUrl`, `thumbUrl`, and `previewImages` may be relative API URLs.

#### `POST /api/library/movies/summaries`

Purpose: batch-fetch lightweight browsing card fields (`MovieCardDTO`) for recommendation rails, view previews, and similar surfaces.

Body (max 16 KiB, trailing JSON rejected):

```json
{
  "movieIds": ["movie-1", "movie-2"]
}
```

`movieIds` must contain 1–50 IDs; otherwise returns `400 COMMON_BAD_REQUEST`.

Success: `200 MovieCardsDTO` (`Cache-Control: private, no-store`, `Server-Timing`)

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

Purpose: fetch full movie details.

Success: `200 MovieDetailDTO`

Additional fields on top of `MovieListItemDTO`:

| Field | Description |
| --- | --- |
| `summary` | Synopsis |
| `previewImages` | Array of preview image URLs |
| `previewVideoUrl` | Preview video URL |
| `metadataRating` | Scraped / site score |
| `userRating` | Local user rating; omitted or `null` when unset |
| `actorAvatarUrls` | Map of canonical actor name to avatar URL |
| `metadataProvider` | Scraper provider that produced the current metadata; omitted when unscraped |

Errors:

- `404 COMMON_NOT_FOUND`

#### `PATCH /api/library/movies/{movieId}`

Purpose: update local user state and display-field overrides.

Body (all fields optional, at least one required):

```json
{
  "isFavorite": true,
  "rating": 4.25,
  "userTags": ["tag-a", "tag-b"],
  "metadataTags": ["nfo-a"],
  "userTitle": "Custom Title",
  "userStudio": "Custom Studio",
  "userSummary": "Custom summary",
  "userReleaseDate": "2026-01-01",
  "userRuntimeMinutes": 118
}
```

Clearing overrides:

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

Constraints:

- `rating` range is `0..5`; `null` clears the user rating.
- `userTags` and `metadataTags` replace the entire list when present; an empty array clears it.
- At most 64 user tags, each up to 64 Unicode characters; trimmed and deduplicated server-side.
- `userReleaseDate` must be `YYYY-MM-DD`.
- `userRuntimeMinutes` must be an integer in `0..99999`.
- `userSummary` max length is ~120,000 characters.
- Trashed movies cannot be patched (`409 COMMON_CONFLICT`).

Success: `200 MovieDetailDTO`

#### `DELETE /api/library/movies/{movieId}`

Purpose: move the movie to the recycle bin.

Success: `204 No Content`

Errors:

- `404 COMMON_NOT_FOUND`

#### `DELETE /api/library/movies/{movieId}?permanent=true`

Purpose: permanently delete the database record and associated files on disk.

Precondition: movie must already be in the recycle bin.

Success: `204 No Content`

Errors:

- `400 COMMON_BAD_REQUEST`: movie is not in the recycle bin.
- `404 COMMON_NOT_FOUND`

#### `POST /api/library/movies/{movieId}/restore`

Purpose: restore a movie from the recycle bin.

Success: `204 No Content`

Errors:

- `400 COMMON_BAD_REQUEST`: movie is not in the recycle bin.
- `404 COMMON_NOT_FOUND`

#### `POST /api/library/movies/{movieId}/reveal`

Purpose: reveal the movie file in the OS file manager on the Server machine.

Success: `204 No Content`

Note: this is a desktop/local operation. Remote or Android clients trigger the file manager on the Server machine only.

#### `GET /api/library/movies/{movieId}/comment`

Purpose: read the user note for a movie.

Success: `200 MovieCommentDTO`

```json
{
  "body": "Personal note text",
  "updatedAt": "2026-06-07T12:00:00Z"
}
```

When no note exists:

```json
{
  "body": "",
  "updatedAt": ""
}
```

#### `PUT /api/library/movies/{movieId}/comment`

Purpose: create or replace the user note for a movie.

Body:

```json
{
  "body": "Personal note text"
}
```

Constraints:

- Trimmed server-side.
- Max 10,000 Unicode characters.
- Trashed movies cannot accept notes (`409 COMMON_CONFLICT`).

Success: `200 MovieCommentDTO`

#### `GET /api/library/movies/{movieId}/stream`

Purpose: stream the primary (or selected `fileId`) video file directly.

Success: `200 OK` or `206 Partial Content`

Notes:

- Supports `GET` and `HEAD`.
- Supports HTTP Range via `http.ServeContent`.
- Sends a strong `ETag` derived from `size+mtime`, supporting `If-None-Match` / `If-Range`.
- Clients should normally call `/playback` first rather than building this URL directly.

#### `GET /api/library/movies/{movieId}/asset/{kind}`

Purpose: fetch movie cover or thumbnail image.

Path:

| Param | Allowed values |
| --- | --- |
| `kind` | `cover`, `thumb` |

Success: image bytes.

Notes:

- Supports `GET` and `HEAD`.
- `Cache-Control: private, max-age=604800, immutable`

#### `GET /api/library/movies/{movieId}/asset/preview/{index}`

Purpose: fetch the `index`-th preview image.

Path:

| Param | Description |
| --- | --- |
| `index` | 1-based index |

Success: image bytes.

Notes:

- Serves from local cache when available.
- Otherwise may proxy from the remote preview image source.
- Proxied responses use `Cache-Control: private, no-cache`.

#### `POST /api/library/movies/{movieId}/scrape`

Purpose: trigger a metadata refresh task for one movie.

Success: `202 TaskDTO`

Errors:

- `400 COMMON_BAD_REQUEST`: movie has no catalog code or video path.
- `404 COMMON_NOT_FOUND`
- `409 COMMON_CONFLICT`: movie is in the recycle bin.

#### `POST /api/library/metadata-scrape`

Purpose: batch-refresh metadata for all movies under the given configured library paths.

Body:

```json
{
  "paths": ["D:\\Library"]
}
```

Success: `202 MetadataRefreshQueuedDTO`

```json
{
  "queued": 10,
  "skipped": 2,
  "invalidPaths": []
}
```

Constraints:

- `paths` must contain at least one path.
- Paths should match configured library roots.

#### FC2 and movie file selection

2026-10-04 extension, locally verified source:

- `GET /api/library/movies?mode=fc2` returns FC2 only. Explicit ordinary browse modes exclude FC2; trash includes both. Omitted mode retains a shared full-library query. Category filtering precedes pagination and total counting. Saved View filters accept `mode: "fc2"` and `favoriteOnly: true`.
- Movie list items add optional `fileCount`; `GET /api/library/movies/{id}` adds ordered `files: [{ id, partIndex, fileName, location }]`. File IDs are stable, scoped to their movie. Same normalized catalog code appends files; a rescan of the same path is idempotent.
- `partIndex` recognizes explicit numeric part markers, numeric suffixes such as `FC2-PPV-4942041-2.mp4`, and a single A-Z letter attached to a standard catalog code (`STAR-684B-C.mp4` is `STAR-684`, part 2). Separated `-C` / `-UC` version markers do not denote parts; unnumbered files use 0. Import checks compare the resolved indexes, so A and CD1 both identify part 1.
- Pass optional **query `fileId`** to `GET .../{id}/playback`, `GET .../{id}/stream`, `POST .../{id}/playback-session`, `POST .../{id}/native-play`, `POST .../{id}/frame`, `POST .../{id}/clips` and `PUT /api/playback/progress/{movieId}`. For the progress PUT, a JSON `fileId` selects the same part when the query omits it; if both are present the query wins. Omitted fileId preserves old clients by choosing last-played or first file. Unknown/foreign files are rejected before media access. Playback descriptors and history progress items include the actual `fileId`.
- `POST /api/curated-frames` metadata and frame list responses accept/include `fileId`. Omitted capture fileId binds the first file for legacy clients. Clips attached through `curatedFrameId` must use the same movie/file as the frame. New captures and playback links should always carry `fileId`. JPG/PNG/WebP exports also embed optional `fileId` in their metadata.
- Import code checks add optional `fileStatus: "same-code" | "new-part" | "part-exists"`; this is catalog/part-index evidence, separate from physical destination collision checks.

Migration `0064_movie_files.sql` binds old paths/progress/captures to their actual original file. Older index paths already overwritten need rescanning; no new configuration or endpoint is required. File-specific progress is retained while list history has one last-played row per movie.

#### LTX movie versions (REQ-0089)

- Movie list, detail and summary cards expose `hasLtx`. Detail and recycled files expose `ltxAuto` and `ltxManual`. Either source qualifies. Recycled files retain their flags but do not count. Vanished files keep their version.
- `GET /api/library/movies?ltxOnly=1` filters before counting and pagination. The optional saved-view field `ltxOnly` is boolean. Both respect the existing category and other filters.
- `PUT /api/library/movies/{movieId}/files/{fileId}/ltx` accepts `{"manual":true}` or `{"manual":false}` and returns `{ movieId, fileId, ltxAuto, ltxManual, hasLtx }`. The write is idempotent. Invalid input returns 400, missing or mismatched ownership returns 404 and a recycled movie or file returns 409. Clearing manual selection preserves automatic detection.
- `POST /api/import/movies/code-check` returns `ltxAuto` and an optional `suggestedPath` per row in input order. The relative destination is only a suggestion. After user confirmation the client uses it consistently for the upload and resume manifest. Publishing never replaces an occupied path.

#### Individual movie file trash (REQ-0090)

- `GET /api/library/trashed-movie-files?offset=0` returns `{ items, hasMore }` in pages of 50. Each item includes file details, `movieId`, `code`, `trashedAt`, `movieTrashed` and `purgePending`.
- `DELETE /api/library/movies/{movieId}/files/{fileId}` recycles one file. The last active file must be handled through the movie menu. A recycled path stays on disk and is excluded from active lists, counts, scans and playback.
- `POST /api/library/movies/{movieId}/files/{fileId}/restore?trashedAt={stamp}` restores a file. `DELETE /api/library/movies/{movieId}/files/{fileId}?permanent=true&trashedAt={stamp}` permanently deletes it. Send the exact URL-encoded timestamp from the listing. Require separate confirmation for permanent deletion. Retry a pending purge with the same identity and timestamp.
- Writes return 204. A 409 with `MOVIE_FILE_LAST`, `MOVIE_FILE_BUSY`, `MOVIE_FILE_CHANGED` or `MOVIE_FILE_CONFLICT` indicates a protected last file, active playback, unavailable or replaced media, or stale state. Refresh after a conflict. Restore a trashed parent before managing its individually recycled files.

#### User cover from curated frames

2026-12-01. One optional user cover per movie, stored apart from scraped `media_assets`. The HTTP API is not limited to FC2; the current detail entry is.

- `POST /api/library/movies/{movieId}/user-cover/preview` bakes 2–8 curated frames. Body: `{ canvasWidth, canvasHeight, items: [{ frameId, x, y, width, height, z }] }`. Canvas edges are 64–4096. Items stay inside the canvas. Response: `{ previewToken, width, height, imagePath }`. The preview lives in process memory for 15 minutes.
- `GET /api/library/movies/{movieId}/user-cover/preview/{token}` returns that JPEG with `Cache-Control: private, no-store`. A missing or expired token is `409 USER_COVER_PREVIEW_EXPIRED`.
- `POST /api/library/movies/{movieId}/user-cover` saves the cover. Single frame: `{ sourceKind: "single_frame", frameId, crop }`. Composition: `{ sourceKind: "composition", previewToken, crop }`. `crop` is `{ x, y, width, height }` normalized to the full image and must be 2:3. The response is the updated `MovieDetailDTO`.
- `DELETE /api/library/movies/{movieId}/user-cover` removes the user cover and returns the detail with scraped poster URLs. Missing cover is `404 COMMON_NOT_FOUND`.
- Frames must already belong to the movie. Any of the movie's files may supply them. A frame from another movie is `404 USER_COVER_FRAME_NOT_FOUND`. A bad crop or layout is `400 USER_COVER_INVALID`.
- While a user cover exists, `GET .../asset/cover` serves the full frame or baked composition, and `GET .../asset/thumb` serves the 2:3 JPEG. List and detail poster URLs, including derived width variants, use those bytes. Scraped cover and thumb files stay in `media_assets`. Metadata refresh may replace those scraped files and must not change the user cover. `userCover` on the detail DTO is `{ sourceKind, updatedAt }` when active.
- Migration `0072_movie_user_covers.sql`. No new library-config key. Preview images cannot be selected as sources.

#### Metadata field protection & scrape history (2026-12-21)

PIN App Lock has been retired (see §4.2). Mutating endpoints marked **local** require direct loopback access (`isDirectLocalRequest`).

| Method / path | Contract |
| --- | --- |
| `POST /api/library/movies/{movieId}/field-protection` | **local**. Protect (`confirm`), unlock (`unlock`), or protectively clear (`clear`) one of the 9 tracked scraped fields (`title`, `studio`, `summary`, `release_date`, `runtime_minutes`, `director`, `rating`, `metadata_tags`, `actors`). Returns refreshed `MovieDetailDTO` with `fieldProvenance`. |
| `GET /api/metadata/scrape-batches?limit=&offset=` | Lists recorded metadata scrape batches with applied/skipped/reverted counters. |
| `GET /api/metadata/scrape-batches/{batchId}` | Returns one batch header and its field-level diffs and protected skip reasons. |
| `POST /api/metadata/scrape-batches/{batchId}/revert` | **local**. Revision-checked, idempotent undo for selected `changeIds` (or all applied changes when omitted). Skips fields modified after the scrape. |

### 4.7 Played Movies

#### `GET /api/library/played-movies`

Purpose: list played movie IDs.

Success: `200 PlayedMoviesListDTO`

```json
{
  "movieIds": ["movie-1", "movie-2"]
}
```

#### `POST /api/library/played-movies/{movieId}`

Purpose: mark a movie as played.

Success: `204 No Content`

Errors:

- `404 COMMON_NOT_FOUND`

### 4.8 Actors

#### `GET /api/library/actors`

Purpose: list actors with pagination.

Query parameters:

| Param | Type | Description |
| --- | --- | --- |
| `q` | string | Case-insensitive substring match against canonical name, historical alias, or actor user tags |
| `actorTag` | string | Exact match against actor user tags |
| `sort` | string | `name` (default) or `movieCount` descending |
| `limit` | number | Default 50 |
| `offset` | number | Default 0 |

Success: `200 ActorsListDTO`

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

Notes: lists only canonical actors appearing in at least one active movie; alias searches return the canonical row.

#### `GET /api/library/actors/profile?name={name}`

Purpose: fetch an actor profile.

Query:

| Param | Required | Description |
| --- | --- | --- |
| `name` | yes | Canonical actor name or merged alias |

Success: `200 ActorProfileDTO`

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

Alias requests resolve to the canonical profile; `name` is always the canonical display name. Legacy actor URLs, `actor=` filters, avatars, tags, external links, and scrapes use the same resolution rules.

#### `GET /api/library/actors/{name}/asset/avatar`

Purpose: fetch the locally cached actor avatar.

Success: image bytes.

Notes:

- Supports `GET` and `HEAD`.
- `Cache-Control: private, max-age=604800, immutable`

#### `POST /api/library/actors/scrape?name={name}`

Purpose: trigger an actor profile scrape task.

Success: `202 TaskDTO`

Errors:

- `400 COMMON_BAD_REQUEST`: missing `name`.
- `404 COMMON_NOT_FOUND`

#### Actor tags and photo model links

- `GET /api/library/actors/tags` returns an array of `{name, count}` for actors with active movies. Repeat `actorTag` on `GET /api/library/actors` to require every selected tag before pagination.
- `GET /api/library/actors/curation` accepts either the canonical actor `name` for personal tags or `photoId` and exact `model` credit for one link. Returns `{current, head, changes}` with up to 50 newest changes. Pass the last change ID as `cursor` for older entries. Each change includes `id`, `source`, `createdAt`, `before` and `after`. Values hold `tags` or `actorId` and `actorName`. Empty values are `{}`.
- `PATCH /api/library/actors/curation` accepts the same subject in the JSON body, the last read `head` (initially 0), and one action. Send `tags` as a replacement array, `actorId` as a string (empty to unlink), or `restoreId` with `side` set to `before` or `after`. Success returns `200 {}`. A stale head returns `409 COMMON_CONFLICT`. Restores affect only this subject and record a new change. Merged-away actor IDs cannot be restored.
- `POST /api/library/photos/link-models?after=…` requires a direct Server-local request. Omit `after` initially. Returns `{checked, linked, next}` for up to 100 active photo books with credits per transaction. Repeat with `after=next` until `next` is empty. Existing links and deliberate unlinks are preserved.
- `GET /api/library/photos?actorId=…` lists linked books once each, with normal pagination. Photo features require the photo library to be enabled. AI and MCP metadata writes link unique normalized full names or aliases, preserving original credits. Photo detail `modelActorMatches` reflects saved links. Comics are excluded.

#### `PATCH /api/library/actors/tags?name={name}`

Purpose: replace an actor's user tags.

Body:

```json
{
  "userTags": ["tag-a", "tag-b"]
}
```

Success: `200 ActorListItemDTO`

Constraints: same user-tag rules (max 64 tags, each up to 64 chars, trimmed and deduplicated).

#### `PATCH /api/library/actors/external-links?name={name}`

Purpose: replace an actor's external links.

Body:

```json
{
  "externalLinks": ["https://example.com/profile"]
}
```

Success: `200 ActorProfileDTO`

Constraints:

- Max 16 links.
- Each link up to 2,048 characters.
- Must be a valid `http` or `https` URL.
- Trimmed and deduplicated server-side.

#### `POST /api/library/actors/merge-preview`

Purpose: read-only preview for merging an existing canonical source actor into an existing target actor. The target may be a canonical name or existing alias; an already-merged alias cannot be used as a source.

Body:

```json
{
  "sourceName": "Old Actor Name",
  "targetName": "Canonical Actor Name"
}
```

Success: `200 ActorMergePreviewDTO`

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

The preview is completely read-only. `previewToken` is an opaque SHA-256 token covering the complete relevant preview state (source/target internal profile state, movie IDs, user tags, external links, aliases, actor recommendation feedback, and affected curated-frame actor JSON); clients must not construct or parse it. Conditions such as >16 merged external links or alias/name collisions return `canApply: false` with `blockingReasons` without writing any data.

#### `POST /api/library/actors/merge`

Purpose: explicitly confirm and transactionally apply a previously previewed actor merge.

Body:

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

Constraints and behavior:

- `confirm` must be `true` and the latest `previewToken` must be supplied.
- Inside a single SQLite transaction, apply recomputes the full preview; any change to relevant state rejects with a stale-preview error.
- `profileDecisions` accepts only fields listed in the preview with values `"source"` or `"target"`; all `requiredDecisions` conflicts must be explicitly selected.
- `avatarRemoteUrl` / `avatarLocalPath` and `provider` / `providerActorId` are indivisible pairs. Both fields in a pair must choose the same side or `ACTOR_MERGE_CONFLICT` aborts with zero writes. By default the target pair is kept and source fills only when the target pair is entirely empty. If both pairs hold data and differ (even with one sub-field blank), the whole pair is flagged as conflicting and both keys must be submitted. Avatar scrape state follows the chosen avatar pair.
- `movie_actors`, actor user tags, external links, profile fields, local avatar state, aliases, recommendation feedback, and curated-frame actor JSON are migrated and deduplicated before deleting the source actor.
- Any failure rolls back the entire transaction; success writes an immutable merge audit row.
- A canonical target may later be merged again into another canonical actor; historical audits snapshot numeric IDs, names, and summaries without pinning live actor rows.

Success: `200 ActorMergeAuditDTO`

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

Purpose: list immutable actor merge audit records with pagination.

Query:

| Param | Description |
| --- | --- |
| `limit` | Default 50, max 100 |
| `offset` | Default 0; negative clamped to 0 |

Success: `200 ActorMergeAuditListDTO` (`{ items, total, limit, offset }`).

Actor merge error codes:

| HTTP | Code | Meaning |
| --- | --- | --- |
| `400` | `ACTOR_MERGE_INVALID` | Invalid body, confirmation flag, field, or profile decision |
| `404` | `ACTOR_MERGE_NOT_FOUND` | Source or target actor not found |
| `409` | `ACTOR_MERGE_SELF` | Source and target resolve to the same actor |
| `409` | `ACTOR_MERGE_SOURCE_IS_ALIAS` | An already-merged alias was passed as source |
| `409` | `ACTOR_MERGE_CONFLICT` | Alias/name or profile-decision conflict |
| `409` | `ACTOR_MERGE_STALE_PREVIEW` | Relevant state changed after preview |
| `409` | `ACTOR_MERGE_LINK_LIMIT` | Merged external links exceed 16 |

### 4.9 Playback

#### `GET /api/library/movies/{movieId}/playback`

Purpose: fetch a playback descriptor. Clients should use this as the entry point for playback.

Optional query: `startPositionSec=1200` — finite nonnegative seconds (decimals allowed), overriding the database resume point before the first HLS start. When omitted, saved progress is used; starting at >=95% of duration resets to `0` per existing replay rules. Invalid values return `400 COMMON_BAD_REQUEST`. Each HLS request creates an independent session that the caller must `DELETE` on leave or stream switch; cancelled requests stop during queueing and preparation.

Optional query: `clientVideoCodecs=h264,hevc` — comma-separated browser-decodable MP4-family video codecs (`h264` / `hevc` / `av1`; aliases `avc1`, `hvc1`/`hev1` normalized). When provided, mp4/mov direct play is restricted to this set (unknown codecs fall back to HLS). When omitted, the static allowlist applies. WebM/Ogg are unaffected.

Success: `200 PlaybackDescriptorDTO`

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

Fields:

| Field | Description |
| --- | --- |
| `mode` | `direct`, `hls`, `native` |
| `sessionId` | HLS / streaming session ID |
| `sessionKind` | Session kind diagnostic field |
| `url` | Playback URL (may be relative) |
| `mimeType` | Media MIME type |
| `transcodeProfile` | Active transcode profile |
| `startPositionSec` | Actual start of the session media timeline (keyframe-aligned for remux; clients should refine locally using `resumePositionSec`) |
| `resumePositionSec` | Effective resume position (explicit start or saved progress) |
| `canDirectPlay` | Whether direct play is supported |
| `reasonCode` / `reasonMessage` | Mode selection diagnostics. Common codes: `browser_direct_play_supported`, `browser_container_unsupported`, `browser_codec_unsupported`, `force_stream_push`, `source_timestamps_unstable` (ffprobe `r_frame_rate` vs `avg_frame_rate` differs by >~2%, average frame rate is `0/0` or `N/A`, or leading packet PTS is negative; switches to HLS when stream push is enabled, preferring remux for h264) |
| `audioTracks` / `subtitleTracks` | Audio / subtitle track metadata |

#### `POST /api/library/movies/{movieId}/playback-session`

Purpose: explicitly create a playback session (e.g. HLS streaming).

Body:

```json
{
  "mode": "hls",
  "startPositionSec": 120.5
}
```

`mode` defaults to `direct` when omitted. Explicit `direct` always returns the raw `/stream` descriptor and never forces HLS even when `forceStreamPush` is enabled; `canDirectPlay` still reflects source capability so clients can decide whether local codec support suffices.

HLS sessions no longer evict other sessions for the same movie ID; callers release their own previous `sessionId` once a new stream is playable, allowing concurrent playback of the same movie across clients. By default the manager prepares at most 2 sessions concurrently and retains at most 8 sessions, sharing a 24-second deadline across queueing and profile attempts. Retained old sessions count toward capacity; when full, new requests wait for release or time out rather than evicting other clients.

HLS uses an event playlist with fMP4 segments. Transcode sessions wait for roughly 4 media segments (~8s) or up to 12s before returning the descriptor; remux returns after the first segment. Segments are written to temporary files and renamed atomically so incomplete `.tmp` files are never served.

Success: `201 PlaybackDescriptorDTO`

Errors:

- `400 COMMON_BAD_REQUEST`: requested mode or runtime prerequisites not met.
- `404 COMMON_NOT_FOUND`

#### `POST /api/library/movies/{movieId}/native-play`

Purpose: legacy hook to launch an external native player on the Server machine.

Optional body:

```json
{
  "startPositionSec": 120.5
}
```

Success: `200 NativePlaybackLaunchDTO`

Note: calling from a remote/Android client launches the player on the Server machine, not on the mobile device.

#### `GET /api/playback/sessions/recent`

Purpose: list active and recently archived playback sessions.

Query:

| Param | Description |
| --- | --- |
| `limit` | Default 20 |

Success: `200 PlaybackSessionListDTO`

#### `GET /api/playback/sessions/{sessionId}`

Purpose: read status for a single playback session.

Success: `200 PlaybackSessionStatusDTO`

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

`encoderSpeed` and `writtenDurationSec` come from FFmpeg `-progress` (duration written along the session's relative timeline). `lastSeekKind` is `start` (beginning) or `swap` (new mid-stream session); in-window seeks are recorded locally as `reuse`.

#### `GET /api/playback/sessions/{sessionId}/hls/{file}`

Purpose: serve an HLS playlist or segment.

Content types:

- `.m3u8`: `application/vnd.apple.mpegurl`
- `.m4s` / `.mp4`: `video/mp4` (current fMP4 HLS sessions)
- `.ts`: `video/mp2t` (legacy compatibility)
- Other: inferred by `http.ServeFile`

Notes:

- Supports `GET` and `HEAD`.
- Sends `Cache-Control: no-store, no-cache, must-revalidate`.

#### `DELETE /api/playback/sessions/{sessionId}`

Purpose: stop and remove a playback session.

Success: `204 No Content`

#### `GET /api/playback/progress`

Purpose: list all saved playback progress entries.

Success: `200 PlaybackProgressListDTO`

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

Purpose: save playback resume progress for a movie (or specific file).

Body:

```json
{
  "fileId": "file-2",
  "positionSec": 120.5,
  "durationSec": 7200
}
```

`fileId` is optional. When both query `fileId` and body `fileId` are present, query wins. When only body provides it, that part is updated. When both are omitted, the last-played part (or first part) is updated. A `fileId` not belonging to the movie returns `404`.

Success: `204 No Content`

Errors:

- `404 COMMON_NOT_FOUND`

#### `DELETE /api/playback/progress/{movieId}`

Purpose: clear saved playback progress for a movie.

Success: `204 No Content`

#### `GET /api/playback/watch-time/daily`

Purpose: read daily watch-time aggregates.

Query:

| Param | Description |
| --- | --- |
| `days` | Default 91, max 91 |

Success: `200 PlaybackWatchTimeDailyListDTO`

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

Purpose: add one bounded watch-time delta.

Body:

```json
{
  "movieId": "movie-1",
  "dayKey": "2026-06-07",
  "watchedSec": 30
}
```

Constraints:

- `dayKey` must be a valid `YYYY-MM-DD`.
- `watchedSec` must satisfy `0 < watchedSec <= 300`.
- Values for the same day and movie are accumulated.

Success: `204 No Content`

### 4.10 Settings

#### `GET /api/settings`

Purpose: read current settings.

Success: `200 SettingsDTO`

Key fields:

| Field | Description |
| --- | --- |
| `libraryPaths` | Configured movie library roots |
| `defaultImportLibraryPathId` | Default movie import target root ID |
| `backupDirectory` | Last absolute directory used for a successful backup creation; empty when unset |
| `player` | Player settings. `hardwareEncoder` accepts `auto`, `qsv`, `vaapi` (Linux Intel), `nvenc`, `amf`, `videotoolbox`, `software`. Hardware preferences fall back on failure. |
| `player.encoderStatus` | Optional read-only probe cache (not patchable). `platform` is the Server OS; `state` is `disabled`, `checking`, `no_device` (no accessible Intel node on Linux), `unavailable`, or `ready`. `available` lists encoders that passed test encoding (e.g. `["qsv","vaapi"]`). Check `transcodeProfile` on the playback descriptor for the active session encoder. |
| `organizeLibrary` | Whether to organize files after scanning |
| `autoLibraryWatch` | Whether fsnotify directory watching triggers debounced scans |
| `autoActorProfileScrape` | Whether missing actor avatars are automatically scraped after movie scrapes and by bounded background sweeps (existing profile fields preserved; default `false`) |
| `autoDownloadUpdates` | Whether startup update checks automatically download and verify installers |
| `launchAtLogin` | Whether desktop autostart at login is enabled |
| `launchAtLoginSupported` | Whether login autostart is supported on the current runtime |
| `lanEnabled` | Whether LAN HTTP binding is enabled (requires full restart to rebind) |
| `lanListening` | Whether the current process is already bound to a non-loopback address |
| `lanAccessUrls` | Private IPv4 `http://host:port` candidate URLs for the current listen port |
| `curatedFrameExportFormat` | `jpg`, `webp`, `png` |
| `metadataMovieProvider` | Primary movie metadata provider |
| `metadataMovieProviders` | Available provider list |
| `metadataMovieProviderChain` | Ordered custom provider chain |
| `metadataMovieScrapeMode` | `auto`, `specified`, `chain` |
| `metadataMovieStrategy` | `auto-global`, `auto-cn-friendly`, `custom-chain`, `specified` |
| `proxy` | Outbound HTTP proxy settings |
| `backendLog` | Backend logging settings |

#### `PATCH /api/settings`

Purpose: partially update settings (direct-local only).

Example body:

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

Success: `200 SettingsDTO`

Constraints:

- At least one supported field must be sent, otherwise `400 COMMON_BAD_REQUEST`.
- `curatedFrameExportFormat` must be `jpg`, `webp`, or `png`.
- Non-empty `defaultImportLibraryPathId` must exist.
- Non-empty `backupDirectory` must be an absolute path on the Server machine; empty string clears it.
- Rebinding `lanEnabled` requires a full quit and restart; PIN is not required to enable LAN access.
- `metadataMovieProvider` and entries in `metadataMovieProviderChain` must exist in `metadataMovieProviders`.
- `metadataMovieScrapeMode` must be `auto`, `specified`, or `chain`.
- `metadataMovieStrategy` must be `auto-global`, `auto-cn-friendly`, `custom-chain`, or `specified`.
- When `proxy.enabled=true`, `proxy.url` must be non-empty.
- Some backend log sink changes take effect only after a Server restart.

#### `POST /api/settings/logs/reveal`

Purpose: open the default Server log directory in the host OS file manager. Takes no body and accepts no path parameter.

Restriction: direct loopback local desktop operation only (`localServerManagement` + local desktop check); remote or unsupported runtimes return `403`.

Success: `204 No Content`

### 4.11 Library Paths & Storage

#### `POST /api/library/paths`

Purpose: add a movie library root path and attempt to trigger its initial scan (direct-local only).

Body:

```json
{
  "path": "D:\\Library",
  "title": "Main Library"
}
```

Success: `201 AddLibraryPathResponse`

```json
{
  "id": "library-path-id",
  "path": "D:\\Library",
  "title": "Main Library",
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

Errors:

- `400 COMMON_BAD_REQUEST`: empty or non-absolute path.
- `409 COMMON_CONFLICT`: duplicate library path.

#### `PATCH /api/library/paths/{id}`

Purpose: update the display title of a library root (direct-local only).

Body:

```json
{
  "title": "New Title"
}
```

Success: `200 LibraryPathDTO`

#### `DELETE /api/library/paths/{id}`

Purpose: remove a library root configuration and clean up movie rows no longer belonging to any root (direct-local only).

Success: `204 No Content`

Note: does not delete the directory on disk.

#### `POST /api/library/transfers`

Direct Server-local connections only. Send one JSON object up to 4096 bytes. Unknown fields and client paths are rejected. Success returns `200 TransferReport[]` with one report except for the history query. A running report acknowledges background work. Closing the client leaves it running.

| `action` | Other fields | Behavior |
| --- | --- | --- |
| `preview` | `sourceId`, `targetId`, optional `merge` (default false) | Read-only plan for two distinct, non-overlapping movie roots. Preserve a source subfolder unless merging. Skip conflicts. |
| `start` | Same fields and 64-character preview `token` | Rebuild plan and check space. Test destination hard links, back up the catalog, copy and verify SHA-256 before switching each movie. Keep originals. |
| `status` | Optional `jobId` | Omit for newest-first history. Supply the ID for progress or a detailed report. Interrupted work appears paused. |
| `pause`, `cancel`, `resume` | `jobId` | Request a stop or retry unfinished copies. Completed transfers and removals remain in effect. |
| `review` | `jobId` | Recheck original and target content, identities and references. Poll until reviewed. No deletion. |
| `clean` | `jobId`, review `token`, `confirm: true` | Consume the review, verify again, permanently remove only eligible source videos. Leave sidecars and folders. Repeat review after interruption. |

Use `id` as `jobId`. Reports include `state` (preview, running, paused, cancelled, partial, completed, reviewed), `operation`, `phase`, `processed/planned`, `source/target`, byte counts `total/free/bytes/copied`, `movies/videos/assets`, `done/failed`, `eligible/cleaned/retained`, `cleanBytes` and `issues[]` with code, path and reason. Optional fields include `problem`, `current`, `backup`, `originals` and `token`. Inspect issues even after completion. Only use a detailed reviewed report to authorize cleanup.

Errors include `400` for malformed input, `403` for remote requests, `409` for busy, changed or invalid state, `500` for internal errors and `503` when unavailable. Removing a movie root during active transfer work also returns `409`.

#### `POST /api/library/paths/{id}/directory-repair`

Direct Server-local requests only. Send `{"action":"preview"}` for a read-only preview of one configured movie root. On confirmation send `{"action":"apply","previewId":"…"}` with the 64-character hexadecimal ID from the preview. Server recomputes the plan and accepts no client-supplied source or destination paths. Only loose videos directly under the root move. Name conflicts get a numeric suffix. Artwork references require a matching catalog code in the NFO and an existing image.

Returns `200 DirectoryRepairReport`, `400` for malformed requests, `403` for remote clients or `409` for busy scans, unavailable folders or stale previews. Each item commits separately. Check item results and preview again after an interruption.

#### `POST /api/library/paths/{id}/reveal`

Purpose: open the configured library root in the OS file manager on the Server machine (direct-local only).

Success: `204 No Content`

#### `GET /api/library/paths/storage-status`

Purpose: read the storage availability snapshot for configured movie library roots.

Success: `200 LibraryPathStorageStatusListDTO`

```json
{
  "items": [
    {
      "libraryPathId": "library-path-id",
      "path": "D:\\Library",
      "title": "Main Library",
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

Status values:

| Value | Meaning |
| --- | --- |
| `online` | Directory reachable and volume identity matches |
| `offline` | Storage root unavailable |
| `volume_mismatch` | Path resolves to a different backing volume |
| `path_missing` | Volume online, directory missing |
| `permission_denied` | Insufficient permissions |
| `unknown` | Unable to classify |

#### `POST /api/library/paths/storage-status/check`

Purpose: perform a fresh storage availability probe.

Optional body:

```json
{
  "libraryPathIds": ["library-path-id"]
}
```

Omit or pass an empty array to check all configured roots.

Success: `200 LibraryPathStorageStatusListDTO`

#### `POST /api/library/paths/{id}/storage-binding/rebind`

Purpose: bind a library root to the currently detected backing volume to recover from `volume_mismatch` (direct-local only).

Success: `200 LibraryPathStorageStatusDTO`

Note: persists the new binding only when the path is currently detected as `online`.

### 4.12 Movie Imports

#### `POST /api/import/movies/code-check`

Purpose: extract catalog codes from filenames before importing and check for exact or similar matches in the active library. Read-only; does not copy files.

Body:

```json
{
  "names": ["489155.com@SSIS-001-C.mp4", "folder/holiday.mp4"]
}
```

| Field | Type | Description |
| --- | --- | --- |
| `names` | string[] | Relative paths or filenames (max 200 items, max 512 Unicode chars each) |

Success: `200 ImportMovieCodeCheckDTO`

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

`matchKind` is `exact` (identical after normalization) or `similar` (hyphenated segment prefix variant). When no code can be parsed, `extractedCode` is omitted and `matches` is empty. Trashed movies are excluded. Invalid bodies return `400 COMMON_BAD_REQUEST`.

#### `POST /api/import/movies`

Purpose: standard multipart upload for movie files.

Content-Type: `multipart/form-data`

Form fields:

| Field | Type | Description |
| --- | --- | --- |
| `files` | file, repeatable | Movie files |
| `relativePath` | string, repeatable | Optional per-file relative path placed before each file to preserve directory structure |
| `totalBytes` | string / number | Optional total byte size for progress and free-space preflight |

Success: `202 TaskDTO`

Constraints and behavior:

- `defaultImportLibraryPathId` must be configured.
- Accepted video extensions: `.mp4`, `.m4v`, `.mkv`, `.avi`, `.mov`, `.wmv`, `.webm`, `.ts`, `.m2ts`, `.flv`, `.mpeg`, `.mpg`, `.ogv`, `.rmvb`, `.iso` (shared with scanner and watcher allowlists).
- When `totalBytes` is provided, a free-space preflight runs first; insufficient space (including safety margin) returns `400 IMPORT_NOT_ENOUGH_SPACE` before copying starts.
- Copies files into the default library root without moving or deleting client source files.
- Existing target files fail that file without overwriting.
- When at least one file copies successfully, a follow-up scan is queued for the published files (it may start as `pending` if another scan of the same library is busy). Comics and photos follow the same per-batch queueing pattern.
- Both full success and partial failure may return `202 TaskDTO`; callers must inspect `status` and `metadata.errorItems`.

Common `metadata` fields on import tasks:

| Field | Description |
| --- | --- |
| `targetLibraryPathId` | Destination root ID |
| `targetPath` | Destination root path |
| `stage` | `copying`, `completed`, `partial_failed`, `failed` |
| `totalFiles` / `completedFiles` / `failedFiles` | File counts |
| `copiedBytes` / `totalBytes` | Byte progress |
| `currentFileName` | Currently copying filename |
| `errorItems` | Failed file entries (`fileName`, `code`, `message`) |
| `scanTaskId` | Follow-up scan task ID |
| `scanError` | Scan start error, if any |

#### `POST /api/import/movies/uploads`

Purpose: create a resumable chunked upload session.

Body:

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

Success: `201 MovieImportUploadDTO`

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

Notes:

- Default chunk size: 32 MiB.
- Manifest body limit: 2 MiB, max 10,000 files. Unknown fields, trailing JSON, duplicate target paths, empty files, and total-size overflow return `400 COMMON_BAD_REQUEST`.
- Free-space preflight runs before creating staging files; insufficient space returns `400 IMPORT_NOT_ENOUGH_SPACE`.
- Migration `0029_movie_import_upload_sessions.sql` persists sessions, files, chunk ranges, and cleanup audits in SQLite. Active sessions use a 24-hour sliding TTL renewed on each successful chunk.
- Active `GET` and default `PUT` responses include per-file `chunks` arrays (`index`, `offset`, `size`) listing persisted ranges so resuming clients can skip uploaded chunks.
- Staging directory: `<target-library-root>/.curated-import/<uploadId>/`.
- On startup, `uploading` / `committing` sessions and original task IDs are restored from SQLite, and byte counts are recomputed from the chunk ledger rather than preallocated file length.
- `recoveryStatus` is `ready`, `unavailable`, or `unrecoverable`. Offline target storage returns `unavailable` and retains the session for later reconciliation once the volume returns. `recoveryError` appears only when diagnostics are needed.
- A janitor runs every 15 minutes to clean terminal sessions, truly expired active sessions, and orphaned directories older than 24 hours strictly matching `.curated-import/upload_<16 lowercase hex>`. Every cleanup writes `movie_import_upload_cleanup_audits` and never deletes final destination files or arbitrary hidden directories.

#### `GET /api/import/movies/uploads/{uploadId}`

Purpose: read upload session state. `committing` sessions may be polled or re-committed without re-uploading chunks. Committed receipts remain readable for 24 hours with the original `task`, aggregate byte counts, and empty `files`. Returns `404` once expired and cleaned up.

Success: `200 MovieImportUploadDTO`

#### `PUT /api/import/movies/uploads/{uploadId}/files/{fileId}/chunks/{chunkIndex}`

Purpose: upload one file chunk.

Content-Type: `application/octet-stream`

Headers:

| Header | Required | Description |
| --- | --- | --- |
| `X-Curated-Offset` | yes | Starting byte offset in the target file |
| `X-Curated-Chunk-Size` | no | Chunk length in bytes; if sent, must match body length |

Returns `200 MovieImportUploadDTO` by default, or `204 No Content` with `?ack=minimal` (including idempotent retries).

- `maxParallelChunks` indicates allowed concurrent chunk uploads (currently `2`). If omitted, send sequentially. Server checks registered and in-flight ranges before writing; commit and abort wait for in-flight writes.
- `chunkIndex` must be a non-negative integer.
- Retrying the same `chunkIndex` with identical offset and size is idempotent.
- Retrying the same `chunkIndex` with a different range returns `409 COMMON_CONFLICT`.
- Different chunk indices must not overlap.
- Out-of-bounds offset or size returns `400 COMMON_BAD_REQUEST`.
- Non-empty chunks are `Sync`/`Close`d on disk before SQLite records the range and updates counters; if the process exits between disk write and DB commit, clients can safely re-upload the same range.

#### `POST /api/import/movies/uploads/{uploadId}/commit`

Purpose: verify all files are complete, move staging files into the library root, and queue published files for scanning.

With `?async=1`, returns `202 TaskDTO` immediately after persisting commit intent (the task may still be `running`). Without it, the first call waits for commit completion. Repeated calls return the same task; committed receipts last 24 hours. If a response is lost, `GET` the session before retrying. `DELETE` is disallowed while `committing`.

Before moving files, a no-overwrite preflight checks all destinations and persists the session as `committing`. Each moved file writes a SQLite committed marker so restarts can resume incomplete commits or detect move-before-marker windows. Unreconcilable sessions are marked `unrecoverable` without overwriting conflicting files.

Success: `202 TaskDTO`

Errors:

- `400 COMMON_BAD_REQUEST`: upload is incomplete.
- `409 COMMON_CONFLICT`: session state forbids commit; `409 IMPORT_CONFLICT` if preflight finds an occupied destination. Inspect task `status` and `errorCode` for async failures.

#### `DELETE /api/import/movies/uploads/{uploadId}`

Purpose: abort a resumable upload and remove its staging directory.

Success: `204 No Content`

### 4.13 Scans, Tasks & Unified Task Center

#### `POST /api/scans`

Purpose: start a library scan task.

Optional body:

```json
{
  "paths": ["D:\\Library"]
}
```

Notes:

- Omitting `paths` or sending an empty array scans all configured movie library roots.
- Returns `409 COMMON_CONFLICT` if a scan is already running.

Success: `202 TaskDTO`

#### `GET /api/tasks/recent`

Lists recently finished tasks. Optional `scrapeQueue` returns live counters for the shared scrape queue regardless of `limit`: `running` (active slots), `waiting` (queued), and `finished` (completed/failed/cancelled since the queue became busy; resets to zero when idle). Older servers may omit it.

Query:

| Param | Description |
| --- | --- |
| `limit` | Default 30, max 100. Ordered by finish time descending (ties broken by reverse arrival order) |

Success: `200 RecentTasksDTO`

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

Purpose: read status of a single task.

Success: `200 TaskDTO`

Errors:

- `404 COMMON_NOT_FOUND`

#### `GET /api/events`

Each subscriber buffers up to 64 events. When full, the oldest event is dropped and the new `task.updated` wrapper sets `resync: true`. Clients should process the event and also catch up via `GET /api/tasks/recent?limit=100` (deduplicating by task ID). If continuity with the previous catch-up is lost and 100 items are returned, the Web UI reloads movie and comic lists. Historical replay is not guaranteed.

Purpose: subscribe to the backend SSE stream for task lifecycle snapshots (driving scan, import, scrape, and watcher toasts alongside `/tasks/{taskId}` and `/tasks/recent` polling fallbacks).

Auth: guarded by Host/CORS security checks (PIN App Lock is retired).

Response headers:

| Header | Value |
| --- | --- |
| `Content-Type` | `text/event-stream` |
| `Cache-Control` | `no-cache` |
| `Connection` | `keep-alive` |
| `X-Accel-Buffering` | `no` |

Sent immediately after connecting:

```text
event: hello
data: {"type":"hello"}
```

Task update event:

```text
event: task.updated
data: {"type":"task.updated","task":{"taskId":"task-1","type":"scan.library","status":"running","createdAt":"2026-06-28T12:00:00Z","progress":0.4}}
```

The server also emits periodic comment heartbeats. Disconnecting automatically unsubscribes. Delivery is non-blocking, so slow clients may miss intermediate snapshots and should retain polling fallback.

#### Unified task center (2026-10-17)

| Method | Endpoint | Contract |
| --- | --- | --- |
| GET | `/api/task-center/summary` | Full persisted-source counts: `total` / `running` / `queued` / `waiting` / `attention` / `history`. |
| GET | `/api/task-center/tasks` | Query: `kind=all/subtitle/organize`, `state=all/active/attention/history`, `cursor`, `limit=1..100` (default `30`). Returns `items` / `nextCursor` / `summary`. |
| GET | `/api/task-center/tasks/{taskKey}` | URL-encoded `subtitle:<id>` or `organize:<id>`; common task fields and typed business data; `404` for unavailable records. |

All three endpoints return `Cache-Control: no-store` and follow standard Host/CORS boundaries (PIN App Lock is retired). Cursor order is `createdAt` then stable key descending. Soft-deleted organization records are excluded. `canManage` reflects a direct Server-local request; existing business mutation endpoints enforce their own permissions and state rules. No generic write endpoint, migration, or new config is introduced. Subtitle provider errors are reduced to safe categories without credentials or internal paths. UI displays stage-specific units instead of an invented global percentage. See `docs/plan/2026-10-16-ai-task-center-requirements.md` §14.

### 4.14 Curated Frames

#### `GET /api/curated-frames`

Purpose: list curated frame metadata with pagination.

Ordered stably by `(captured_at DESC, id DESC)`. Responses may include `nextCursor`; pass `cursor=<nextCursor>` for subsequent pages (ignoring `offset`). Optionally pass `skipTotal=true` on subsequent pages — `total=-1` means the total was not recounted and the initial count should be reused. An empty page marks the end; an invalid cursor returns `400`.

Query:

| Param | Type | Description |
| --- | --- | --- |
| `q` | string | Search title, code, movieId, actors JSON, tags JSON, capture timestamp, or seconds |
| `actor` | string | Exact actor match |
| `movieId` | string | Exact movie ID match |
| `tag` | string | Exact tag match |
| `limit` | number | Default 50, max 200 |
| `offset` | number | Default 0 |

Success: `200 CuratedFramesListDTO`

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

Purpose: total curated frame count.

Success:

```json
{
  "total": 123
}
```

#### `GET /api/curated-frames/tags`

Purpose: curated frame tag facets.

Success: `200 CuratedFrameFacetListDTO`

#### `GET /api/curated-frames/actors`

Purpose: curated frame actor facets.

Success: `200 CuratedFrameFacetListDTO`

Facet response format:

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

Purpose: save a curated frame.

Supports two request formats.

JSON body:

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

Multipart:

| Field | Type | Description |
| --- | --- | --- |
| `metadata` | string | Same JSON above without `imageBase64` |
| `image` | file | Raw image bytes |

Constraints:

- `id` and `movieId` are required.
- `image` must be non-empty, max 12 MiB.
- `imageBase64` must be standard base64 without a `data:image/...;base64,` prefix.
- `movieId` must exist.
- PNG/JPEG must decode cleanly and stay within 33,177,600 pixels; invalid images return `400` and are never stored as thumbnails.
- Replaying the same `id` with identical `movieId`, `positionSec`, `capturedAt`, and image bytes returns `204` with `X-Curated-Replayed: true` without overwriting later tag edits. Same `id` with different content returns `409 COMMON_CONFLICT`.

Success: `204 No Content`

#### `GET /api/curated-frames/{id}/image`

Purpose: fetch the original curated frame image.

Success: image bytes, `Cache-Control: private, max-age=3600`

#### `GET /api/curated-frames/{id}/thumbnail`

Purpose: fetch the curated frame thumbnail.

Success: image bytes, `Cache-Control: private, max-age=3600`

Both original images and thumbnails return a content `ETag` supporting `If-None-Match` / `304`. Thumbnails serve the downsized derivative when present and fall back to the original image for legacy rows.

#### `POST /api/library/movies/{movieId}/frame`

Extract a single PNG frame from the source video using absolute media seconds (`{ "positionSec": 42.5 }`). Reads only primary/selected videos inside configured library roots. Returns `200 image/png` with `X-Frame-Width` / `X-Frame-Height` (does not persist automatically; callers then upload via `POST /api/curated-frames`). Limits: 20s wait, 32 MiB output memory, 33,177,600 pixels, and 2 shared encoding slots with clips. Returns `429` when busy, `404` when source is unavailable, `422` on extraction failure.

#### `POST /api/library/movies/{movieId}/clips`

Request body: `{ "startSec": 10, "endSec": 12, "format": "gif", "fps": 10, "width": 640, "curatedFrameId": "frame-id" }`. Supported formats: `gif` (default), `mp4`, `webm`; duration `0.4–6s`, `fps` `1–20`, `width` `160–960`. Returns `202 TaskDTO` with type `movie_clip_gif` / `movie_clip_mp4` / `movie_clip_webm`. Limits: max 8 in-flight tasks, 2 concurrent encodes, 2-minute combined queue+encode deadline (`429` when full), 128 MiB FFmpeg output cap.

Poll `GET /api/tasks/{taskId}`. Completion metadata contains `artifactUrl`, `contentType`, and `filename`. Frame-attached artifacts are served from `GET /api/curated-frames/{id}/motion`; unattached artifacts are served from `GET /api/tasks/{taskId}/artifact` and cleaned up after ~24 hours. Render as GIF image or MP4/WebM video per `contentType`.

#### `DELETE /api/tasks/{taskId}/clip`

Cancel a queued or running clip task (`204`; returns `404` if inactive). Terminates the associated FFmpeg process and marks the task failed while preserving the saved static frame.

#### `PATCH /api/curated-frames/{id}/tags`

Purpose: replace curated frame tags.

Body:

```json
{
  "tags": ["tag-a", "tag-b"]
}
```

`tags: null` is equivalent to an empty array.

Success: `204 No Content`

#### `DELETE /api/curated-frames/{id}`

Purpose: delete a curated frame.

Success: `204 No Content`

#### `POST /api/curated-frames/export`

Purpose: export 1 to 20 curated frames.

Body:

```json
{
  "ids": ["frame-1", "frame-2"],
  "actorName": "Actor A",
  "format": "jpg"
}
```

Fields:

| Field | Description |
| --- | --- |
| `ids` | Required; trimmed and deduplicated; max 20 |
| `actorName` | Optional; used in exported filename context, must belong to every exported frame |
| `format` | `jpg` (default), `jpeg` alias, `webp`, or `png` |

Responses:

| Count | Content-Type | Description |
| --- | --- | --- |
| 1 | `image/jpeg` / `image/png` / `image/webp` | Single image download |
| >1 | `application/zip` | ZIP archive |

Sets `Content-Disposition` so clients can derive the filename from the header.

Errors:

- `400 COMMON_BAD_REQUEST`: missing `ids`, more than 20, or unsupported `format`.
- `400 CURATED_EXPORT_ACTOR_MISMATCH`: `actorName` does not belong to one of the frames.
- `404 COMMON_NOT_FOUND`: frame missing or image unavailable.

Embedded Curated metadata includes:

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

### 4.15 Providers & Proxy

#### `POST /api/providers/ping`

Purpose: check health of a single metadata provider (direct-local only).

Body:

```json
{
  "name": "provider-name"
}
```

Success: `200 ProviderHealthDTO`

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

Errors:

- `400 COMMON_BAD_REQUEST`: invalid body or empty `name`.
- `404 PROVIDER_NOT_FOUND`

Allowed `status` values: `ok`, `degraded`, `fail`.

Common `errorCategory` values:

| Value | Meaning |
| --- | --- |
| `dns_failure` | DNS failure |
| `connect_timeout` | Connection timeout |
| `tls_failure` | TLS failure |
| `region_restricted` | Region blocked |
| `hotlink_denied` | Hotlink / Referer denied |
| `provider_empty_result` | Provider returned no results |
| `provider_invalid_content` | Unexpected response content |

#### `POST /api/providers/ping-all`

Purpose: check all configured providers (direct-local only).

Success: `200 PingAllProvidersResponse`

```json
{
  "providers": [],
  "total": 0,
  "ok": 0,
  "fail": 0
}
```

#### `POST /api/proxy/ping-javbus`

Purpose: test outbound connectivity to `https://www.javbus.com/` using a draft or persisted proxy config (direct-local only).

Optional body:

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

Success: `200 ProxyJavBusPingResponse`

```json
{
  "ok": true,
  "latencyMs": 300,
  "httpStatus": 200,
  "message": ""
}
```

Notes:

- Uses persisted proxy settings when `proxy` is omitted.
- Outbound timeout is ~5 seconds.
- Remote connectivity failures usually return `200` with `ok: false`.
- `proxy.enabled=true` with empty URL returns `400 COMMON_BAD_REQUEST`.

#### `POST /api/proxy/ping-google`

Purpose: same as above, targeting `https://www.google.com/` (direct-local only).

Success: `200 ProxyJavBusPingResponse`

### 4.16 Specialist AI, MCP & Organization

Built-in chat and session management routes have been retired. External clients use `/api/mcp` exclusively and cannot read archived chats, take over task grants, or invoke in-page confirmation endpoints. Specialist actions, model management, and governance routes follow standard Host/CORS checks and local-only management rules (PIN App Lock is retired).

`library-config.cfg`'s `aiProvider` object (`kind`/`baseUrl`/`apiKey`/`model`/`contextWindow`) is read and updated via `GET/PATCH /api/settings`. `contextWindow` is the provider's total context window in tokens: `GET` always returns an effective value (default `65536`); `PATCH` may omit it to preserve the current value, or pass an integer in `32768–2097152` (0, negative, out-of-range, float, or string rejected). Older configs omitting it or storing `0` use the default. Example: `{"aiProvider":{"contextWindow":204800}}`.

#### AI Settings & Governance (2026-09-06)

Formal UI entry: Settings → AI. All routes below are guarded by Host/CORS middleware; model tools cannot call settings write endpoints. Existing provider fields continue to be saved via `GET/PATCH /api/settings`; `GET /api/settings` also returns `aiGovernance`.

| Method | Path | Behavior |
| --- | --- | --- |
| GET | `/api/ai/settings` | Return global AI governance settings |
| PATCH | `/api/ai/settings` | Partial update (direct-local only); unknown fields, bad types, or invalid ranges return `400 BAD_REQUEST` |
| GET | `/api/ai/usage` | Filtered summary and paged run records (direct-local only). Optional `breakdown=hour` or `breakdown=day` with IANA `timezone` (default `UTC`). Includes pre-pagination `breakdown.trend`, `models`, and `channels` when records exist (`YYYY-MM-DDTHH` / `YYYY-MM-DD` keys). |
| GET | `/api/ai/audit` | Paged metadata-only tool audit log (direct-local only) |
| POST | `/api/ai/cleanup` | Purge expired records per configured retention period (direct-local only); returns deleted counts `{runs,audit,receipts}` |

Default settings:

```json
{"enabled":false,"readOnly":false,"privacy":"auto","stepLimit":0,"writePerMinute":10000,"retentionDays":30}
```

`privacy` accepts `auto` or `minimal`. `stepLimit` is retained only for legacy config compatibility (`0–30`) and does not cap specialist tasks or MCP. Write limit accepts `1–1,000,000` per minute; retention accepts `7–365` days. Persisted under `library-config.cfg.aiGovernance`; updating stops governed model generation while subtitle tasks continue under subtitle management. When specialist AI is disabled, actions/confirm return `403 AI_DISABLED`. In read-only mode, mutating actions/confirm return `403 AI_READ_ONLY`.

Query parameters: `days` (`1–365`, default `30`), `limit` (`1–100`, default `25`), `offset` (`0–100000`, default `0`), `channel` (optional: `chat`/`action`/`test`/`subtitle`/`mcp`), `status`. For usage, `status` accepts `completed`/`failed`/`partial`/`cancelled`/`needs_input`; for audit, `ok`/`error`/`previewed`/`confirmed`/`rejected`, or `failed` (matches `error`/`rejected`). Invalid parameters return `400`. Ordered by time and ID descending; new requests may shift offset boundaries.

Usage returns `{summary,items,total,limit,offset}`. `summary` contains `runs`/`failed`/`partial`/`cancelled`/`modelCalls`/`usageCalls`/`toolCalls`, `promptTokens`/`completionTokens`/`totalTokens`, `avgDurationMs`/`avgFirstTextMs`. `items` contain `id`/`startedAt`/`channel`/`action`/`sessionId`/`provider` (kind)/`model`/`promptVersion`/`status`/`errorCode`/`durationMs`/`firstTextMs` plus the same call, coverage, and token fields. `firstTextMs` and averages are `null` when no samples exist (non-streaming calls have no first-text latency). Token totals should only be shown as known usage when `usageCalls > 0`; `usageCalls < modelCalls` indicates partial coverage and zero coverage must display unknown rather than `0`. These metrics are not context estimates or cost quotes.

Specialist actions, subtitle translations, and connectivity tests record one row on completion. Failure categories include `configuration`/`authentication`/`rate_limit`/`provider_http`/`network`/`timeout`/`cancelled`/`stream_interrupted`/`invalid_response`/`operation_failed`/`empty_response` and specific AI tool error codes without storing raw provider error bodies. Requests rejected by HTTP validation or access checks before entering the app are not counted as model runs. Crashes prior to completion do not guarantee persistence; cancelled requests use a separate 5-second context to persist records.

Audit returns `{items,total,limit,offset}` with `id`/`createdAt`/`channel`/`sessionId`/`tool`/`permission`/`result`/`errorCode`/`durationMs` (no `args_summary` or raw text). Governance queries and completed runs automatically clean expired usage, audit, and unlinked action receipts; archived chats and linked receipts are only removed by explicit offline cleanup. Cleanup never reverts business mutations; unused confirmation tickets follow their original TTL.

#### Agent selections (REQ-0092)

The Web and Desktop clients use the following Server routes. A code identifies one ordered group in the same database for 24 hours. MCP clients still need their own access token. No endpoint lists all groups.

| Method | Path | Behavior |
| --- | --- | --- |
| GET | `/api/agent-selections` | Returns the database `scope`, MCP `enabled` and allowed `kinds`. |
| POST | `/api/agent-selections` | Send `{kind, ids, requestId, revokeKey}`. IDs are ordered unique strings. Use two independent random UUIDs for the last two fields. Retry the identical request to reuse an active group. Returns `{code, kind, count, createdAt, expiresAt}` in UTC. |
| GET | `/api/agent-selections/{code}` | Header plus `items` with 1-based `index`, `status`, `target` and optional preview `label`, `caption`, `thumbnail`. |
| DELETE | `/api/agent-selections/{code}` | Send the creator's `X-Selection-Revoke` header. Returns `{"revoked":true}`. Only a hash of the key is stored by Server. |

The read-only `core.catalog` tool `selections_resolve` accepts `{code, offset?, limit?}`. Start at offset 0 and follow `nextOffset` until null (default 20, max 50). It omits previews except wishlist code and status. For `available` entries pass the typed target to the resource tool. `missing`, `trashed` and `merged` keep their original position with a null target. Only the wishlist record tracks its own library status. No write permission is implied. Actor list and profile responses expose string `actorId`. `actors_get` and `actors_update` accept that ID or a name and require a match if both are supplied.

| Kind | Prefix | Target | Max | Required pack |
| --- | --- | --- | --- | --- |
| movie | MV | movieId | 100 | core.catalog |
| frame | FR | frameId | 20 | media.visual |
| comic | CM | comicId | 100 | books.library + enabled comic library |
| photo | PH | photoId | 100 | books.library + enabled photo library |
| actor | AC | actorId | 100 | core.catalog |
| wishlist | WL | itemId | 100 | discovery.wishlist |

Each group needs at least one item. HTTP errors include 400 for invalid input or missing members at creation, 403 for disabled access, 404 for an unavailable group or wrong revocation key, and 429 for throttling (60 new groups per minute per database). Revocation stops further resolution and leaves previously read IDs and edits intact.

#### MCP v2 Service & Governance (updated 2026-12-21)

Exposes Streamable HTTP (JSON-RPC 2.0) to direct local and enabled LAN MCP clients using orthogonal `<domain>_<verb>` tool naming, 7 dynamic Capability Packs (`core.catalog`, `core.curation`, `discovery.wishlist`, `media.subtitles`, `media.visual`, `books.library` Beta-gated, `ops.control`), and Execution Tiers (`tier0_read`, `tier1_snapshot_write`, `tier2_action` explicitly off by default). Independent of the specialist AI toggle and LLM provider.

| Method | Path | Behavior |
| --- | --- | --- |
| GET | `/api/ai/mcp/settings` | Returns `MCPSettingsDTO` (enabled state, `writeEnabled`, `actionsEnabled`, `enabledPacks`, `availablePacks`, `maxWritesPerMinute`, `maxWritesPerBatch`, privacy level, redacted token suffix, local-management flag, and exposed tools with `pack`/`tier`); includes `lanEndpointUrl` for direct LAN connections; remote callers are read-only with token details hidden |
| PATCH | `/api/ai/mcp/settings` | Direct-local only; partially updates `enabled` / `writeEnabled` / `actionsEnabled` / `enabledPacks` (`core.catalog` always on) / `maxWritesPerMinute` (`1–999`) / `maxWritesPerBatch` (`1–999`) / `privacy` (`sanitized` \| `minimal`); automatically issues a token returned once in `issuedToken` when first enabled without one |
| POST | `/api/ai/mcp/token/rotate` | Direct-local only; generates a new random Bearer Token (only SHA-256 hash stored on disk) and returns plaintext once in `issuedToken` |
| DELETE | `/api/ai/mcp/token` | Direct-local only; revokes the current token and immediately disables MCP while keeping write preferences |
| GET | `/api/ai/mcp/snapshots` | Paged `MCPSnapshotBatchListDTO` (`limit` `1–100`, `offset` `0–100000`), newest first |
| GET | `/api/ai/mcp/snapshots/{batchId}` | Returns `MCPSnapshotBatchDetailDTO` containing ordered row-level `before`/`after` diffs |
| POST | `/api/ai/mcp/snapshots/{batchId}/revert` | Direct-local only; body `{mode?:"batch"|"to_before", force?:bool}`; transactionally reverts in `id DESC` order, skipping manually altered rows unless forced; returns `MCPSnapshotRevertResultDTO` |
| POST | `/api/ai/mcp/snapshots/entries/{entryId}/revert` | Direct-local only; body `{force?:bool}`; transactionally reverts one snapshot entry |
| POST / DELETE | `/api/mcp` | Standard MCP Streamable HTTP (JSON-RPC 2.0: `initialize` / `ping` / `tools/list` / `tools/call` / `resources/list` / `resources/templates/list` / `resources/read` / `prompts/list` / `prompts/get`); supports native `image` content blocks (resized JPEG, <=512 KiB) and `2025-06-18` `structuredContent`; `subtitles_read`/`subtitles_search` withhold cue text under `minimal` privacy; all calls pass through `core.Gateway` validation, redaction, rate limits, and audit logging into `ai_tool_invocations` (`channel="mcp"`) |

Added read-only MCP tools invoked via `tools/call` (`limit` default `20`, max `50`, `offset` from `0`, `nextCursor` is the decimal offset for the next page):

| Tool | Arguments | Result |
| --- | --- | --- |
| `run_saved_view` | `viewId`, pagination | Filtered/sorted movies and total count |
| `get_topic_organization_status` | `includeIssues` (default `false`), pagination | Organization stats and optional pending movies with reason codes |
| `list_resume_candidates` | optional `maxRemainingMinutes`, pagination | Incomplete movie parts with progress and `remainingSec` (`null` when unknown); minute filter includes known runtimes only |
| `list_metadata_gaps` | `field` (`all`, `cover`, `summary`), pagination | Matching movie count and missing fields per movie |
| `preview_movie_topic_changes` | `movieIds` (`1–50`) plus `setTopics`, `addTopics`, `removeTopics` | Deduplicated counts and IDs for changed, unchanged, and missing movies; explicit `setTopics: []` previews clearing user tags |

#### `POST /api/ai/provider/models` (List Models)

Direct-local only. Body: `{"baseUrl":"http://127.0.0.1:11434/v1","apiKey":""}`. Queries `GET /models` at the draft address using the current proxy policy and only the supplied key, without following redirects. Timeout: 15s; response cap: 4 MiB. Example success: `{"models":["example-chat"]}` (`models` may be omitted when empty). Upstream errors return HTTP `200` with `errorCode` in `configuration`, `network`, `authentication`, `rate_limit`, `provider_http`, or `invalid_response`. Does not send a chat completion or modify settings.

In `GET/PATCH /api/settings`, `aiProvider` top-level fields represent the active model. Optional `name` is the display name, and `alternatives` is a non-recursive array of backup provider profiles (each requiring address and model ID). `PATCH` omits the array to keep it, sends an array to replace it, or sends `[]` to clear it. Remote `GET` hides display name, address, API key, and backup profiles.

#### `POST /api/ai/provider/test` (Connectivity Probe)

Purpose: run one chat completion asking the draft or saved provider to reply `pong` to verify OpenAI-compatible connectivity (direct-local only). Allows up to 1024 output tokens and a 30s timeout so reasoning models can emit final text; empty content still fails.

Optional body:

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

Success: `200 AIProviderTestResponse`

```json
{
  "ok": true,
  "latencyMs": 812,
  "message": ""
}
```

Notes:

- Omitting `provider` probes the persisted configuration via the active proxy with a 30s timeout.
- Connectivity failures still return `200` with `ok: false` and a reason in `message` (matching proxy ping conventions).

#### `POST /api/ai/actions/{name}`

Execute a single in-page AI action. Both backend and Web enforce a 2-minute timeout. `sessionId` identifies the standalone operation for confirmation and receipt binding.

- `recognize_book_metadata`: recognize comic or photo metadata and return confirmable suggestions.
- `polish_comment`: polish notes via `save_movie_comment` / `save_comic_comment` / `save_photo_comment` preview, preserving the detected input language. Body (pick one): `{ "movieId", "body?" }`, `{ "comicId", "body?" }`, or `{ "photoId", "body?" }`. Returns `COMIC_LIBRARY_DISABLED` / `PHOTO_LIBRARY_DISABLED` when the matching library Beta is off.
- `translate_summary`: translate the displayed movie summary to the UI locale via `update_movie_display_overrides` (`userSummary`); never modifies scraped columns or titles. Body: `{ "movieId", "body?", "locale?" }`.
- `translate_title`: translate the displayed title to the UI locale without modifying summaries. Movies write `userTitle`; comics/photos write `user_title` via `update_comic_title` / `update_photo_title`. Body (pick one): `{ "movieId", "body?", "locale?" }`, `{ "comicId", "body?", "locale?" }`, or `{ "photoId", "body?", "locale?" }`.
- `insights_narrative`: read-only narrative summary with no confirmation card. Backend fetches insights aggregates first. Body: `{ "range?", "timezone?", "locale?" }`.

Success: `200 AIActionPreviewDTO`. Mutating actions include `confirmToken` (or `noop: true` when unchanged). `insights_narrative` returns `proposedText` with `noop: true`. Unconfigured provider returns `400 AI_PROVIDER_UNAVAILABLE`; unknown action returns `404`.

#### `POST /api/ai/confirm`

Purpose: execute a previewed mutating tool after user confirmation. Body: `{ "sessionId", "name", "arguments", "confirmToken" }`. `arguments` must semantically match the preview (canonicalized before verification).

Success: `200 AIToolApplyDTO` (`ok`, `name`, `data`, plus `replayed: true` on duplicate confirmed retries). Invalid, expired, or drifted unexecuted tokens return `400 AI_CONFIRM_EXPIRED`; mismatched session/tool/canonical arguments against an existing receipt also return `400 AI_CONFIRM_EXPIRED`. Zero writes occur prior to confirmation. Previous values for comments, titles, and summaries are bound server-side to the ticket; apply compares them inside a SQLite transaction and returns `409 AI_WRITE_CONFLICT` with zero partial writes if content changed.

Writes and `ai_apply_receipts` commit atomically in the same transaction. Retrying an identical token/session/tool/canonical arguments returns the original snapshot without re-writing, even after backend restart (failed/expired unexecuted tickets cannot be retried). Receipts store the SHA-256 hash rather than raw token plaintext. Once accepted, confirmation finishes within a bounded write deadline even if the client disconnects. On `replayed: true`, editors should reload current data to avoid overwriting newer manual edits. Standalone receipts are cleaned per governance retention.

#### AI user-tag organization and topics (2026-10-01)

All endpoints follow standard Host/CORS and AI governance checks (PIN App Lock is retired). No endpoint below permits NFO writes.

| Method | Endpoint | Behavior |
| --- | --- | --- |
| GET | `/api/library/topics?limit=100&offset=0` | Paged topic array `{items}` |
| GET | `/api/library/topics/{topicId}` | Topic and active member count |
| PATCH | `/api/library/topics/{topicId}` | Either `{hidden: boolean}` or `{name: string, expectedName: string}`; user-only rename preserves IDs, rejects active jobs/conflicts, retains old name as alias and records audit |
| GET | `/api/library/movies?topicId=...` | User-topic membership plus existing filters |
| GET | `/api/homepage/topics` | At most three groups of six posters `{items}` |
| GET | `/api/ai/tag-organizations` | Latest 50 persistent jobs `{items}` |
| GET | `/api/ai/tag-organizations/stats` | Source-aware coverage counts `TagOrganizationStatsDTO` (`total`, `organized`, `unorganized`, `outdated`, `unresolved`, `needsAttention`), `Cache-Control: no-store` |
| GET | `/api/ai/tag-organizations/issues?limit=&offset=` | Read-only paged items needing attention `{items: TagOrganizationItemDTO[]}`, `Cache-Control: no-store`; never retries work |
| POST | `/api/ai/tag-organizations/preview` | Read-only `{scope:"selected",movieIds,locale?}` for 1–600 movies. Returns `{tags,title,summary}` counts without starting a job or contacting a model. Rechecked during execution. |
| POST | `/api/ai/tag-organizations` | `{scope,movieIds?,requestId,locale?,tasks?,forceRefresh?}`. 202 job. Scopes include `all`, `selected`, `unorganized`, `outdated` and `issues`. Selected supports 1–600 IDs, tasks `tags`/`title`/`summary`, and explicit persistent-cache bypass. Full reorganization always recomputes. Job counters `reusedTags` and `reusedTranslations` count movies and fields respectively. |
| GET | `/api/ai/tag-organizations/{jobId}` | Persistent progress/counters; frozen `locale` (default `zh-CN`), `vocabularyProcessed`, `vocabularyReady`; stage includes `vocabulary`, `classifying`, `applying`, `waiting_quota` |
| DELETE | `/api/ai/tag-organizations/{jobId}` | Delete organization job record; returns `204` |
| GET | `/api/ai/tag-organizations/{jobId}/items?limit=25&offset=0` | Paged result/evidence records `{items}` |
| POST | `/api/ai/tag-organizations/{jobId}/cancel` | Stop and retain committed results |
| POST | `/api/ai/tag-organizations/{jobId}/retry` | Resume pending/failed/conflicting items |
| POST | `/api/ai/tag-organizations/{jobId}/undo` | `{restored,conflicts}`; later manual edits are preserved |

Unknown input fields/trailing JSON return `400`; disabled/read-only AI returns `403`; missing job/topic returns `404`; unavailable operation/state returns `409`; `GET` never mutates tasks. No automatic schedule/config fields are added. AI task writes use an internal job-bound gateway, shared write budget, and audit; MCP cannot invoke this apply capability. Invalid or unsupported evidence does not clear user tags.

#### Book metadata AI organization (2026-10-17, updated 2026-12-27)

All mutating endpoints require direct Server-local access (`localServerManagement`). Read endpoints return `Cache-Control: no-store`.

| Method | Endpoint | Behavior |
| --- | --- | --- |
| GET | `/api/ai/book-organizations?kind=comic\|photo&limit=50` | Recent book organization jobs `{ jobs: BookOrganizationJob[] }` |
| GET | `/api/ai/book-organizations/stats?kind=comic\|photo` | Mutually exclusive coverage stats `BookOrganizationStatsDTO` (`total`, `organized`, `unorganized`, `needsAttention`) for active (`detached=0`) books |
| GET | `/api/ai/book-organizations/issues?kind=comic\|photo&limit=25&offset=0` | Paged books whose latest organization attempt failed or conflicted without structured metadata `{ items: BookOrganizationIssueDTO[] }` |
| POST | `/api/ai/book-organizations` | **local**. `{ kind: "comic"\|"photo", scope?: "selected"\|"unorganized"\|"issues"\|"all", bookIds?: string[], locale, requestId }`; returns `202 BookOrganizationJob` |
| GET | `/api/ai/book-organizations/{jobId}/items?limit=25&offset=0` | Persisted per-book original values, metadata, evidence, status and revision `{ items: BookOrganizationItem[] }`; never invokes a model |
| POST | `/api/ai/book-organizations/{jobId}/{operation}` | **local**. `operation` is `cancel`, `retry`, or `review` (`review` body `{ bookId, revision, decision: "apply"\|"discard" }`); returns `200 BookOrganizationJob` |

### 4.17 AI Subtitles

PIN App Lock has been retired (see §4.2). The write/test/reveal operations below require direct Server-local access; remote clients can read and download. `fileId` always belongs to the selected movie. Translation models: `configured-ai`, `qwen-flash`, `qwen-plus`.

| Method / path | Contract |
| --- | --- |
| `GET /api/subtitles/settings` | Redacted settings: `enabled`, `apiKeyConfigured`, `translationModel`, `recognitionModel`, `configuredModel`, and request-specific `canManage`. Never returns the key. |
| `PATCH /api/settings` | Optional `subtitleProvider`: `enabled`, `apiKey`, `translationModel`, `recognitionModel`. Omit `apiKey` to retain it; explicit empty string clears it. Local only. |
| `POST /api/subtitles/provider/key` | Local only; explicitly reveals the saved subtitle provider API key to a direct local settings client (`{ apiKey: string }`, `Cache-Control: no-store`). Ordinary `GET /api/settings` stays redacted. Remote calls return `403`. |
| `POST /api/subtitles/provider/test` | Local; checks saved-key temporary upload authorization only. Does not upload audio or call ASR. |
| `GET /api/library/movies/{movieId}/subtitle-audio-tracks?fileId=…` | Audio-relative index; language/title/codec/channels. |
| `POST /api/library/movies/{movieId}/subtitle-jobs` | Local; JSON `requestId` (8–128 chars), `fileId`, `translationModel`, `audioTrack` (audio-relative index). Returns `202` job; same request/file reuses existing job. |
| `GET /api/library/movies/{movieId}/subtitle-jobs` | Persisted jobs and validated output metadata for one movie (`SubtitleJob[]`). |
| `GET /api/subtitle-jobs` | Persisted subtitle jobs across all movies (`SubtitleJob[]`). |
| `GET /api/subtitle-jobs/{jobId}` | State; stage; completed/total for that stage; error; timestamps; assets. |
| `POST /api/subtitle-jobs/{jobId}/{cancel or retry}` | Local; durable cancellation or retry from checkpoints. |
| `POST /api/subtitle-jobs/{jobId}/restart` | Local; requeues the same failed/blocked/cancelled job from `preparing` with the same ID/file/audio track and creation time. Clears progress/errors/expiry, freezes current subtitle defaults/prompt, and uses a fresh checkpoint namespace. Existing outputs remain; expired checkpoints are allowed. Already active returns the same job unchanged; another active job for the file or a full queue returns `409`. Superseded legacy failures cannot retry/restart. |
| `GET /api/library/movies/{movieId}/subtitles?fileId=…` | Latest usable completed generation for selected file. |
| `GET /api/subtitles/{assetId}/content` | UTF-8 subtitle/text body; optional `download=1` attachment. Metadata-backed ID only; size/hash/source validated. |
| `POST /api/subtitles/{assetId}/reveal` | Local; system file browser for registered output, no path input. |

Job states: `queued`, `running`, `completed`, `failed`, `partial_failed`, `blocked`, `cancelled`. Stages: `preparing`, `extracting`, `uploading`, `recognizing`, `translating`, `saving`, `done`. Counts belong to the current stage rather than an invented whole-job percentage. Closing a dialog does not cancel work. Subtitle jobs are not projected to the generic task-center SSE stream; clients poll persisted metadata (Web UI every two seconds).

Migration `0066` stores metadata in `subtitle_jobs`; cues/audio are temporary cache checkpoints. Final files live next to the video under `sub/`.

- **Recognition model (2026-10-16)**: `subtitleProvider` adds `recognitionModel`: `qwen-audio-3.1-asr-flash-filetrans` (default) or `qwen3-asr-flash-filetrans`. `GET` returns it; `PATCH` validates/persists it. Each new job freezes the selected `recognitionModel` in metadata; old jobs default to `3.1` on resume.
- **Full restart & startup recovery (2026-10-17)**: `SubtitleJob` optionally exposes `supersededBy` for failures replaced by the initial restart implementation. Such records retain original failure details in history with a replacement link, but are excluded from task-center attention counts/lists. Startup reconciliation only links a single matching prior failure with a `restart-` generation (same movie/file/audio/source revision); ambiguous matches stay untouched. New full restarts keep the task ID; internal `attemptId` isolates cache only, with no schema/config migration. Output asset IDs (opaque IDs; clients must not parse them) also distinguish execution attempts while legacy IDs continue to resolve, preventing per-version subtitle timing preferences from leaking across attempts with the same task ID. On Server startup, interrupted `running` subtitle records are requeued before the worker starts, retaining IDs, attempts, stages/counts, timestamps, and checkpoints; a task becomes `running` only when the worker actually resumes it.

### 4.18 Maintenance, Backups, Library Migration & File Recovery

All backup and migration endpoints below require direct loopback management access (`localServerManagement`). JSON endpoints accept only absolute paths on the Server machine, cap request bodies at 64 KiB, and reject unknown fields, trailing JSON, relative paths, and empty paths with `400 BACKUP_INVALID_REQUEST`. None replace the live database; there is no online restore endpoint.

#### `GET /api/maintenance/backups/latest`

Purpose: read-only scan of the configured backup directory and its `imports/` subfolder for the newest regular non-symlink `.curated-backup` file. Never verifies, modifies, or restores the package.

Success: `200 BackupFileSelectionDTO` (`{}` when none found)

```json
{
  "backupPath": "D:\\Backups\\curated-20261227.curated-backup"
}
```

#### `POST /api/maintenance/backups/inspect-file`

Purpose: accept one `multipart/form-data` part named `file` ending in `.curated-backup` (up to 8 GiB), stream it to a private temp file under `<backupDir>/imports/`, and run restore preflight. Retains the file as `import-*.curated-backup` only when `verification.valid=true`; invalid or failed uploads are deleted.

Success: `200 BackupFileInspectionDTO`

```json
{
  "preflight": { "...": "BackupRestorePreflightDTO" },
  "backupPath": "D:\\Backups\\imports\\import-123456.curated-backup"
}
```

Returns `413` above 8 GiB, and `400` on invalid multipart or preflight failure.

#### Library Migration

`GET /api/maintenance/migration` returns `state.active`, optional `state.pending`, `state.previous`, `state.prepared`, and preparation/reconnection reports. `original` identifies the initial database on server B; `database` and `movies` correspond to the currently opened library. Requires direct Server-local management access.

`POST /api/maintenance/migration/{action}` accepts a single JSON object. By default it returns when complete. Appending `?async=1` returns HTTP `202` with a job `id` that can be polled via `GET /api/maintenance/migration/jobs/{id}` for stage, processed/total counts, and terminal `result` or `error`. Only one migration runs per installation (`409` when busy). Job results are kept in memory; after restart, query migration state to inspect prepared or switched libraries. Paths must be absolute paths visible to the Server.

| `action` | Request | Result |
| --- | --- | --- |
| `inventory` / `export` | `{}` / `{"path":"/writable/drive"}` | Library movie/file/byte inventory; export also returns package path and snapshot ID |
| `inspect` | `{"path":"/media"}` | Read migration manifest and suggest directories from file samples |
| `check` / `prepare` | `path`, `snapshot`, `bindings` | Every root key must map to a directory or empty string. Check returns `report`; prepare returns `candidate` |
| `activate` | `candidate`, `confirm: true` | Stage a prepared database for activation |
| `rollback` / `cancel` | `{"confirm":true}` | Schedule rollback to the previous database or cancel pending activation |
| `reconnect` | active `candidate`, `confirm: true`, new `bindings` | Verify and rebind pending files in the active library |

Switches take effect on the next Server startup; re-check state with `GET`. See [migration examples](docs/guide.md#moving-an-existing-movie-library-to-another-server).

#### `POST /api/maintenance/backups`

Purpose: create a consistent `.curated-backup` package from the running SQLite database. Never overwrites an existing file.

Body:

```json
{
  "destinationPath": "D:\\Backups\\curated-20260720.curated-backup"
}
```

Success: `201 BackupManifestDTO`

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

Errors:

- `409 BACKUP_CONFLICT`: destination already exists.
- `500 BACKUP_CREATE_FAILED`: snapshot, integrity check, packaging, or disk write failed.
- `503 BACKUP_CREATE_FAILED`: backup service is not wired.

#### `POST /api/maintenance/backups/verify`

Purpose: verify an existing package's manifest, declared files, sizes, SHA-256 digests, SQLite `quick_check`, `foreign_key_check`, and migration consistency.

Body:

```json
{
  "backupPath": "D:\\Backups\\curated-20260720.curated-backup"
}
```

Success: `200 BackupVerificationDTO`. Readable invalid packages return `200` with `valid: false` and diagnostics in `errors`; unreadable files or execution errors return `400 BACKUP_VERIFY_FAILED`.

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

Purpose: verify a backup and assess compatibility with the target database/config, unsupported future migrations, required space, and available space without writing live data.

Body: same as verify.

Success: `200 BackupRestorePreflightDTO`. Unmet restore conditions return `200` with `canRestore: false`, `errors`, and `warnings`; unreadable packages return `400 BACKUP_PREFLIGHT_FAILED`.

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

Actual restores must be performed offline after fully stopping Curated via `curated -maintenance backup-restore ... -confirm-restore`. Successful restores retain `.pre-restore-*` rollback copies of the previous database and config.

#### Vanished file recovery & upgrade maintenance (2026-12-21)

Mutating endpoints below require direct loopback access (`isDirectLocalRequest`).

| Method / path | Contract |
| --- | --- |
| `GET /api/maintenance/file-recovery/candidates` | Read-only snapshot of vanished `movie_files` and pending/resolved recovery candidates. |
| `POST /api/maintenance/file-recovery/candidates/{candidateId}/confirm` | **local**. Re-verifies candidate exists on disk with matching size, then atomically relinks keeping the original `file_id`, progress, frames, and subtitle links. |
| `POST /api/maintenance/file-recovery/candidates/{candidateId}/reject` | **local**. Marks candidate rejected, keeping vanished record and new file independent. |

Playback of a `vanished` file returns `409 MOVIE_FILE_VANISHED`. Offline CLI supports `-maintenance upgrade-status`, `-maintenance upgrade-verify`, and `-maintenance upgrade-rollback-check`.

### 4.19 Library Health & Repair

All endpoints below require direct loopback management access (`localServerManagement`). Health scans are read-only by default; scanning and repair are strictly separated so diagnostics never delete, overwrite, re-scrape, or rescan. Settings → Maintenance exposes scan, JSON export, metadata repair confirmation, and bounded cleanup confirmation in Web API mode; Mock mode explicitly disables these backend capabilities.

#### `POST /api/library/health/scan`

Purpose: produce a point-in-time library health snapshot. Optional query `findingLimit=1..5000` bounds returned findings; full category counts are never truncated.

Success: `200 LibraryHealthReportDTO`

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

Stable categories include `database_integrity`, `foreign_key_violation`, `storage_unavailable`, `source_missing`, `source_unreadable`, `source_empty`, `asset_missing`, `asset_download_failed`, `duplicate_code`, `duplicate_source`, `orphan_user_state`, `metadata_missing`, `metadata_failed`, `movie_poster_missing`, `actor_avatar_missing`, and `import_staging_residue`. Finding IDs are deterministically derived from category, entity, and path.

Offline, volume-mismatched, missing, or permission-denied roots emit a single root-level finding and skip per-file checks underneath (`skippedOfflineFiles` records skipped entries so disconnected drives are not misreported as deleted). `.curated-import` is scanned at depth 1 only; only unregistered, non-symlink directories strictly named `upload_<16 lowercase hex>` receive the `cleanup_import_staging` action.

#### `POST /api/library/health/repairs`

Purpose: enqueue an explicitly confirmed, durable, bounded metadata repair queue for active `metadata_missing` / `metadata_failed` findings (max 100 items per backend call, 25 per Settings batch).

Body:

```json
{
  "action": "rescrape_metadata",
  "categories": ["metadata_failed"],
  "findingIds": ["health_0123456789abcdef01234567"],
  "limit": 25,
  "confirm": true
}
```

Success: `202 LibraryHealthRepairDTO`. Parent task type is `library.health.repair`; each movie spawns a `scrape.movie` child task tracked via `GET /api/library/health/repairs/{repairId}`.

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

The backend rescans before enqueueing and accepts only still-actionable exact findings; healthy movies cannot be queued by arbitrary movie ID. On restart, unfinished items are persisted as `cancelled` / `HEALTH_REPAIR_INTERRUPTED`. Latest scrape attempt is keyed per movie so late results from older tasks never overwrite newer ones.

#### `GET /api/library/health/repairs/{repairId}`

Purpose: read one persisted repair queue and all per-item results.

Success: `200 LibraryHealthRepairDTO` (`404 COMMON_NOT_FOUND` when missing).

#### `POST /api/library/health/actions`

Purpose: execute confirmed cleanup for exact findings from the current health report. Currently supports `cleanup_orphan_state` and `cleanup_import_staging`.

Body:

```json
{
  "action": "cleanup_import_staging",
  "findingIds": ["health_abcdef0123456789abcdef01"],
  "confirm": true
}
```

Success: `202 TaskDTO` (`library.health.cleanup`), with per-item results in task metadata. Rescans before executing; if any finding is stale, mismatched, or no longer actionable, the entire request fails with `409 HEALTH_REPAIR_NO_FINDINGS`.

Orphan-state cleanup is whitelisted to `playback_progress`, `library_movie_comments`, `library_played_movies`, and `playback_daily_watch_time`, recording `library_health_cleanup_audits` in the same SQLite transaction only while the parent movie remains absent. Staging cleanup requires the candidate path to lie strictly at `<online-root>/.curated-import/upload_<16 lowercase hex>`, neither root nor candidate may be a symlink, and SQLite must contain no upload session; `movie_import_upload_cleanup_audits` is written before deletion. Final movie files are never candidates.

Common errors on confirmed health endpoints:

- `409 HEALTH_REPAIR_CONFIRMATION_REQUIRED`: `confirm` is not `true`.
- `409 HEALTH_REPAIR_NO_FINDINGS`: no matching current findings, or cleanup finding expired/non-actionable.
- `500 HEALTH_REPAIR_PERSIST_FAILED`: failed to persist repair queue, task, or audit record.
- `HEALTH_CLEANUP_FAILED`: terminal cleanup task error code (`failed` / `partial_failed`); per-item details remain in task metadata.

### 4.20 Saved Views

Saved Views store versioned allowlisted filter snapshots. Web API mode writes to SQLite table `library_saved_views`; Mock mode uses `localStorage` key `curated-library-saved-views-v1`. Transient navigation fields such as `selected`, `from`, `browse`, `back`, `autoplay`, and `t` are never accepted or persisted.

#### `GET /api/library/saved-views`

Purpose: return all saved views ordered by `sortOrder ASC` (`{"items":[]}` when empty).

#### `POST /api/library/saved-views`

Body:

```json
{
  "name": "Unwatched 4K",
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

Success: `201 SavedViewDTO`. Names must be 1–40 Unicode characters after trim and unique case-insensitively; max 50 views per library. Filter strings max 200 chars; `addedWithinDays` is `1–3650`. `userRating` is a minimum local rating (ignored when `unrated: true`). Optional `year` (`YYYY` or `unknown`), `runtime` (`short` / `standard` / `long`), `catalog` (`unscraped` / `no-cover`), `sort` (`added` / `release` / `rating` / `code` / `actor` / `studio` / `year`; omitted or `added` sorts by added time). `tag` accepts comma-separated tags (AND semantics across user and INFO/NFO tags). The server re-normalizes fields (e.g. `2160p` / `UHD` saved as `4k`).

The optional `filters.series` field stores comma-separated series in uppercase. For example, `"series": "SONE,START"` matches either series and combines with the other filters.

#### `PATCH /api/library/saved-views/{savedViewId}`

Partially update `name` and/or full `filters`; returns `200 SavedViewDTO`. Empty patch, unknown fields, unknown schema, invalid enum, or out-of-range values return `400 SAVED_VIEW_INVALID`.

#### `DELETE /api/library/saved-views/{savedViewId}`

Returns `204` and compacts remaining `sortOrder`. Deletes only the view definition, never movies, progress, ratings, favorites, or tags.

#### `PUT /api/library/saved-views/order`

Body: `{"ids":["view_b","view_a"]}`. Must include every existing view ID exactly once; missing, duplicate, or unknown IDs return `400 SAVED_VIEW_INVALID`. Returns reordered `200 SavedViewsDTO` atomically inside one SQLite transaction.

Common errors:

- `409 SAVED_VIEW_NAME_CONFLICT`: duplicate normalized name.
- `409 SAVED_VIEW_LIMIT_REACHED`: 50-view cap reached.
- `404 COMMON_NOT_FOUND`: view does not exist.

Applying a view rebuilds a canonical route from an empty query; relative windows are evaluated dynamically at apply/query time rather than baking an absolute timestamp.

### 4.21 Personal Insights

Personal Insights returns bounded aggregates rather than raw daily or session playback history. Web API mode aggregates in SQLite on the backend; Mock mode computes identical metrics inside the service adapter without exposing raw rows to views.

Ranges are fixed to `30d`, `90d`, `365d`, and `all`. Clients should pass an IANA `timezone` (e.g. `Asia/Shanghai`); defaults to `UTC`. Responses always echo inclusive `from`, `to`, `timezone`, `generatedAt`, and `dataSince` when history exists. Go binaries embed IANA tzdata so packaged Windows builds do not depend on OS timezone databases.

#### `GET /api/insights/captures`

Required `range` (`30d`, `90d`, `365d`, or `all`); optional IANA `timezone` (defaults to `UTC`). Returns `total`, `movies`, `actors`, `tags`, `enabled`, and `canEdit`. Each ranking contains up to 25 rows with `name`, `movies`, `frames`, `positions`, `days`, `watched`, and `covered` (`covered` counts watched titles with retained captures in the window). No frame payloads or timestamps are returned.

#### `PUT /api/insights/captures/recommendations`

Direct Server-local requests only. Send `{"enabled":true}` or `{"enabled":false}`. Returns the saved boolean in the same shape. Invalid bodies return `400`; remote writes return `403`. Default is off. When enabled, daily snapshots use `v8-captures` and may include `capture_actor` or `capture_tag` reasons carrying `entityType` and `entityValue`.

#### `GET /api/insights/overview`

Query:

| Param | Description |
| --- | --- |
| `range` | Required: `30d`, `90d`, `365d`, or `all` |
| `timezone` | IANA timezone; defaults to `UTC`, max 128 chars |

Success: `200 PersonalInsightsOverviewDTO`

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

Metric definitions:

- `watchedSeconds`: sum of `playback_daily_watch_time.watched_sec` across movies and days in range.
- `startedMovies`: distinct `movieId`s with positive watch time in range that still have an active movie row.
- `completedMovies`: count of those started movies whose **current** saved progress satisfies `durationSec > 0` and `positionSec >= durationSec * 0.9` (does not claim completion occurred inside the range).
- `completionRate`: `completedMovies / startedMovies`; JSON `null` when denominator is `0`.
- `ratedMovies` / `averageUserRating`: current local user ratings for started movies in range (`null` average when denominator is `0`).

#### `GET /api/insights/breakdown`

Query:

| Param | Description |
| --- | --- |
| `range` | Same as overview |
| `timezone` | Same as overview |
| `dimension` | Required: `actor`, `studio`, or `tag` |
| `limit` | Optional, default `10`, range `1–25` |

Success: `200 PersonalInsightsBreakdownDTO`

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

Attribution is fixed to `full-per-entity`: multi-actor or multi-tag movies credit full watch time to every associated entity (duplicate metadata/user tags on the same movie are deduplicated first). `shareOfTotal = item.watchedSeconds / totalWatchedSeconds`, so shares across entities may sum above 100%. Ordering is watch time desc, movie count desc, case-insensitive name asc, name asc; canonical actor identities are used so aliases do not create separate rows.

Validation errors return `400`:

| Code | Meaning |
| --- | --- |
| `INSIGHTS_INVALID_RANGE` | Unknown or missing range |
| `INSIGHTS_INVALID_TIMEZONE` | Invalid, overly long, or unloadable timezone |
| `INSIGHTS_INVALID_DIMENSION` | Unknown or missing dimension |
| `INSIGHTS_INVALID_LIMIT` | Non-integer or outside `1–25` |

### 4.22 Comic and photo library Beta

Both libraries default off. `GET/PATCH /api/settings` reads/persists independent `comicLibraryEnabled`, `photoLibraryEnabled`, `autoComicLibraryWatch`, `autoPhotoLibraryWatch`, `comicReader`, `photoViewer`, `comicCache`, `photoCache`, and default import path IDs. `GET` also includes `comicLibraryPaths` and `photoLibraryPaths`. Enabling requires no path; scanning requires an enabled library and configured roots. Standard Host/CORS and local-only management rules apply (PIN App Lock is retired). Disabled content/scan calls return `COMIC_LIBRARY_DISABLED` / `PHOTO_LIBRARY_DISABLED` (HTTP `400`); settings/path management remain available.

| Method | Route | Behavior |
| --- | --- | --- |
| GET / POST | `/api/library/comics/paths`, `/api/library/photos/paths` | List or add independent roots (add is local-only) |
| PATCH / DELETE | `/api/library/comics/paths/{id}`, `/api/library/photos/paths/{id}` | Update or remove a root (local-only) |
| GET | `/api/library/comics/paths/storage-status`, `/api/library/photos/paths/storage-status` | Stateless storage availability for configured comic/photo roots (`LibraryPathStorageStatusListDTO`) |
| POST | `/api/library/comics/paths/storage-status/check`, `/api/library/photos/paths/storage-status/check` | Fresh storage probe; optional body `{ libraryPathIds?: string[] }` (`LibraryPathStorageStatusListDTO`) |
| POST | `/api/library/comics/scans`, `/api/library/photos/scans` | Queue ZIP/CBZ scan; optional `paths` restricts to configured roots |
| POST | `/api/import/comics` | Copy uploaded archives to default comic root; preserve source and reject overwrite |
| POST | `/api/import/photos` | Upload ZIP/CBZ to default photo root; Beta required; preserve source; no overwrite; queue photo scan |
| GET | `/api/library/comics`, `/api/library/photos` | List books |
| GET | `/api/library/comics/{id}`, `/api/library/photos/{id}` | Book detail (photo detail may include `modelActorMatches`) |
| PATCH / DELETE | `/api/library/photos/{id}` | Photo display title (`title`), favorite (`favorite`), local rating (`ratingSet` / `ratingClear` / `rating` 0–5), or index deletion that preserves the source archive |
| PATCH | `/api/library/photos/books/{photoId}/tags` | Replace personal tags with `{ tags: string[] }` (max 64 tags, each <=64 chars); requires photo Beta; returns updated `PhotoBookDetailDTO` (including `modelActorMatches`) |
| PATCH / DELETE | `/api/library/comics/{id}` | Comic metadata update / delete; `title` writes the display overlay |
| POST | `/api/library/comics/books/{id}/reveal` | Reveal source archive locally |
| GET | `/api/library/comics/books/{id}/pages`, `/api/library/photos/books/{id}/pages` | Ordered page metadata |
| GET | `/api/library/comics/books/{id}/pages/{index}/image`, `/api/library/photos/books/{id}/pages/{index}/image` | Page image |
| GET | `/api/library/comics/books/{id}/pages/{index}/thumbnail`, `/api/library/photos/books/{id}/pages/{index}/thumbnail` | Thumbnail; photos return a JPEG with longest side <=420px and private ETag revalidation |
| GET / PUT / DELETE | `/api/library/comics/books/{id}/progress` | Comic reading progress |
| GET / PUT | `/api/library/comics/books/{id}/preferences` | Comic reading preferences |
| GET / PUT | `/api/library/comics/books/{id}/comment`, `/api/library/photos/books/{id}/comment` | Per-book personal notes (`{ body, updatedAt }`); empty body when none saved; 10000 Unicode scalars; Beta required |
| GET | `/api/library/comics/cache/status` | Independent comic cache usage |
| POST | `/api/library/comics/cache/cleanup` | Delete derived comic cache only (local-only) |

Photo per-book progress/preferences APIs and concrete disk cache cleanup are not implemented; `photoCache.maxBytes` remains reserved. The default photo import target is used by the Add media photo tab. Closing Beta preserves settings, indexes, and archives and stops its watcher. UI configuration is shown only while the matching library is enabled.

#### Book comments

`GET/PUT /api/library/comics/books/{comicId}/comment` and `GET/PUT /api/library/photos/books/{photoId}/comment` store one personal note per book, independent of `library_movie_comments`, requiring the matching Beta flag.

Success: `200 ComicCommentDTO` or `200 PhotoCommentDTO`

```json
{
  "body": "Personal note text",
  "updatedAt": "2026-09-12T12:00:00Z"
}
```

When none is saved, returns empty `body` and empty `updatedAt`. `PUT` trims the body and allows at most 10,000 Unicode scalars. Disabled Beta returns `400 COMIC_LIBRARY_DISABLED` / `PHOTO_LIBRARY_DISABLED`; missing books return `404 COMIC_BOOK_NOT_FOUND` / `PHOTO_BOOK_NOT_FOUND`; over-length bodies return `400 COMMON_BAD_REQUEST`. Deleting a book deletes its note.

#### Book ratings

Movie, comic, and photo detail pages place the rating card below tags in the info column at 250px. Books have no scraped/metadata score, only a local `0–5` half-star rating.

- Comics: `PATCH /api/library/comics/{comicId}` with `ratingSet` / `ratingClear` / `rating`
- Photos: `PATCH /api/library/photos/{photoId}` with the same fields
- Disabled Beta returns `400 COMIC_LIBRARY_DISABLED` / `PHOTO_LIBRARY_DISABLED`
- Missing books return `404 COMIC_BOOK_NOT_FOUND` / `PHOTO_BOOK_NOT_FOUND`
- Out-of-range ratings return `400 COMMON_BAD_REQUEST`

#### Book display titles

List and detail `title` is the display overlay: `COALESCE(NULLIF(TRIM(user_title), ''), title)`. Scanning still updates the source filename `title` without clearing `user_title` (migration `0050_comic_photo_user_title.sql`).

- Comics: `PATCH /api/library/comics/{comicId}` `title` writes `user_title`
- Photos: `PATCH /api/library/photos/{photoId}` accepts the same `title`
- Empty titles are rejected; limit is 500 Unicode scalars (`COMMON_BAD_REQUEST`)
- `translate_title` action accepts `movieId` XOR `comicId` XOR `photoId`; confirmation writes the overlay via `update_comic_title` / `update_photo_title`

#### Photo archive upload (2026-09-11)

`POST /api/import/photos` accepts multipart `files` (ZIP/CBZ) and optional `totalBytes`; uses `defaultPhotoImportLibraryPathId`, returns HTTP `202` with an `import.photos` `TaskDTO` after copying, and reports `completedFiles`, `failedFiles`, `errorItems`, and `scanTaskId` when scanning starts. A `202` response may have `failed` or `partial_failed` status; callers must inspect it. Missing target returns `PHOTO_IMPORT_TARGET_MISSING`, disabled Beta returns `PHOTO_LIBRARY_DISABLED`, and conflicts report `PHOTO_IMPORT_CONFLICT`. Files are copied inside the configured photo root without overwriting existing archives. MCP cannot start photo imports; when photo Beta is enabled, `get_task_status` can read `import.photos`.

#### Book page previews (2026-09-11)

Photo `/thumbnail` derives a `<=420px` JPEG instead of serving the original image. The independent in-process LRU holds at most 32 MiB of thumbnails; source archive size/mtime invalidate entries, and matching `If-None-Match` returns `304` after access checks. Generation is serialized with 32 MiB source-byte and 24M source-pixel limits. Invalid/oversized sources return `422 PHOTO_ARCHIVE_READ_FAILED`; `/image` still serves original bytes. No new API or persistent photo cache table writes are introduced; `photoCache.maxBytes` remains reserved for future disk caching.

The frontend preview grid replaces batches instead of accumulating an entire book: two adaptive rows, 4–20 tiles, viewport-based image loading, and page-number navigation. Photo reveal controls remain hidden because no reveal endpoint is implemented (the backend now supports photo tags, display title, favorite, rating, and index deletion).

### 4.23 Wishlist Integration

#### External browser plugin integration

Both integration routes require `browserPluginEnabled=true` in settings (otherwise `403 BROWSER_PLUGIN_DISABLED`). They do **not** use a Bearer token; the legacy `/api/integrations/wishlist/tokens` management endpoints have been removed. Only these two `POST` routes allow browser extension origins (`chrome-extension://` and `moz-extension://`).

- `POST /api/integrations/wishlist/items`: strict JSON (max 64 KiB, unknown fields rejected) with required `code` and optional `sourceUrl` (HTTP/HTTPS URL without credentials):

```http
POST /api/integrations/wishlist/items
Content-Type: application/json

{"code":"SSIS-001","sourceUrl":"https://javdb.com/v/example"}
```

A durable insert returns `201 {"id":"...","result":"created"}`. Duplicate and already-linked entries return `200` with `result` equal to `existing` or `in_library`. Success means accepted, not that scraping has finished. Unknown fields or invalid codes return `400 WISHLIST_INVALID_INPUT`, and more than 60 submissions per client IP per minute return `429 COMMON_RATE_LIMITED` (`Retry-After: 60`). Retry is idempotent and re-adding does not undo user completion.

- `POST /api/integrations/wishlist/status`: strict JSON `{ "codes": string[] }` (1–100 codes). Returns `200 WishlistStatusDTO` (`Cache-Control: no-store`) with `{ "statusMap": { "<code>": { "added": boolean } } }`. Uses wishlist identity aliases; deleted items are reported as not added.

#### Application routes

These use the ordinary application HTTP API boundary:

| Method | Path | Behavior |
| --- | --- | --- |
| GET | `/api/wishlist/items` | `status`, `q`, `cursor`, `limit`; returns `items`, `total`, `pendingCount`, `nextCursor` |
| GET | `/api/wishlist/items/{id}` | Metadata, enrichment state, assets, note, completion, `sourceUrl`, and linked movie IDs |
| GET | `/api/wishlist/items/{id}/playback` | On-demand fixed-site availability check (`Jable`, `MISSAV`; 8s timeout via configured proxy, max 3 same-host HTTPS redirects, `Cache-Control: no-store`); returns `{ results: [{ site, status: "available" \| "missing" \| "blocked" \| "unknown", url? }] }` |
| PATCH | `/api/wishlist/items/{id}` | Required `version`, optional `code`, `note`, `completed`; conflict `409` |
| DELETE | `/api/wishlist/items/{id}` | Removes wish only; `204` |
| POST | `/api/wishlist/items/{id}/refresh` | Merge/enqueue enrichment; `202` |
| PUT | `/api/wishlist/items/{id}/library-links` | `{ "movieId": "...", "excluded": false }`; manual confirmation or exclusion; `204` |
| GET | `/api/wishlist/items/{id}/assets/{assetId}` | Local image; `thumbnail=1` for derivative |

### 4.24 Offline Path Migration CLI

Path migration is not an HTTP API and is never executed from a running Settings screen. When drive letters, mount points, or library roots change, fully exit Curated and run the maintenance CLI from `backend/` (add `-config <path>` for a custom database config). `plan` acquires the same `<databasePath>.runtime.lock` as normal runtime and reads the database without running schema migrations or writes:

```powershell
go run ./cmd/curated `
  -maintenance path-migrate-plan `
  -path-from D:\Media `
  -path-to E:\Media
```

`apply` requires an applicable plan, a non-existent `.curated-backup` destination, and explicit confirmation:

```powershell
go run ./cmd/curated `
  -maintenance path-migrate-apply `
  -path-from D:\Media `
  -path-to E:\Media `
  -backup-path D:\Backups\before-path-migration.curated-backup `
  -confirm-path-migration
```

Behavior and safety boundaries:

- Source/target must be absolute Windows drive, UNC, or Unix paths; relative paths, `..`, equivalent prefixes, and targets nested inside the source prefix are rejected.
- Windows comparison ignores drive/segment casing and unifies `/` and `\`; Unix stays case-sensitive. Matching respects segment boundaries (`D:\Media` does not match `D:\Media2`).
- Supports cross-platform mappings such as Windows → Unix. Targets that cannot be checked on the current OS default to `unchecked` and block `apply` unless `-allow-missing-paths` is explicitly set. `wrong-type`, I/O errors, and uniqueness conflicts always block `apply`.
- Only allowlisted columns are touched: `library_paths.path`, `movies.location`, `scan_items.path`, `media_assets.local_path`, `actors.avatar_local_path`, `library_path_storage_bindings.root_path`, and `app_update_status.downloaded_file_path`. Free text, URLs, and historical audit JSON are never rewritten.
- Matching `library_path_storage_bindings` rows are deleted rather than migrating old volume identities; Curated re-probes and rebinds on next startup.
- `apply` creates and verifies the pre-migration backup via `VACUUM INTO`, then re-plans, updates allowlisted columns, runs `quick_check` / `foreign_key_check`, and records `path_migration_audits` inside one SQLite transaction. Any failure rolls back the entire transaction.

When `plan` reads the database successfully, it writes structured JSON to stdout (`plan.columns` with `affectedRows`, `emptyRows`, `outsidePrefixRows`, `invalidStoredPaths`, `missingTargets`, `uncheckedTargets`, `targetErrors`, `conflicts`, and up to 5 samples, plus summary, `errors`, `warnings`, and `canApply`). When `canApply=false`, the CLI exits non-zero after writing the plan. If `apply`'s in-transaction re-plan is blocked, it prints that structured result and the created backup path; argument/confirmation/lock/I/O errors go to stderr. Successful `apply` also returns the verified backup manifest/verification, `appliedRows`, `auditId`, `appliedAt`, and the full apply plan.

## 5. DTO Quick Reference

Common DTOs for derivative clients. Authoritative field definitions live in `backend/internal/contracts/contracts.go` and `src/api/types.ts`.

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
    // Persisted chunk ranges sorted by index ascending so resuming clients can skip them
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

`previewId` and `items[]`. Each item has `source`, optional `target` (relative path), `status`, optional image counts `images` and `unresolved`, and optional `subtitleWarning`. Preview statuses are `ready`, `relink`, `unknown` and `blocked`. Apply changes actionable items to `moved`, `linked`, `retained` (path updated, source remains) or `failed`.

## 6. Complete Route Table

This table maps 1:1 to all **235** routes currently registered across `backend/internal/server/server.go`, `wishlist_handlers.go`, `subtitle_handlers.go`, and `task_center_handlers.go` (`POST/DELETE /api/mcp` corresponds to one method-agnostic `HandleFunc("/api/mcp")` registration).

| Method | Path | Response |
| --- | --- | --- |
| `GET` | `/api/health` | `HealthDTO` (includes `canManageLibraryPaths`, `buildStamp`) |
| `GET` | `/api/server-info` | `ServerInfoDTO` |
| `GET` | `/discovery/description.xml` | `application/xml` UPnP device description (`404` when discovery disabled or loopback) |
| `GET` | `/api/auth/status` | `AuthStatusDTO` (compatibility stub, always unlocked) |
| `GET` | `/api/connected-clients` | `ConnectedClientsDTO` (local only) |
| `GET` | `/api/events` | SSE `TaskEventDTO` stream |
| `GET` | `/api/dev/performance` | `DevPerformanceSummaryDTO` |
| `GET` | `/api/app-update/status` | `AppUpdateStatusDTO` |
| `POST` | `/api/app-update/check` | `AppUpdateStatusDTO` |
| `POST` | `/api/app-update/download` | `AppUpdateStatusDTO` (local only) |
| `POST` | `/api/app-update/install` | `AppUpdateStatusDTO` (local only) |
| `DELETE` | `/api/app-update/downloaded-installer` | `AppUpdateStatusDTO` (local only) |
| `GET` | `/api/maintenance/migration/jobs/{id}` | Background migration job (local only) |
| `GET` | `/api/maintenance/migration` | `portable.Result` (local only) |
| `POST` | `/api/maintenance/migration/{action}` | `portable.Result` or `202` async job (local only; actions: `inventory`/`export`/`inspect`/`check`/`prepare`/`activate`/`rollback`/`cancel`/`reconnect`) |
| `GET` | `/api/maintenance/backups/latest` | `BackupFileSelectionDTO` (local only) |
| `POST` | `/api/maintenance/backups/inspect-file` | `BackupFileInspectionDTO` (local only; multipart max 8 GiB) |
| `POST` | `/api/maintenance/backups` | `BackupManifestDTO` (local only) |
| `POST` | `/api/maintenance/backups/verify` | `BackupVerificationDTO` (local only) |
| `POST` | `/api/maintenance/backups/preflight` | `BackupRestorePreflightDTO` (local only) |
| `POST` | `/api/library/health/scan` | `LibraryHealthReportDTO` (local only) |
| `POST` | `/api/library/health/repairs` | `LibraryHealthRepairDTO` (local only) |
| `GET` | `/api/library/health/repairs/{repairId}` | `LibraryHealthRepairDTO` (local only) |
| `POST` | `/api/library/health/actions` | `TaskDTO` (local only) |
| `GET` | `/api/metadata/scrape-batches` | `MetadataScrapeBatchListDTO` |
| `GET` | `/api/metadata/scrape-batches/{batchId}` | `MetadataScrapeBatchDetailDTO` |
| `POST` | `/api/metadata/scrape-batches/{batchId}/revert` | Batch / partial revert result (local only) |
| `GET` | `/api/maintenance/file-recovery/candidates` | `FileRecoverySnapshotDTO` |
| `POST` | `/api/maintenance/file-recovery/candidates/{candidateId}/confirm` | Confirm relink (local only) |
| `POST` | `/api/maintenance/file-recovery/candidates/{candidateId}/reject` | Reject candidate (local only) |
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
| `GET` | `/api/ai/tag-organizations/{jobId}/{operation}` | `{ items: TagOrganizationItemDTO[] }` (operation: `items`) |
| `POST` | `/api/ai/tag-organizations/{jobId}/{operation}` | `TagOrganizationJobDTO` or `TagOrganizationUndoDTO` (operation: `cancel`/`retry`/`undo`) |
| `GET` | `/api/ai/book-organizations` | `{ jobs: BookOrganizationJob[] }` |
| `GET` | `/api/ai/book-organizations/stats` | `BookOrganizationStatsDTO` |
| `GET` | `/api/ai/book-organizations/issues` | `{ items: BookOrganizationIssueDTO[] }` |
| `POST` | `/api/ai/book-organizations` | `202 BookOrganizationJob` (local only) |
| `GET` | `/api/ai/book-organizations/{jobId}/items` | `{ items: BookOrganizationItem[] }` |
| `POST` | `/api/ai/book-organizations/{jobId}/{operation}` | `BookOrganizationJob` (local only; operation: `cancel`/`retry`/`review`) |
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
| `PUT` | `/api/insights/captures/recommendations` | `{ enabled: boolean }` (local only) |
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
| `POST` | `/api/library/movies/{movieId}/field-protection` | `MovieDetailDTO` (local only) |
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
| `PATCH` | `/api/settings` | `SettingsDTO` (local only) |
| `POST` | `/api/settings/logs/reveal` | `204` (local only) |
| `POST` | `/api/import/movies` | `TaskDTO` |
| `POST` | `/api/import/movies/code-check` | `ImportMovieCodeCheckDTO` |
| `POST` | `/api/import/movies/uploads` | `MovieImportUploadDTO` |
| `GET` | `/api/import/movies/uploads/{uploadId}` | `MovieImportUploadDTO` |
| `DELETE` | `/api/import/movies/uploads/{uploadId}` | `204` |
| `PUT` | `/api/import/movies/uploads/{uploadId}/files/{fileId}/chunks/{chunkIndex}` | `MovieImportUploadDTO` or `204` with `?ack=minimal` |
| `POST` | `/api/import/movies/uploads/{uploadId}/commit` | `TaskDTO` |
| `POST` | `/api/import/comics` | `202 TaskDTO` |
| `POST` | `/api/import/photos` | `202 TaskDTO` |
| `POST` | `/api/library/paths` | `AddLibraryPathResponse` (local only) |
| `GET` | `/api/library/paths/storage-status` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/paths/storage-status/check` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/transfers` | `TransferReport[]` (local only) |
| `POST` | `/api/library/paths/{id}/directory-repair` | `DirectoryRepairReport` (local only) |
| `POST` | `/api/library/paths/{id}/reveal` | `204` (local only) |
| `POST` | `/api/library/paths/{id}/storage-binding/rebind` | `LibraryPathStorageStatusDTO` (local only) |
| `PATCH` | `/api/library/paths/{id}` | `LibraryPathDTO` (local only) |
| `DELETE` | `/api/library/paths/{id}` | `204` (local only) |
| `POST` | `/api/scans` | `TaskDTO` |
| `GET` | `/api/library/comics/paths` | `ComicLibraryPathDTO[]` |
| `GET` | `/api/library/comics/paths/storage-status` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/comics/paths/storage-status/check` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/comics/paths` | `AddComicLibraryPathResponse` (local only) |
| `PATCH` | `/api/library/comics/paths/{id}` | `ComicLibraryPathDTO` (local only) |
| `DELETE` | `/api/library/comics/paths/{id}` | `204` (local only) |
| `GET` | `/api/library/photos/paths` | `PhotoLibraryPathDTO[]` |
| `GET` | `/api/library/photos/paths/storage-status` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/photos/paths/storage-status/check` | `LibraryPathStorageStatusListDTO` |
| `POST` | `/api/library/photos/paths` | `AddPhotoLibraryPathResponse` (local only) |
| `PATCH` | `/api/library/photos/paths/{id}` | `PhotoLibraryPathDTO` (local only) |
| `DELETE` | `/api/library/photos/paths/{id}` | `204` (local only) |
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
| `GET` | `/api/library/photos/books/{photoId}/pages/{pageIndex}/thumbnail` | JPEG image (`<=420px`, ETag/304) |
| `POST` | `/api/library/comics/scans` | `202 TaskDTO` |
| `GET` | `/api/library/comics/cache/status` | `ComicCacheStatusDTO` |
| `POST` | `/api/library/comics/cache/cleanup` | `ComicCacheStatusDTO` (local only) |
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
| `POST` | `/api/providers/ping` | `ProviderHealthDTO` (local only) |
| `POST` | `/api/providers/ping-all` | `PingAllProvidersResponse` (local only) |
| `POST` | `/api/proxy/ping-javbus` | `ProxyJavBusPingResponse` (local only) |
| `POST` | `/api/proxy/ping-google` | `ProxyJavBusPingResponse` (local only) |
| `POST` | `/api/subtitles/provider/key` | `{ apiKey: string }` (local only, `no-store`) |
| `GET` | `/api/library/movies/{movieId}/subtitle-audio-tracks` | `SubtitleAudioTrack[]` |
| `POST` | `/api/subtitles/provider/test` | `{ ok, uploadPolicyVerified }` (local only) |
| `GET` | `/api/subtitles/settings` | `SubtitleSettings` |
| `POST` | `/api/library/movies/{movieId}/subtitle-jobs` | `202 SubtitleJob` (local only) |
| `GET` | `/api/library/movies/{movieId}/subtitle-jobs` | `SubtitleJob[]` |
| `GET` | `/api/subtitle-jobs` | `SubtitleJob[]` |
| `GET` | `/api/library/movies/{movieId}/subtitles` | `SubtitleAsset[]` |
| `GET` | `/api/subtitle-jobs/{jobId}` | `SubtitleJob` |
| `POST` | `/api/subtitle-jobs/{jobId}/{action}` | `SubtitleJob` (local only; actions: `cancel`/`retry`/`restart`) |
| `GET` | `/api/subtitles/{assetId}/content` | UTF-8 subtitle/text body |
| `POST` | `/api/subtitles/{assetId}/reveal` | `{ ok: true }` (local only) |
| `GET` | `/api/task-center/summary` | `TaskCenterSummary` |
| `GET` | `/api/task-center/tasks` | `TaskCenterPage` |
| `GET` | `/api/task-center/tasks/{taskKey}` | `TaskCenterTask` |
| `POST` | `/api/ai/provider/models` | `AIModelsResponse` (local only) |
| `POST` | `/api/ai/provider/test` | `AIProviderTestResponse` (local only) |
| `POST` | `/api/ai/actions/{name}` | `AIActionPreviewDTO` |
| `POST` | `/api/ai/confirm` | `AIToolApplyDTO` |
| `GET` | `/api/ai/settings` | `AIGovernanceDTO` |
| `PATCH` | `/api/ai/settings` | `AIGovernanceDTO` (local only) |
| `GET` | `/api/ai/usage` | `AIReportDTO` (local only) |
| `GET` | `/api/ai/audit` | `AIAuditPageDTO` (local only) |
| `POST` | `/api/ai/cleanup` | `AICleanupDTO` (local only) |
| `GET` | `/api/ai/mcp/settings` | `MCPSettingsDTO` |
| `PATCH` | `/api/ai/mcp/settings` | `MCPSettingsDTO` (local only) |
| `POST` | `/api/ai/mcp/token/rotate` | `MCPSettingsDTO` (local only, once includes `issuedToken`) |
| `DELETE` | `/api/ai/mcp/token` | `MCPSettingsDTO` (local only) |
| `GET` | `/api/ai/mcp/snapshots` | `MCPSnapshotBatchListDTO` |
| `GET` | `/api/ai/mcp/snapshots/{batchId}` | `MCPSnapshotBatchDetailDTO` |
| `POST` | `/api/ai/mcp/snapshots/{batchId}/revert` | `MCPSnapshotRevertResultDTO` (local only) |
| `POST` | `/api/ai/mcp/snapshots/entries/{entryId}/revert` | `MCPSnapshotRevertResultDTO` (local only) |
| `POST/DELETE` | `/api/mcp` | MCP Streamable HTTP (JSON-RPC 2.0, Bearer Token auth) |
| `POST` | `/api/integrations/wishlist/items` | `201 { id, result: "created" }` or `200 { id, result: "existing" \| "in_library" }` (requires `browserPluginEnabled=true`) |
| `POST` | `/api/integrations/wishlist/status` | `WishlistStatusDTO` (requires `browserPluginEnabled=true`) |
| `GET` | `/api/wishlist/items` | `WishlistPageDTO` |
| `GET` | `/api/wishlist/items/{id}` | `WishlistItemDTO` |
| `GET` | `/api/wishlist/items/{id}/playback` | `{ results: [{ site, status, url? }] }` |
| `PATCH` | `/api/wishlist/items/{id}` | `WishlistItemDTO` |
| `DELETE` | `/api/wishlist/items/{id}` | `204` |
| `POST` | `/api/wishlist/items/{id}/refresh` | `202` |
| `PUT` | `/api/wishlist/items/{id}/library-links` | `204` |
| `GET` | `/api/wishlist/items/{id}/assets/{assetId}` | local image |

## 7. Maintenance Rules

When maintaining or adding HTTP APIs, update these together:

1. `backend/internal/server/server.go` or the corresponding handler file.
2. DTOs, error codes, and comments in `backend/internal/contracts/contracts.go` (and matching sub-package contract files).
3. `src/api/types.ts` and `src/api/endpoints.ts`.
4. **Both** `API.md` (English) and `API.zh-CN.md` (Simplified Chinese), keeping their `1`–`7` section structure, Endpoint Reference, DTO Quick Reference, and Complete Route Table in sync.
5. Per repository rules, sync `.cursor/rules/project-facts.mdc`, `README.md`, `README.zh-CN.md`, `CLAUDE.md`, `docs/guide.md`, and relevant reference docs when public endpoints or behavior change.

Compatibility guidelines:

- Prefer optional fields for additions so older clients can ignore them.
- Confirm frontend, Android, desktop shell, and script support before changing enum values.
- Do not wrap media endpoints in a JSON envelope.
- Do not add a JSON body to `204 No Content` endpoints without updating all clients.
- Return `202 TaskDTO` for long-running work rather than holding open HTTP connections.
- Reuse existing error codes when possible; add new stable codes only when callers need to distinguish them.
- Land new query/body fields simultaneously in handlers, Go DTOs, TS types, and both API guides.
