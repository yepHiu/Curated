# Curated CI/CD 评估（2026-12-25 更新）

status: implemented-locally

## 2026-12-25 构建总览（本地实现）

在 Actions 的运行摘要中集中显示 **Curated 构建总览**。负责人先看结论、提交、耗时和失败位置，再查任务、用例、Web 体积和本次上传的产物。体积变化同时对照最近主分支快照和人工确认基线。详细资源榜单可折叠。单测中的模拟超限不写入摘要或注解。

汇总任务读取依赖任务结果、用例统计和 Web 报告，通过只读 Actions 接口补充双架构状态、步骤链接、时间和产物信息。接口不可用时保留工作流结果并合并 Linux 行。汇总任务不改变原有检查的阻断规则。用主分支成功和单架构失败的历史数据在本地回放验证。线上展示待含本次修改的工作流运行后核对。操作入口见[项目手册](../guide.md#ci-build-overview)。

## 2026-12-21 再评估 · 后续提速机会（尚未实施）

远端最近一次 master CI 仍为 `c7bff420`（运行 `50594226872`，8 分 36 秒）。本地 `b9e9e734` 已拆出 Web 构建，也增加了旧版编译和跨版本测试，尚无这版的托管运行数据。以下估算仅用于安排实验顺序。

| 顺序 | 实测依据 | 建议与取舍 |
|---|---|---|
| 1 · 日常 CI | 旧流程前端作业 253 秒，之后 ARM64 250 秒、AMD64 216 秒。两种架构首次均未命中 Go 缓存。ARM64 的 Docker 步骤 81 秒，其中安装系统依赖 49 秒，AMD64 安装依赖 17 秒 | 按旧样本把前端安装、Vite 编译和上传估作 25–40 秒，与 ARM64 串联约 275–290 秒。先用新版的冷、热缓存运行复核，单列旧版编译、集成测试和镜像导出耗时。若 Docker 仍慢，按架构复用基础依赖层，安排定期强制刷新，并扣除缓存传输成本。保留容器启动、升级、重建和持久化检查。 |
| 2 · 含 Desktop 的 CD | 近三次发布（运行 `39055037119`、`46292275249`、`46707454611`）Windows 作业中位数 17 分 10 秒。相同播放器输入键在 10 月命中，11 月和 12 月均未命中。最近两次获取并核验 989 项输入约 113、149 秒。10 月缓存恢复约 20 秒，核验约 2 秒 | 在受信任的默认分支按需预热下载缓存，优先尝试发版准备时触发。按上述样本估算，每次命中有机会缩短约 1.5–2 分钟，缓存约 2.4 GB。过期、作用域与存储成本都要计入。继续逐项核验哈希、生成源码归档和验证许可，缓存失效时走原下载流程。仅 Server 发布没有这项收益。 |
| 3 · 降低存储用量 | 上次日常 CI 双架构 Docker 归档共约 500 MB，加 Linux 包约 579 MB，保留 14 天 | 若 PR 无人下载测试包，可缩短 PR 归档保留期。保留 master、手动试用、发布恢复所需资产和诊断日志。单改保留期不会缩短执行时间。 |

暂缓按路径大范围跳过检查和测试分片。对比 12 月 2 日至 20 日的 9 个相邻 master 运行点，8 段差异均含说明文档以外的变更，单看末次提交标题会高估纯文档分流收益。上次浏览器作业 211 秒、前端单测 151 秒，先观察新版最慢作业再决定分片。后续按同类样本跟踪端到端耗时、作业累计分钟、缓存命中和重跑次数。任何调整都保留固定提交验收和发布恢复核验。

## 2026-12-21 实施结果

本轮效率优化已在本地完成三个低风险切片。Windows 播放器下载缓存支持主分支按需预热，正式发布只读恢复并继续逐文件校验。Linux amd64 旧版 Server 缓存按 Go 版本和基线提交精确命名，恢复后验证构建元数据和摘要，失效时从锁定源码重建。Docker 改用按架构和 UTC 周隔离的 Buildx 层缓存，并将镜像构建、Compose 验收和归档导出拆成独立步骤。PR 的 Web、Linux 和 Docker 归档保留期缩短为 3 天，主分支为 7 天，手动、标签和发布恢复保持 14 天。

本机没有 Docker 或 Windows runner，因此只验证了缓存冷路径、热路径、损坏恢复、哈希拒绝、shell 失败传播、工作流 actionlint 和 24 项针对性单元测试。远端命中率和真实耗时仍待合入后的托管运行数据。

- Go 全量测试管道启用 `pipefail`，用故意失败的替身验证退出状态、日志与注解。题材请求在返回错误时优先处理取消，覆盖请求前、收到错误时及退避中取消三种时序。
- [真实 Server 集成检查](../../deploy/linux/lifecycle_smoke.py) 已接入 amd64 打包流程。旧版创建样例库，新版验证收藏、评分、进度、迁移和推荐偏好，再将备份恢复到独立目录。上传在分块之间重启，并通过临时库触发器模拟文件落盘后记账失败，重启后检查文件、扫描、回执与重放。专项 AI 关闭时检查 MCP 查询、审计、只读设置及字幕取消。便携资料库源码存在时追加断盘、重绑、激活和回滚。
- Electron 使用模拟窗口和真实主进程 IPC 处理器验证代理同步与服务器切换。Chromium 检查阅读器旋转后的排版和操作，虚拟列表布局比较等待观察器回调完成。
- Web 构建独立并行，Linux 双架构只等待 Web。两条发布恢复入口共享原始尝试的作业核验，并兼容引入新作业前的历史标签。正式发布平台保持原样。
- [本地复现步骤](../ops/2026-04-08-agent-build-and-test.md#61-server-跨版本集成检查2026-12-21)。尚未推送，Docker 数据卷、托管 runner 和实际耗时需远端验证。普通文档分流及同一提交跳过 CD 复验均未启用。

## 实施前评估

下一次发版前先修复 Go 测试失败仍显示成功的问题，补上从旧库升级、导入中断到重启恢复的验证。提速优先让 Web 构建与单测并行。保留按批次锁定提交、复用 Web 产物、双架构 Linux 和 Docker 验证、Windows 安装升级、macOS 打包和原生播放检查。下方 11 月数据和方案仅作历史对照。

范围为 `release-20261202` 至本地 `bf21abf0`，共 324 个提交（含合并和文档），859 个文件变化。最近的远端 master CI 对应 `c7bff420`，未覆盖本地新增的 9 个提交。萃取统计和推荐偏好已在本地提交，便携资料库代码仍在工作区，按后续验收项处理。

### P0 · 让失败正确阻断发布

- 抽查最近 8 次标为成功的 master CI（北京时间 12 月 2 日至 20 日，排除取消），12 月 7 日运行 `47846314233` 和 20 日运行 `50594226872` 的 Go 日志都出现 `TestTopicRequestTransientRetryAndCancellation/cancel_backoff` 失败，`internal/app` 包失败。上次正式 CD `46707454611` 的 Go 日志未见失败。该样本不能推算所有构建的失败率。
- [CI 的 Go 步骤](../../.github/workflows/ci.yml#L221) 使用 `go test ./... 2>&1 | tee ...`，实际 runner 使用 `bash -e`，默认取最后一个命令的状态。上游失败而 `tee` 成功时，诊断步骤也会跳过。CD 复用同一工作流。给该步骤显式声明 `shell: bash` 或在管道前启用 `set -o pipefail`。验收时用隔离的失败用例确认日志仍保存、注解产生、作业失败、下游打包与发布被阻断。
- [取消处理](../../backend/internal/app/tag_organization_requests.go#L16) 在请求返回时若已取消，可直接返回提供方错误。进入退避后取消则返回上下文错误。两次线上测试均收到模拟 HTTP 429，断言期望 `context.Canceled`。本地单跑该子用例 50 次均通过。建议分别控制响应返回、进入退避和取消的先后顺序，验证取消结果与请求次数，不靠自动重跑放行。

### P1 · 用真实 Server 验证有状态的操作

现有 [Playwright](../../tests/playwright.e2e.config.ts) 覆盖 Mock 和 Web API stub，Go 已有导入重试、回执、扫描队列及 MCP 等测试。[Linux 冒烟](../../deploy/linux/smoke.py) 验证启动、静态页面、版本和重启身份，[Windows 升级](../../scripts/release/windows_smoke.py) 已用旧安装包和数据库标记验证保留。下一步复用已有产物和合成数据，每项只补跨进程或跨版本仍缺的断言。

| 时机 | 场景 | 验收标准 |
|---|---|---|
| 导入、任务或存储变更，含 Server 的发布批次 | 用已构建的 amd64 Server 和临时库上传小文件，提交期间停服，重启并重试 | 同一上传只落一份文件，回执一致，扫描任务可完成，库内记录无重复 |
| 迁移、备份变更及 Server 发布前 | 用上个发布版本生成带收藏、评分和进度的样例库，升级并在隔离目录恢复备份 | 业务数据一致，二次启动无重复迁移，新增萃取推荐默认关闭，显式选择可持久化 |
| MCP、字幕或设置变更 | 使用本地模拟提供方，经真实 HTTP 验证专项 AI 关闭后的独立操作 | MCP 只读偏好有效，字幕任务可取消，审计记录可查，无外部模型调用 |
| 便携资料库合入时 | 临时目录导出、重绑、导入，注入缺失路径和中断 | 冲突能在切换前发现，失败时原库仍可用，成功后重启可读 |

### P2 · 缩短等待，保留发布验证

12 月 20 日运行 `50594226872` 共 8 分 36 秒。前端综合作业 4 分 13 秒，其中 Vitest 2 分 31 秒。Go 1 分 31 秒、浏览器 3 分 31 秒与它并行。Linux 两个架构在综合作业完成后才并行启动，amd64 3 分 36 秒、arm64 4 分 10 秒。上次 CD 用时 26 分 08 秒，发生在这次矩阵接入之前，尚无新流程正式发布耗时。

1. 独立生成同提交的 Web 产物，Linux 矩阵只等待该产物。单测、lint、Electron 和发布脚本测试并行，发布仍须等所有适用作业通过。普通构建只跑一次类型检查，Desktop 单独发布跳过 Web 构建时保留显式检查。保留主分支成功后才更新体积基线的约束。
2. 拆分作业时同步验证 [自动恢复脚本](../../scripts/release/recover_release.py) 和 [按尝试次数恢复](../../.github/workflows/recover-release.yml) 中的固定作业名。测试 Server、Desktop、双端和历史批次，缺少必要检查时拒绝恢复。Linux 和 Docker 目前按手册只提供测试产物，正式发布及恢复仍限定 Windows 和 macOS。
3. 先对普通说明文档做白名单分流，保留固定汇总检查和已跟踪本地产物检查。发布说明、批次、依赖和工作流变更不能按普通文档跳过，无法确定范围时全量跑。暂缓按同一 SHA 跳过 CD 复验。用后续 10 次同类运行比较总耗时中位数与 runner 总分钟，再决定是否分片。

---

## 历史评估（2026-11-02）

## 1. 现状实测（GitHub Actions）

### 1.1 日常 CI（`.github/workflows/ci.yml`）

触发：`pull_request`、`push` 到 `master`、以及 CD `workflow_call`。

样本：成功 run `39058653995`（2026-10-17 master push）。

| Job | 墙钟 | 主要耗时步骤 |
|-----|------|--------------|
| Frontend, Electron, and release scripts | ~4.5 min | Vitest 前端单元测试 ~177s；typecheck ~21s；lint ~12s；`pnpm build` ~25s |
| Go test and vet | ~2.3 min | `go test ./...` ~102s；`go vet` ~11s |
| Runtime browser e2e | ~1.3 min | Playwright Chromium 安装 ~21s；e2e ~38s |

**关键路径 ≈ 4.5 min**，几乎完全由「单体 frontend-quality job」决定；backend / e2e 已并行，不拉长墙钟。

### 1.2 发布 CD（`.github/workflows/cd-release.yml`）

样本：成功 run `39055037119`（Server 1.8.0 / Desktop 0.2.7）。

| Job | 墙钟 |
|-----|------|
| prepare | ~14s |
| quality（复用完整 CI） | ~4.5 min |
| Build Windows x64 | ~16.5 min |
| Build Mac Desktop | ~5 min（与 Windows 并行，不主导） |
| publish | ~3 min |

**关键路径 ≈ 25 min**：prepare → quality → Windows → publish。Windows 打包/冒烟占大头；完整 CI 复跑在 Windows 前硬性挡约 4.5 min。

### 1.3 已观察到的浪费信号

- **无 path filter**：纯 `docs/*` 提交仍跑完整三 job。近期两次 docs push 都因非文档门禁失败（e2e / frontend），浪费 runner 分钟且污染 master 状态。
- **typecheck 重复**：独立 `pnpm typecheck` 后再跑 `pnpm build`（脚本内已含 `pnpm typecheck && vite build`）。
- **frontend-quality 单体串行**：单元测试 ~3 min 与后续 build/Electron/release 脚本无法并行。
- **CD 必复跑完整 CI**：即便同 commit 刚在 master 绿过，仍再跑一遍 quality 才允许 Windows 开始。

## 2. 瘦身空间判断

有空间。优先级应按「节省分钟 × 实施风险」排序；**不要**先砍 Windows 安装器/原生引擎冒烟——那是发布安全门禁，不是日常 CI 噪音。

### 高收益 / 低风险（建议先做）

1. **Path filter / 变更感知跳过**
   - 仅 `docs/**`、`*.md`、规则文案等：跳过 frontend / backend / e2e，或只跑极轻量「docs/lint」占位 job。
   - 仅 `backend/**`：跳过 Playwright e2e 与 Electron 测试（保留 Go）。
   - 仅 `src/**` 前端：可跳过 Go（接受「跨边界漏检」风险，或保留 Go 作为便宜保险——当前仅 ~2 min 且不在关键路径）。
   - 预期：文档类 push/PR 从 ~4.5 min × 3 job 降到接近 0；减少 docs 提交被 flaky e2e 误伤。

2. **去掉重复 typecheck**
   - CI 删除独立 Typecheck 步骤，保留 `pnpm build` 内的 typecheck；或改 `pnpm build` 为纯 vite build、只保留一次显式 typecheck。
   - 预期节省 ~20s，实现几乎零风险。

3. **拆分 frontend-quality 并行**
   - Job A：typecheck + lint + Vitest（关键路径）
   - Job B：Electron 测试 + Electron main build + Python release 脚本测试
   - Job C（可选）：生产 `pnpm build` + bundle 报告（仍可独立失败）
   - 预期墙钟从 ~4.5 min 降到约 **3.0–3.3 min**（受 Vitest 主导）。

### 中收益 / 中风险

4. **Vitest 本身瘦身或分片**
   - 当前前端单元测试是 CI 最大单项（~3 min）。可审计慢用例、减少重复 fixture、或 `shard` 到 2 个并行 job。
   - 分片会增加并发分钟数，但缩短墙钟；适合「等 CI」体验优先。

5. **Playwright 浏览器缓存**
   - 缓存 Chromium 安装目录，e2e job 可再省 ~20s；对总墙钟帮助有限（e2e 已非关键路径），但降低分钟与 flaky 安装面。

6. **CD quality 条件化**
   - 若 immutable tag 指向的 commit 已有成功的同 SHA CI（master/PR），允许跳过 `quality` 或只跑差异子集，直接进入 Windows。
   - 可省发布路径 ~4.5 min；需严格校验 SHA、workflow 定义未变、结论为 success。失败/过期则强制全量。

### 低收益或应保留

7. **Windows CD（~16.5 min）**：含 Inno、FFmpeg、MSYS2、native engine 准备、installer/lifecycle smoke。这是发版门禁；可做缓存优化（FFmpeg/choco、native downloads 已有部分 cache），不宜删冒烟。
8. **`pnpm audit --prod`**：~1s，保留。
9. **Go vet / Go test**：不在关键路径；backend 改动时必须保留。
10. **退役 workflow（`cd-legacy.yml`）**：几乎不耗资源；可删以减噪音，非性能问题。
11. **display-scaling / 付费云调用**：本来就不在日常 CI，无需再砍。

## 3. 建议实施批次

| 批次 | 内容 | 目标 |
|------|------|------|
| A | path filter + 去重复 typecheck | 文档/无关变更不再烧满额 CI；小幅缩短每次运行 |
| B | 拆分 frontend-quality 并行 | 日常墙钟目标 ≤ ~3.5 min |
| C | Vitest 慢用例审计 / 可选 shard | 视 A/B 后是否仍觉得 Vitest 过重 |
| D | CD quality 同 SHA 跳过（可选） | 发布总时长目标再降 ~4–5 min |

## 4. 明确不建议的砍法

- 为省时间默认跳过 Windows installer smoke 或 native engine 准备。
- 用 `paths-ignore: docs` 的同时让 docs 失败仍显示为「required check 缺失」却不处理分支保护——需配套 required checks / 占位成功 job。
- 把 e2e 完全移出 PR：近期 docs 失败已证明它会拦无关提交，但也说明它在抓运行时回归；更合适的是「有前端/壳层变更才跑」，而不是永久关闭。

## 5. 开放决策

1. path filter 粒度：粗（docs-only vs 代码）还是细（frontend / backend / electron / scripts / release）？
2. 日常 CI 优化目标是 **墙钟** 还是 **Actions 分钟账单**？（分片改善前者、可能增加后者）
3. CD 是否接受「同 SHA 已绿则跳过 quality」？
