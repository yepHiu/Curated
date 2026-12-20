# Curated Data Longevity 实施计划

日期：2026-07-20
状态：verified（原 Milestone C）。新增的跨主机迁移切片为 proposed。
关联需求：REQ-0014～REQ-0018、REQ-0076
上位计划：`docs/plan/2026-07-19-project-feature-quality-audit.md`

## 执行进度

| 切片 | 状态 | 证据 |
|---|---|---|
| C1 备份核心与离线 CLI | verified | `bd2e9b59`、`4d0fd1f0`；storage / backup / maintenance / cmd 测试与全量 Go test/vet 通过 |
| C2 Settings Maintenance | verified | `e7958490`；受 PIN 保护的 create / verify / preflight API、Web/Mock service contract、三语 Settings UI、目标 Vitest、全量 167/684 Vitest、4/28 Electron、4 项 Chromium e2e、typecheck/lint/build 与全量 Go test/vet 均通过 |
| C3 路径迁移 CLI | verified | `1d9b2070`；只读 plan、7 列白名单、Windows/UNC/Unix 与跨平台映射、目标/冲突检查、迁移前已验证备份、单事务 apply + audit、binding reset、目标/全量 Go test/vet 与真实临时 SQLite CLI 演练通过 |
| C4 上传 session 持久化 | verified | `3e77766e`；SQLite session/file/chunk ledger、重启恢复、提交中断协调、24h sliding TTL、审计 janitor、离线目标延迟与全量 Go/前端/Electron/e2e/build 门禁通过 |
| C5 Library Health / 修复队列 | verified | `19056f99`、`24b9fceb`、`2348c566`、`01f1ffd6`、`dd6b4bea`、`f34073b2`、`dd42c0f2`、`827b851d`；只读离线安全扫描、稳定 finding、持久化有界修复、确认式审计清理、三语 UI、浏览器 QA、全量门禁与 Bundle hard budget 通过 |

## 1. 目标与边界

Milestone C 的完成条件不是“增加几个维护按钮”，而是证明以下长期数据承诺成立：

1. 用户能够为运行中的 SQLite 创建一致备份，并验证备份未损坏、未缺文件、迁移版本可识别。
2. 恢复前能够看到兼容性、目标路径、覆盖与回滚风险；真正替换 SQLite 只允许在 HTTP/Electron 业务服务启动前执行。
3. 库根或挂载路径变化时，可以先 dry-run，再在事务内迁移已存路径，并保留可审计结果。
4. 大文件上传 session 在后端重启后仍可恢复；过期或孤立 staging 有统一 janitor，而不是静默堆积。
5. Library Health 能集中展示数据库、存储、源文件、资源、导入残留和元数据失败，并通过任务化修复队列执行安全行动。

默认备份不包含媒体源文件。第一版备份范围是 SQLite 与存在时的 `library-config.cfg`；媒体资产范围在 manifest 中显式标为未包含，后续再增加可选用户资产范围。

## 2. 备份格式与恢复安全

备份文件扩展名使用 `.curated-backup`，内部为 ZIP：

```text
manifest.json
database/curated.db
config/library-config.cfg   # 原文件存在时
```

`manifest.json` 至少记录：格式版本、创建时间、Curated build/channel、SQLite schema migration 列表、每个条目的相对路径、字节数和 SHA-256，以及媒体/用户资产是否包含。

创建数据库快照使用 SQLite `VACUUM INTO`，不得在有写入活动时直接复制数据库文件。验证必须同时完成：

- ZIP 路径和条目唯一性检查，拒绝绝对路径与 `..`；
- manifest schema 与必需条目检查；
- 大小与 SHA-256 检查；
- 临时打开备份数据库并执行 `PRAGMA quick_check`；
- 执行 `PRAGMA foreign_key_check`；
- 读取 `schema_migrations` 并与 manifest 一致性比较。

恢复流程先做 preflight。preflight 不写目标，返回备份验证结果、目标是否存在、所需字节数、迁移版本差异和警告。真正恢复必须离线执行，并遵循：同目录临时文件 → 当前文件回滚副本 → 原子替换 → 重新验证；任何失败都尽可能恢复旧文件。

## 3. 实施切片

### C1：备份核心与离线 CLI

