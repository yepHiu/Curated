# 服务端日志默认目录与本机访问

用户要求日志目录交由应用管理，设置页提供本机 Desktop 打开入口，服务端策略只允许本机配置；前端日志设置保持原样。

## 已实现

- 配置加载统一采用应用默认日志目录，兼容但忽略旧 `logDir`；保存策略清除此库配置键，不搬移或删除旧文件。
- 移除绝对路径输入和选择目录控件。本机 Desktop 显示打开按钮；本机 Web 仍可改保留时间、日志等级。加载未完成时禁用服务端操作。
- 新增无路径参数的 `POST /api/settings/logs/reveal`；Server 自己创建/打开默认目录，沿用直接 loopback 权限，拒绝远端、转发和远端 Origin。
- 前端日志设置及默认值不变。保留时间、等级仍在 Server 重启后生效。

## 验证范围

组件测试覆盖本机 Desktop 打开/失败重试、本机 Web、远端 Desktop、策略保存不提交目录。Go 测试覆盖主/库配置中的旧路径忽略、保存时清除旧键、远端策略拒绝、打开目录接口权限与系统打开失败。正式构建的默认目录另以 release tag 配置测试验证。实际文件管理器弹窗需启动新版 Server 后验收。

## 验证结果

- 日志组件与 Web 服务测试：52 项通过。
- `go test ./internal/config ./internal/app ./internal/server` 通过。
- `go test -tags release ./internal/config` 通过。
- 本次前端文件 ESLint 通过。
- `pnpm build` 通过（含全量 TypeScript 检查，体积报告 0 项提醒/超限）。
- 未启动新版 Server 操作真实系统文件管理器，未执行跨端显示缩放套件。

## 业务操作追踪

2026-12-17 更新。沿用 Server 的 Zap、日志目录、按日轮转和等级设置。此次没有新增数据库表或配置项。目标是让开发者从一条请求或后台任务定位到实际操作、影响范围和失败阶段。

### 如何读一次扫描

下面是简化示例，所有编号均为占位符。查找时按 ID 关联，多个任务可以交错执行。

| 日志事件 | 关键字段示例 | 能确认的事实 |
| --- | --- | --- |
| `task.created` | `requestId=R taskId=S taskType=scan.library` | 请求 R 创建扫描 S |
| `http_access` | `requestId=R status=202` | HTTP 已受理 |
| `scan.movie.indexed` | `taskId=S movieId=M status=updated reason=file_added` | 已将新文件登记到已有影片 M |
| `scan.library completed` | `taskId=S updated=1 skipped=2 skipReasons={"already_indexed":2}` | 扫描还遇到两条已有索引 |
| `task.created` | `parentScanTaskId=S taskId=T taskType=scrape.movie` | 扫描派生刮削任务 T |
| `scrape.movie.failed` | `taskId=T stage=save_metadata` | 元数据保存失败，影片文件已登记 |

同一阶段的进度更新不重复写任务日志。任务创建和终态默认可见，进入运行态用 `debug`。失败和部分失败用 `warn`。任务事件反映内存状态，具体写入以业务事件为准。后台定时或目录监听任务没有 HTTP 请求编号。请求标识只在创建时关联到任务，任务执行不保留 HTTP 上下文。

### 已覆盖的写入与边界

- 影片偏好和设置只记本次写入的字段名，不记录值，也不推断字段旧值。回收站区分已经在回收站、移入与恢复。移除影片目录记录解除绑定的文件数、清除和保留的影片数。漫画和写真目录记录添加或解除绑定。
- 演员合并提交后记录来源与目标内部 ID、合并前后影片关联数、重复数量、受影响画面数和审计编号。备份验证看 `valid`，恢复预检看 `canRestore`，二者都可能在 HTTP 成功时为假。
- 既有库升级逐个记录脚本开始与提交。新库默认只记汇总，无待执行脚本时汇总在 `debug`。姓名规范化和反馈去重有实际写入时分别报告数量。失败包含阶段、已提交脚本数和可用的 SQLite 错误码。后续检查失败不会撤销已经提交的脚本。
- 离线路径迁移的 `path_migration.planned` 是预估，`path_migration.committed` 才报告事务实际处理的迁移项数及分列统计。提交后完整性检查失败可通过 `stage=post_commit_integrity` 识别。维护命令写日志文件和标准错误，标准输出只供 JSON 使用。stdio 和 both 模式同样隔离协议输出。
- 日志用于故障定位，受保留时间和等级限制。未对每个业务模块、每条 SQL 或用户内容做全量记录。事件不序列化完整的任务元数据、配置值、备份清单或路径迁移样例。影片 ID 可能包含媒体编号，旧日志仍可能含路径、地址和错误详情，外发前需脱敏。

### 验证

在 `backend/` 运行 `go test ./...`、`go vet ./...` 和 `go test -race ./internal/tasks ./internal/logging`。用临时目录、独立 SQLite 和随机本机端口实测 HTTP 请求到扫描跳过原因的文件日志关联，并分别验证 stdio 健康检查和备份创建的 JSON 输出。迁移测试覆盖部分脚本成功后失败、备份失败未执行迁移、成功提交与审计编号一致。测试数据均为合成数据。
