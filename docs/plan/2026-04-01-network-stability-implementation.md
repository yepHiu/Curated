# 中国大陆网络环境下的刮削稳定性优化实施记录

## 本轮已落地

- 同源演员头像链路
  - 新增演员头像本地缓存字段与迁移：`avatar_local_path`、`avatar_last_http_status`、`avatar_last_error`、`avatar_last_fetched_at`
  - 演员资料刮削成功后，后端异步下载头像到缓存目录
  - 新增同源接口：`GET /api/library/actors/{name}/asset/avatar`
  - 演员资料和演员列表 DTO 增加本地头像状态字段，后端优先把 `avatarUrl` 改写为同源地址
- 预览图后端兜底
  - 预览图本地存在时继续优先走 `/api/library/movies/{movieId}/asset/preview/{index}`
  - 本地缺失但存在 `source_url` 时，后端会带 `Referer` 兜底拉取并转发
- 资源元数据增强
  - `media_assets` 新增 `source_provider`、`referer_url`、`last_http_status`、`last_error`、`last_fetched_at`
  - 刮削写库时把 provider / referer 一并保存，便于后续诊断热链、反爬与重试
- Provider 调度与健康缓存基础版
  - 新增设置字段：`metadataMovieStrategy`
  - 当前支持：`auto-global`、`auto-cn-friendly`、`custom-chain`、`specified`
  - `auto-cn-friendly` 会优先使用较适合大陆环境的一组 provider 顺序
  - Metatube 运行时维护 provider 健康状态：连续失败次数、平均延迟、冷却截止时间、错误分类
- 错误分类补强
  - 任务 DTO 新增：`errorCategory`、`provider`
  - Provider 健康 DTO 新增：`errorCategory`、`cooldownUntil`、`consecutiveFailures`、`avgLatencyMs`
  - 当前已覆盖的机器可读分类：
    - `dns_failure`
    - `connect_timeout`
    - `tls_failure`
    - `region_restricted`
    - `hotlink_denied`
    - `provider_empty_result`
    - `provider_invalid_content`
    - `parser_failed`
- 资源真实性检查
  - 头像/图片下载要求 `Content-Type` 为图片
  - 超小响应会被拒绝写入，避免把验证页、空壳页、脏数据当成正常图片缓存

## 本轮验证

- 前端类型检查通过：`pnpm typecheck`
- 后端核心包测试通过：
  - `go test ./internal/assets ./internal/storage ./internal/server ./internal/app ./internal/scraper/metatube`

## 本轮未完成

- 设置页还没有完整展示新的 provider 策略文案、冷却状态和大陆友好说明
- 任务详情页还没有把 providerAttempts / skippedProviders / assetFailures 系统化展示出来
- 预览图兜底当前是后端转发，不会自动回填落盘
- 反爬真实性判断目前先做了通用网络/图片层拦截，尚未对 FANZA / JavBus / FC2 / Gfriends 写完整站点级结构探针

## 下一步建议

- 在设置页加入“大陆友好模式”显式开关与推荐说明
- 增加 provider 诊断 API，把搜索可达、详情可达、图片可达拆开
- 为关键 provider 增加页面关键词/DOM 探针，识别登录页、验证页、区域限制页
- 把预览图兜底成功后的资源回填到本地缓存，减少重复跨境请求

## Server 出站代理模式（2026-11-24）

设置 → 网络 → 出站 HTTP 代理提供「系统代理」「手动配置」「不使用代理」。选择后点击「保存代理设置」；系统/手动模式保存后会测试连通性，也可单独测试 Google / JavBus。设置影响 Server 的刮削、图片下载、AI 请求及更新检查，与 Desktop 的本机代理设置独立。需要升级 Server 与前端；保存后后续请求生效，已建立的下载或流式连接继续使用原连接。

- 系统代理：读取运行 Server 的账户，而不是浏览器或远程 Desktop 所在机器。Windows 使用 Internet Options，支持 HTTP/HTTPS 分协议地址、SOCKS、绕过列表、PAC 与 WPAD；未配置代理时直连，显式 PAC 解析失败时报告错误，不自动绕过。作为服务运行时应配置服务账户的代理。
- macOS 系统模式读取活动网络服务的 HTTP/HTTPS/SOCKS 与绕过设置；自动配置脚本/自动发现暂不支持，会明确报错，可改用手动配置。
- Linux 等无统一桌面代理接口的平台使用 Server 启动时的 HTTP_PROXY / HTTPS_PROXY / ALL_PROXY / NO_PROXY（含小写形式）；修改启动环境后需重启 Server。系统模式没有配置代理时直连。
- 手动配置：填写 HTTP 或 SOCKS5 地址、端口和可选认证。模式不借用系统代理；不使用代理模式直接连接。回环地址保持直连。
- 旧配置未包含 mode 时，enabled=true 对应手动配置，false/缺省对应直连；升级不会自行开启系统代理。新配置以 mode 为准，enabled 继续返回给旧客户端。切换到系统/直连并保存会移除手动地址和认证字段。

现有 GET/PATCH /api/settings 与 POST /api/proxy/ping-google、/api/proxy/ping-javbus 的 proxy 对象增加可选 mode（system/manual/direct）；不新增公共端点。远程连接继续只读展示 Server 范围设置，不允许更改或探测服务器出站代理。

为兼容会缓存 Go 环境代理的 MetaTube SDK，Server 在进程内部启动仅回环监听、随机端口、随机认证的 HTTP/CONNECT 转接；环境代理只指向这一稳定入口，再按当前模式解析目的地址。不改写操作系统代理；更新检查与自有客户端直接使用同一动态解析策略。旧启动重复写回代理配置的补丁已移除。图片下载在系统模式返回直连时仍保留 DNS/IP 校验。

### 2026-11-24 验证

- `go test ./internal/proxyenv ./internal/config ./internal/appupdate ./internal/server ./internal/app ./internal/wishlistassets` 分批通过；覆盖旧配置、保存恢复、非法模式拒绝、草稿不污染当前配置、更新客户端动态切换、SDK 转接/认证/CONNECT、系统直连与代理分流。Windows 本机 Internet Options 只读调用及 WinHTTP 执行本地 PAC（PROXY / DIRECT）通过。
- `go build ./...` 通过；proxyenv 的 darwin/arm64、linux/amd64 CGO-disabled 交叉编译通过，未在这些系统实机运行。
- 前端 SettingsPage / SettingsNetworkSection 共 25 项测试通过，定向 ESLint、`pnpm typecheck`、`pnpm build` 通过。构建报告首屏 raw/gzip 两项基线体积提醒；本次未新增前端依赖，未修改基线。
- Playwright 在独立 Mock 端口 5199 验证模式选择、系统模式保存、手动缺端口校验及填入端口后的保存；390×844 截图核对通过。未修改正在运行的 Server 的代理设置。
- 额外的 `go test -race` 未完成：本机默认关闭 CGO，启用后 cgo 编译器 exit status 2；普通测试与构建通过不代表竞态检测通过。