- `internal/storage` 增加一致 SQLite snapshot 能力。
- 新增聚焦的 `internal/backup` 包，负责 package create / verify / preflight / restore。
- `cmd/curated` 只解析维护参数，把执行委托给内部维护 runner。
- CLI 支持 create、verify、preflight、restore；restore 需要显式确认参数。
- 使用临时目录测试篡改 checksum、损坏 DB、路径穿越、版本不一致和恢复回滚。

### C2：Settings Maintenance

- 增加受 PIN 保护的 create / verify / preflight API；不增加在线替换数据库端点。
- Electron 目录选择只用于选择备份位置，不扩大 preload 业务能力。
- Settings 展示备份范围、时间、大小、schema、校验结果和“恢复需重启到维护模式”的明确提示。

### C3：路径迁移 CLI

- 枚举所有存储绝对路径的表/列，建立白名单，不对任意文本字段做字符串替换。
- `dry-run` 输出每个表的影响数量、样例、冲突、越界与不存在目标。
- `apply` 在单事务中执行，并把操作摘要写入迁移审计记录或外部结果文件。
- Windows 路径比较处理盘符大小写和分隔符；禁止部分目录名误匹配。

完成结果（2026-07-20）：

- 已实现 `path-migrate-plan` / `path-migrate-apply`，两者均要求 Curated 完全退出并取得运行时数据库锁；plan 不运行 schema migration，也不写数据库。
- 白名单覆盖 `library_paths.path`、`movies.location`、`scan_items.path`、`media_assets.local_path`、`actors.avatar_local_path`、`library_path_storage_bindings.root_path`、`app_update_status.downloaded_file_path`；自由文本、URL 与历史审计不参与替换。
- Windows drive / UNC 比较大小写不敏感并统一分隔符，Unix 保持大小写；按路径段匹配，支持 Windows→Unix，拒绝相对路径、`..`、等价前缀和目标嵌套在源下的危险映射。
- plan 结构化返回各列影响数、空值/越界/非法值、目标 missing/unchecked/error、唯一性冲突、最多 5 个样例、errors/warnings 与 `canApply`；输出顺序稳定。
- apply 要求新备份目标与 `-confirm-path-migration`，先创建并验证迁移前 `.curated-backup`，再于单事务内重新 plan、更新路径、清除旧存储 binding、运行 `quick_check` / `foreign_key_check`、创建并写入 `path_migration_audits`；审计写入失败测试证明全部路径更新回滚。
- missing/unchecked 默认阻止；人工确认跨平台布局后可显式 `-allow-missing-paths`，但 wrong-type、I/O error 和冲突始终不可覆盖。
- 真实临时 SQLite 演练证明 plan 后原路径与 audit count 保持不变；apply 后 3 行更新、binding 清零、审计落库，独立 `backup-verify`、`quick_check` 和 `foreign_key_check` 通过。

### C4：上传 session 持久化

- SQLite 保存 upload、file、chunk 范围、状态、目标根、staging 路径、字节计数与时间戳。
- 每次创建、chunk 落盘、commit/abort 状态转换都以可恢复顺序持久化。
- 启动时重建 session；校验 staging 文件实际大小，不信任仅数据库记录。
- janitor 只清理明确过期、已 abort/commit 或无法恢复且已记录诊断的目录，不扫描和删除任意隐藏目录。

完成结果（2026-07-20）：

- migration `0029_movie_import_upload_sessions.sql` 新增 `movie_import_upload_sessions`、`movie_import_upload_files`、`movie_import_upload_chunks` 与 `movie_import_upload_cleanup_audits`；repository 以事务维护 chunk 去重/重叠约束、文件与会话计数、条件过期、状态转换和 cleanup audit。
- chunk 写入顺序为目标范围写盘、边界校验、`Sync`、`Close`，再写 SQLite chunk row 并更新计数；启动恢复从 chunk 行重新推导 received bytes，不把预分配文件长度当成完成证据。写盘后、记账前退出时，客户端可安全覆盖式重传同一范围。
- 启动恢复 `uploading` / `committing` session、原 task ID、进度和 metadata；提交逐文件记录 committed marker，可继续 staging 尚存的移动，也可识别 final 已移动但 marker 尚未写入的中断窗口。冲突文件不覆盖，无法安全协调的状态标为 `unrecoverable`。
- 目标盘离线时 session 保留并暴露 `recoveryStatus=unavailable`；目标恢复后 GET/PUT/commit 可重新协调。janitor 不在离线时谎报 staging 已移除，恢复在线后才审计清理。
- 默认 active TTL 24h、janitor interval 15m、orphan grace 24h、terminal cleanup delay 1m。janitor 只清理 SQLite 登记的终态/确实过期 session，或严格位于配置库根下且命名为 `.curated-import/upload_<16 lowercase hex>` 的旧孤立目录；symlink、无效命名、新鲜 orphan、任意隐藏目录和最终目标文件均不删除。
- manifest 限制为 2 MiB、最多 10,000 文件，拒绝未知字段、尾随 JSON、重复目标路径、空文件和总量溢出；DTO 同步 `expiresAt`、`recoveryStatus`、`recoveryError` 与 file `state`，并增加 `IMPORT_UPLOAD_PERSIST_FAILED`、`IMPORT_UPLOAD_UNRECOVERABLE`、`IMPORT_UPLOAD_EXPIRED`。
- 验证证据：`go test ./...`、`go vet ./...`、`npx -y pnpm@11.0.0 typecheck`、`lint`、`test`（167 files / 684 tests）、`test:electron`（4 files / 28 tests）、`test:e2e`（4 Chromium tests）、`build`、`build:electron:main` 全部通过。`go test -race` 因本机未启用 CGO 未运行成功，因此不列为通过证据。

### C5：Library Health 与修复队列

- 第一版检测：SQLite quick/foreign-key、异常存储绑定、丢失/不可读/零长度源文件、缺资源、重复、孤儿用户状态、失败刮削与 `.curated-import` 残留。
- 检测与修复分离；默认只读，不在扫描阶段自动删除或覆盖。
- 修复使用现有 task lifecycle，支持重新扫描、重新刮削、清理已确认孤儿和导出诊断。

完成结果（2026-07-20）：

- `POST /api/library/health/scan` 返回 `healthy | attention | critical`、SQLite quick/fk 状态、存储状态、完整分类计数、稳定 finding ID、实体/路径和允许 action。明细可截断但计数完整；空结果稳定编码为 `[]` 而不是 `null`。
- 离线、卷不匹配、路径缺失或权限异常的根只报告根级 finding 并累计 `skippedOfflineFiles`，不把断开的外置盘误报为源文件删除。扫描不修改 staging、元数据或最终影片文件；`.curated-import` 只检查第一层，只有未登记、非 symlink、严格命名的 `upload_<16 lowercase hex>` 才允许自动清理。
- migration `0030_library_health_repairs.sql` 持久化最新 metadata attempt、repair run 和 repair item；`POST /api/library/health/repairs` 只接受重新扫描后仍存在的 `metadata_missing` / `metadata_failed` finding，必须 `confirm:true`，后端最多 100 项、Settings 最多 25 项。每个 `scrape.movie` 子任务与逐项成功/失败持久化；重启把未完成项明确标为 `cancelled / HEALTH_REPAIR_INTERRUPTED`；旧 task 的晚到结果不能覆盖更新 attempt。成功 provider 即使没有简介也不会被 placeholder 误判为缺失。
- migration `0031_library_health_cleanup_audits.sql` 与 `POST /api/library/health/actions` 实现确认式清理。孤儿状态仅限 `playback_progress`、`library_movie_comments`、`library_played_movies`、`playback_daily_watch_time` 白名单并与 audit 同事务；暂存清理重新验证在线配置根、精确 descendant、严格 upload ID、无 session、非 symlink，删除前写 cleanup audit。旧/stale finding 整体拒绝，最终影片文件永不进入候选。
- Settings -> Maintenance 提供只读扫描、语义状态、完整计数、finding/path 明细、JSON 导出、missing/failed 修复确认、孤儿/暂存清理确认、进度和逐项结果；Mock 明确禁用。Playwright Chromium 真实隔离后端 QA 覆盖健康空状态、三类 finding、metadata 确认 Dialog、cleanup 确认/执行/审计、375px 与桌面视口、44px 主按钮、无横向溢出和 0 console error/warning；应用内 Browser runtime 列表为空，按技能故障排查后记录原因并回退 Playwright。
- 运行态 QA 发现并修复两个契约问题：零 finding 不再序列化为 `null`；成功刮削但 provider 无简介时不再误入 `metadata_missing`。确认式暂存清理的实测任务只移除临时目录，最终影片保持存在，task metadata 记录 `status=removed`。
- Library Health 工作台通过异步组件从 Settings chunk 拆出；英文/日文 locale 按需加载并在切换前完成消息注册，翻译型 Select 当前值可即时刷新。最终 `bundle-analysis.json`：首屏 `333469 raw / 120624 gzip`，`index` `80193 / 29668`，`SettingsView` `202497 / 42252`，Library Health chunk `21160 / 4987`，均低于硬预算。
- 最终门禁：`go test ./...`、`go vet ./...`、typecheck、lint、全量 Vitest（168 files / 694 tests）、Electron Vitest（4 files / 28 tests）、Chromium e2e（4/4）、生产 build、`build:electron:main`、PRD lint、PRD 单测与 `git diff --check` 全部通过；未运行未获授权的 `test:display`，也不声称本机未启用 CGO 的 race detector 通过。

## 4. 验证与提交策略

每个切片必须：

- 在 `backend/` 运行目标包测试、`go test ./...` 与 `go vet ./...`；
- 若有前端，运行 typecheck、lint、目标 Vitest、全量 Vitest、e2e 与 build；
- 更新 `API.md`、README 三语版、`CLAUDE.md`、`project-facts.mdc` 和架构 HTML 中受影响的端点与事实；
- 精确暂存并按最小行为单元提交；未经用户明确要求不 push。

Milestone C 最终审计（2026-07-20）：

| 需求 | 结论 | 权威证据 |
|---|---|---|
| REQ-0014 | verified | 一致备份、manifest、校验、preflight、离线原子 restore 与回滚副本；C1/C2 提交和全量门禁 |
| REQ-0015 | verified | 只读 plan、7 列白名单、目标/冲突阻断、已验证备份、单事务 apply/audit、真实临时 SQLite 演练 |
| REQ-0016 | verified | SQLite upload/file/chunk ledger、重启/提交中断恢复、离线延迟、审计 janitor、严格不覆盖/不删最终文件 |
| REQ-0017 | verified | 稳定类别/计数与实体/路径、SQLite/存储/文件/资源/孤儿/staging 只读诊断、离线安全、显式确认与 cleanup audit |
| REQ-0018 | verified | missing/failed 过滤、100/25 上限、parent/child task、逐项持久化、重启中断、成功 metadata 不误入队列、显式确认 |

结论：REQ-0014～REQ-0018 的 acceptance criteria 均有代码、专项测试、运行态 QA 与全量门禁证据，Milestone C / Data Longevity 标记为 `verified`。

<a id="portable-library-migration"></a>

## REQ-0076 带媒体盘换机，离线接回原资料库（2026-12-20）

需求状态已更新为 `in_progress`（P1）。首版已接入本机维护页和 CLI，详见本节末的实现与验证记录。ADR-0004 暂为 proposed，待真实跨平台换机验收。关联 [PRD 台账](../prd/requirements.csv)、[ADR-0004](../reference/adr/2026-12-20-0004-portable-library-migration.md) 和[迁移操作手册](../guide.md#moving-an-existing-movie-library-to-another-server)。

### 用户流程

1. 在 A 选择「准备迁移资料库」，选定随盘带走的媒体根。导出前明确本次迁移的数据库范围。当前备份是整个 Server 的库快照，其他盘的作品也在其中，缺席的盘可以以后再绑定。展示随数据库携带、已经在盘上、需要额外打包和源端已缺失的各类数据及数量。
2. A 生成有快照时间、格式版本和资产清单的迁移包，可保存在媒体硬盘或其他位置。建议为可写媒体根留下可选的库及根目录标识。已有海报、头像、自定义封面、字幕和动态萃取均能据清单定位。媒体原件继续随硬盘移动。
3. B 启动兼容的 Curated Server，用户选择硬盘目录或迁移包。识别库、显示快照日期和根目录映射，逐根验证 B 的可见目录。有两个候选、同标识的克隆盘或文件名大小写歧义时，展示候选并要求确认。只读盘可通过手选根目录接入。Docker 使用容器内挂载路径。
4. 在新数据目录预恢复并核对资产和关系，成功后再切换到新库。B 已有资料库时明确展示目标和备份选项，默认使用独立目标。恢复后在断网状态即可浏览已存资料、打开图片和续播。未连接的根或源端已缺的文件给出清单，保留原记录待补齐。

### 数据范围

| 数据 | 当前能力与新需求 |
|---|---|
| 作品、演员、标签、愿望单、多分片和个人记录 | 复用一致的 SQLite 快照和愿望单资源备份。对账作品和文件 ID、收藏评分、评论、历史和每个文件的进度。静态萃取帧与库存用户封面随数据库带走。 |
| 盘上文件 | 视频、同目录封面、NFO、字幕及受管 `sub` 成品按媒体根和相对路径复用。迁移本身只核验与绑定，无需复制整盘或向来源站重刮。 |
| 盘外资产 | 按已登记引用收集外置海报/预览图、演员头像、动态萃取和托管字幕等。人工另存且系统没有引用的文件由用户指定。包内验证或指向随盘原件，源端已经缺失的逐项报告。可再生成的缓存单列。 |
| 设置与设备状态 | 带走库级业务设置。单列旧主机绝对路径、监听地址、密钥、Desktop 偏好和浏览器本地状态的迁移能力与重新配置项。迁移包默认采用可移植设置白名单，需在导出时审计数据库及配置里的设备凭据。 |
| 漫画与写真 | 现有备份含索引和个人数据。要声明某个库完整迁移，需单独覆盖其根、压缩包或原图及阅读进度。预检如遇未支持的资源类型，必须逐类展示，不能报告全部成功。 |

<a id="portable-library-implementation"></a>

### REQ-0076 实施顺序与界面行为（提案）

首版按一次整库交接设计。A 上所有库记录进入同一份快照，用户选择这次带走哪些硬盘。B 的 Server 保存自己的活动数据库和服务配置。第一条纵向验证链选「一部两分片影片、一张系统盘海报、一条随盘字幕和一次续播」，从 A 导出直到 B 断网续播，再扩展资产类型。产品入口放在「设置 → 维护与备份」，首次配置 B 时也能选「接入已有资料库」。

#### UI 草稿与交互约定（待评审）

[打开可点击的界面草稿](2026-12-20-portable-library-ui-prototype.html) · [直接体验 B 端目录核对](2026-12-20-portable-library-ui-prototype.html#mapping)。原型可离线打开，使用合成资料模拟导出与接入，目录选择和进度仅作演示。

入口放在「设置 → 维护与备份」中，现有备份块下方、资料库健康检查上方增加「资料库迁移」区块，提供「准备迁移资料库」和「接入已有资料库」两行。点击后进入设置内容区中的分步页面，保留返回维护页的路径。首次配置 B 可以直接进入同一个接入流程。正式界面沿用 Server 本机管理权限；普通远程客户端显示需要在目标 Server 管理端操作的原因。无桌面的部署在最后一步显示适用于目标环境的维护操作与恢复入口，切换成功以重新连接后的实际状态为准。

| 屏幕 | 默认展开 | 主操作与反馈 |
|---|---|---|
| A · 清点资料 | 来源库、全库快照时间、随行目录、预计写入量和保存位置。随盘媒体、已入快照、额外打包、源端缺失四类分别计数 | 「生成迁移包」。缺失项在对应行展开到作品和文件，目录不可写时就地改选。生成中显示写入与校验阶段，完成页给出实际保存路径和接入提示 |
| B · 选择来源 | 两种入口为「选 Server 上的目录」和「选迁移包」。识别后显示库名、快照时间及作品数 | 「核对目录」。损坏或不兼容的包在本页显示原因，可重新选择 |
| B · 核对目录 | 每个根一行，依次显示旧目录与作品数、新机可访问目录、核验状态。窄屏按相同顺序纵向排列 | 「检查目录」只读。核验通过后显示「查看切换摘要」。待接盘可以显式选「稍后连接」，重复映射、错盘、权限不足在对应行给出处理动作。改选目录后旧核验结果失效 |
| B · 确认及结果 | 同屏列出 B 当前库、迁入库、可播放和待接盘数量、已知缺失资产、停服影响与原库保留方式 | 最终按钮写明「切换到〈库名〉」。切换期间显示维护状态，重连后分别列出已恢复资料、已接入文件及待接盘项，提供打开资料库和后续补绑入口；失败时显示实际生效的库和可重试的步骤 |

目录字段在 Desktop 使用目标 Server 可访问的选取方式，Web/容器可输入或选择服务端目录。包文件和服务端媒体目录分别标注。控件支持键盘，核验结果有文字，窄屏按钮保留 44px 点击区。评审时优先走两条路径：生成迁移包后接入；在 B 上给第二行选错目录，改为「稍后连接」后再检查并切换。

#### 1. A 生成迁移包

- 从同一个一致性快照枚举作品、文件和资产引用，列表显示作品数、分片文件数、随盘复用字节、需打包字节、缺失项和可重新配置项。示例：双分片视频和同目录字幕随盘，系统盘的一张海报进入包，静态萃取和收藏在数据库中。按库根和资产类型列出明细。确认页写明快照时间，方便用户判断之后新增的资料是否需要重新导出。
- 复用现有 SQLite 快照、愿望单资产收集与包校验。迁移包另外记录格式版本、快照 ID、稳定库及根 ID、媒体根原路径、文件相对路径、作品/文件 ID 与资产归属。首版沿用活动库的路径模型，只在导出清单中表达可移植位置。盘外同一资产可按内容复用一个包条目，多处引用分别登记。普通备份继续按已有格式恢复。[备份实现](../../backend/internal/backup/create.go)
- 从快照生成只含可移植资料的库副本。逐类处理库级设置、凭据、会话和未完成任务；在新库上保留用户资料与任务历史，B 使用本机身份和访问设置。可变的外部文件在打包时复核，变化或丢失的条目提示重试或明确记为缺失。有未覆盖的表或资产类型时列出影响，解决前不报告完整迁移。
- 写完临时包并校验后才发布。建议在选定的可写媒体根使用固定的隐藏子目录存放可选识别文件，只含库 ID、根 ID 与格式版本；指向快照的索引仅在包校验成功后更新。B 只读所选目录的约定位置，无需搜遍全盘。媒体根只读或用户另存迁移包时，B 直接选包再指定目录。

#### 2. B 识别硬盘并预演

- 选择包或 Server 可见目录后，先显示库名、快照日期、作品数和 B 当前目标库。逐根列出「A 上的位置 / B 上的位置 / 核对结果」。例如 Windows 的 `D:\Media` 可对应 Linux 的 `/mnt/media`，Docker 用容器内的 `/media`。包与盘分开放时可手选根；意外选到远程 Desktop 自己的磁盘时明确提示选择 Server 上的路径。大包优先从 Server 可见路径读取，沿用现有浏览器上传大小限制。
- 根标识用于推荐候选，先抽查清单中的相对路径与大小，再按清单核验已接入的文件和资产。映射检查覆盖根目录重叠、大小写折叠冲突、路径越出所选根、目标类型、可读性和空间。出现克隆盘或多个候选由用户选择。对体积大的视频默认只读取核验所需的文件信息。缺盘时允许选「稍后连接」，保留文件 ID，后续补绑定即可；播放和后台处理跳过该根。
- 在 B 的独立数据目录中恢复候选库、还原盘外资产并按清单统一改绑。复用离线路径迁移的解析和冲突检测；多根映射都从原始记录计算，避免依次替换导致重复改写。通过现有媒体解析入口验证封面、分片与字幕，结果显示可用、待接盘、源端缺失和需处理冲突的数量。损坏的包、歧义映射或不兼容版本阻止切换。老备份提供手动映射入口及资产覆盖说明。[路径迁移实现](../../backend/internal/storage/path_migration.go)

#### 3. 确认切换和中断恢复

- B 已有库时，显示现有库和待接入库的名称、作品数与数据位置。用户确认「切换到迁入库」后写入本机维护请求。Windows 本机管理界面协调停服和重启；原生 Linux 和 Docker 提供同一维护动作，可在 B 的本机命令或一次性维护容器执行。Docker 沿用 Server 的数据卷、运行用户与媒体挂载。普通远程浏览沿用现有管理权限。
- 在正常服务启动前取得独占锁，重新核对包、目标根与可用空间。将数据库和已还原的资产作为一份完整候选目录切换，保留旧目录。当前数据目录的选择与迁移状态由候选目录之外的本机维护记录持久化，结合快照 ID 和映射识别重试。切换指针用同一文件系统的原子替换，Windows 先关闭所有旧数据库句柄。若部署采用显式数据库路径，需验证启动与恢复均能定位同一个候选目录。
- 中断发生在切换前，继续打开旧库，可恢复或丢弃暂存；切换后、开放写入前验证失败，退回旧库。验证通过才开放常规写入。之后用户要求切回时先保全新库及新写入，两份库独立保留。迁入作品进入已登记状态，首次监听以迁入结果建立基线，跳过旧设备的待执行刮削或下载任务。核验完再开放新文件的正常入库。

#### 4. 交付与放行

| 切片 | 可交付结果 | 完成判据 |
|---|---|---|
| 迁移核心 | 合成样本可导出、读回、逐根绑定 | 原作品和分片 ID 一致，B 读得到包内海报和随盘字幕，来源站零请求 |
| 导出与接入界面 | 可从维护页选择目录，预览清单与映射，再执行迁移 | 同盘换盘符、只读盘、漏接第二块盘和选错盘均能在界面上处理 |
| 离线切换与重试 | 两端使用同一份快照和校验结果，B 可恢复旧库 | 模拟写包中断、丢盘、停服中断、重启和重复确认；旧库或完整新库始终可选 |
| 跨平台验收 | 兼容构建及真实媒体完成 Windows → Windows、Windows → Linux 原生和 Docker 演练 | 断网播放并恢复分片进度，核对所有声明支持的资产与引用，记录大库首片可用时间和复制字节数 |

首版联调优先使用真实 Go Server 与 Web API 模式。已有愿望单备份的覆盖范围、普通备份的导入、字幕文件验证和媒体目录只读挂载作为回归场景。切换方案及包格式在上述测试通过后再评估采纳 ADR-0004。

### 验收与证据

- Windows A → Windows B 更换盘符，Windows A → 原生 Linux B 更换挂载点。以同一批合成媒体、外置资产、两个分片、逐文件进度和个人记录演练。Docker 单独验证宿主路径映射为容器内路径。目标库在来源站断网时可用，导入、首启和首轮监听均产生零次为已迁移作品重新刮削的请求。
- 忽略挂载点差异后对账源/目标数量、稳定 ID、关联和必要资产清单。抽验封面、字幕、动态萃取、断点续播和漫画/写真等已声明支持的能力。记录文件数、准备时间、目标核验时间、打开第一部作品的时间和实际复制字节数，以确认大库耗时来源。
- 两个根只接入一个、卷只读、目标无权限、映射冲突、版本不兼容、盘外资源缺失均有可定位的结果。取消或中断不会覆盖正在使用的目标库，重试不会重复建片。普通用户可以从此流程恢复原目标库。
- 本次已在 macOS 临时目录中以 Windows 路径造库，通过实际维护入口完成备份、校验、恢复预检、离线恢复、映射预演与应用。核对了同一作品的两个文件、分片 ID、收藏、135 秒进度、外置封面路径和源库原根。样本媒体是占位文件，本次只验证记录和路径。真实 Windows → Linux 文件系统、媒体解码及盘外资产全量迁移留待整机验收。


### REQ-0076 首版实现与验证（2026-12-21）

- 本机维护页和空库首页已有真实入口。A 生成含 SQLite 快照、愿望单资产、媒体清单与盘外缓存的 `.curated-library` 目录包。B 逐根核验、更换目录或显式稍后连接。候选库在独立目录恢复，完成后显式预约切换。下一次启动使用原安装锁校验并打开候选库，失败时继续使用先前的库并显示原因。
- 已实现后台维护命令、取消预约、切回和在活动库上补绑。当前版本由操作者重启 Server。磁盘发现检查指定目录内的包，根据媒体样本推荐映射。正式页面轮询后台任务，展示阶段、文件计数和最终结果。刷新同一标签页可恢复导出、候选库准备和补绑任务的查询。大库性能、剩余时间估算及 Windows 管理端协调重启仍待验证或实现。
- macOS 上以两个隔离的真实 Server 数据目录演练。A 导出后停机，移动媒体根并移走 A 的缓存海报。B 重启后通过正式 HTTP 入口读到逐字节一致的海报和第二分片，FFmpeg 完成解码，分片进度为 135 秒。再次重启成功回到原空库。浏览器驱动正式 Vue 页面完成清点、错盘拦截、修正映射、准备、预约、刷新、取消及窄屏布局检查。
- Go 回归覆盖第二盘稍后补绑并保留接入后的进度更新、错误媒体与损坏缓存、字幕文件校验与修改时间变更、重复准备、确认后换错盘、Windows 盘符和 UNC 的分段路径改绑。已用仓库固定的上一版 Server 基线运行生命周期回归，覆盖确认后拔盘、重新接盘和回滚。Windows、Linux Server 的真实文件系统、Docker 只读媒体卷、断网观测及大库时间仍属于跨平台验收。ADR-0004 保持 proposed。

[迁移核心](../../backend/internal/portable) · [正式操作手册](../guide.md#moving-an-existing-movie-library-to-another-server)
