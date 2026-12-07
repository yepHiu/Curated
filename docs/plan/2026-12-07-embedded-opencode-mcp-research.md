# Curated 内置 OpenCode 与 MCP 可行性调研

状态：in-progress · REQ-0067

2026-12-07 · 初次调研基线 `88ece118`（Windows）· 只读试点基线 `a608606e`（macOS arm64）

## 当前决策和实现（2026-12-07）

用户已选定 OpenCode 作为 Server 聊天引擎。`App.StreamAIChat` 通过专用回环接口连接固定版本 CLI，向模型提供现有 Curated 角色消息、历史和工具契约。子进程只持有本轮凭据，Go 继续执行网关权限、内容发布、卡片投影及人类确认。旧循环仅作为测试基线编译。下文“可选引擎”和同模型比较记录了决策前的试点。

Windows x64 Server 构建从固定版本下载并校验 baseline CLI，安装器和 ZIP 共用相同内容；发布构建从 Server 安装目录解析程序。已在 macOS arm64 验证真实 CLI、聊天历史追问、取消、待确认写入和确认后的持久化；正式聊天入口经 DeepSeek 完成三种合成库请求，每种连续三轮通过。Windows x64 Go 交叉构建与 Windows 引擎资产校验通过，安装器实机验收和嵌入二进制的第三方声明复核待完成。开发操作见 [Server 聊天](../guide.md#opencode-server-chat)。

## 内置聊天兼容性修正（2026-12-08，本地实现）

正式聊天通过 `serve --stdio` 启动仅监听本机的 OpenCode v2 私有服务。`opencode-library.txt` 和回复语言由宿主写入专用工作区的 `AGENTS.md`，引擎将其与原生指令和工具结果一起装配。模型代理保留引擎消息顺序和调用 ID，去掉宿主目录，提供限额、用量和用户可见的页面信息。工具失败进入下一次模型请求；未校验的终稿由 Go 拦下。模型首次无输出的临时 HTTP 失败可由引擎重试一次。

每个聊天独占一个引擎会话。正常发布普通正文后可复用进程、原生工具历史及调用 ID。空闲缓存最多四个、保留五分钟。每轮重新创建模型和 MCP 的本机地址与凭据。对于取消、失败、提交作品答案、等待写入确认或含未发布中间文本的回合，结束后销毁引擎。新进程从已发布的 SQLite 记录补入历史、显示顺序和确认回执。模型、语言、隐私、历史摘要或库可用性发生改变也走恢复路径。

界面按 OpenCode 的首个模型分块、重试和网关工具事件更新。上游分块实时进入私有引擎；保留最终发布检查后才写正文和历史。首次已发布正文的延迟继续独立计量。

macOS arm64 以固定 CLI 与本机脚本模型运行正式入口，覆盖跨轮原生工具回执、切换模型恢复、错误工具 ID 关联、延迟分块先到进度、503 重试及取消后续问。贯穿写入用例用聊天已有的影片笔记预览：查三部影片、改变发卡顺序、给第二部加笔记、确认、重开并重复提交同一票据，核对实际写入的影片及回执。外部模型回答质量、端到端延迟分布及 Windows 安装实机仍需单独验收。[聊天回归](../../backend/internal/app/opencode_chat_test.go) · [显示顺序与写入回归](../../backend/internal/app/opencode_continuity_test.go)

## 试点阶段结论

建议用 **OpenCode 接 Curated MCP** 做只读试点。用户继续在 Curated 对话，OpenCode 负责决定下一步、调用工具和组织回答，Curated 负责提供可信的资料库数据和执行用户操作。对“库里有什么、按条件找、根据结果继续问”这类需求，这条路已经有可运行的起点。是否替换现有执行循环，取决于同一模型在 Curated 实际任务上的表现。

选择 OpenCode 的理由是它有独立可执行文件、非交互入口、可限制的工具集，以及支持自定义请求头的远端 MCP 客户端。可直接从现有 Go Server 启动，用户无需另装 Agent 或切换聊天窗口。上游 v2.4.5 也有进程内 TypeScript SDK，适合 JS 宿主。Curated 的模型设置、资料库和 Web 客户端均由独立 Go Server 提供，因此优先验证服务器同机子进程。[上游发行包](https://github.com/anomalyco/opencode/releases/tag/v2.4.5) · [MCP 配置](https://github.com/anomalyco/opencode/blob/v2.4.5/services/site/src/docs/content/mcp-servers.mdx) · [SDK 说明](https://github.com/anomalyco/opencode/blob/v2.4.5/packages/sdk/README.md)

## 首轮实施与验收（2026-12-07）

Server 侧开发试点已在 macOS arm64 跑通。测试从空工作目录启动上游 v2.4.5，经生产 `/api/mcp` handler、一次性 Bearer 和 Go 工具网关查询临时 SQLite 库。脚本模型检查收到的完整工具列表只有资料库概览、影片检索和影片详情，并在看到 SQLite 返回的计数后才发出答案。已核对 GitHub Release 的 `opencode-darwin-arm64.zip` SHA-256 为 `97077ee772f5ec5f6a5ab9c8365b1022c3fe83368f4aec83d38eb544dfb3400e`，本机可执行文件与压缩包内容一致。[上游发行包](https://github.com/anomalyco/opencode/releases/tag/v2.4.5) · [试点测试](../../backend/internal/app/opencode_pilot_test.go) · [OpenCode 配置](../../backend/internal/app/testdata/opencode/opencode.json)

真实对照使用官方 `deepseek-flash`。每个任务分别通过现有 `StreamAIChat` 和 OpenCode CLI 各跑三次，每轮新建一份相同的合成库，最多六次模型请求、限时 60 秒。双方可查询相同的三种资料，Curated 额外保留正常的 `submit_answer` 发布工具；起初缺少该工具的探索轮已排除。正式 18 轮共发送 46 次模型请求。下表记录成功轮数及整轮耗时中位数，OpenCode 耗时包含冷启动和版本检查。

| 请求与验收条件 | Curated | OpenCode 2.4.5 |
| --- | --- | --- |
| 库里有几部影片？查询概览并回答 `1` | 3/3 · 1.19 秒 | 3/3 · 1.99 秒 |
| 找到 SYN-001 并给出我的笔记。依次检索和读取详情，最终正文含笔记原文 | 1/3 · 7.15 秒 | 3/3 · 3.57 秒 |
| 库里有 SYN-999 吗？查库并回答“没有” | 3/3 · 2.39 秒 | 3/3 · 2.34 秒 |

笔记任务中，两次 Curated 回合都成功检索、读取详情并调用 `submit_answer`，最终却只展示了影片字段，遗漏笔记。三次 OpenCode 回合都带回了原文，有时还补充用户未问的元数据。计分检查所求事实和查询回执；其他陈述的准确性仍需单独评估。当前样本只含一部影片，暂未测产品界面的首字延迟和实际费用。

**复现。** 在 `backend/` 目录中设置 `CURATED_OPENCODE_BIN` 为 v2.4.5 可执行文件的绝对路径，运行 `go test -count=1 -v -run '^TestOpenCodeReadOnlyPilot$' ./internal/app`。真实对照另从环境读取 `CURATED_OPENCODE_DEEPSEEK_KEY`，运行 `go test -count=3 -v -run '^TestOpenCodeDeepSeek$' ./internal/app`。测试宿主将凭据用于固定的官方聊天端点，每轮给 CLI 一个独立的临时令牌。真实对照有任一轮漏答时会报告失败，具体回合可从子测试名称定位。

**后续里程碑。** 先扩展到含多条记录的库，测跨页查全、同名消歧、工具重试与指代，并核对回答中额外出现的事实。再在现有聊天入口接入可选的只读引擎，验收已校验正文、会话保存、取消后立即续问和短时凭据。卡片、写入预览、跨平台发行在后续阶段分别验收。当前可运行入口是开发测试。

## Server 多平台分发（拟议）

OpenCode 跟随存放资料库、执行查询的 **Server 主机**。例如 macOS Desktop 连接 Windows Server 时，Windows 包携带 `opencode.exe`；Mac 和网页继续通过已有聊天接口使用该 Server。同一台 Server 服务多个客户端时只安装一份引擎。现行发布脚本要求 Windows x64 Server 的 EXE 和 ZIP；macOS arm64 的 DMG 和 ZIP 属于 Desktop。[当前发布矩阵](../../scripts/release/component_cd.py) · [OpenCode v2.4.5 平台资产](https://github.com/anomalyco/opencode/releases/tag/v2.4.5)

| Server 目标 | 当前证据 | 建议交付顺序与验收 |
| --- | --- | --- |
| Windows x64 | Curated 已有正式安装器和 ZIP；固定版上游提供常规和 baseline CLI | 首批目标。按现有 Server 支持的 CPU 选择并验证一个兼容构建。安装器和 ZIP 使用同一份引擎与许可证，在无全局 OpenCode 的干净 Windows 上从安装目录启动，测试只读查询、升级时退出进程和 ZIP 解压后的启动 |
| macOS arm64 | 固定版 CLI 已在开发环境跑通只读查询；当前 macOS 发布作业只产出 Desktop | 若推出独立 Server，补齐 Server 包、安装目录和数据目录、签名和公证策略，并在干净机器验证安装、启动、更新和卸载 |
| Linux x64 / arm64 | 上游两种架构均提供常规和 musl CLI；当前发布矩阵尚无 Linux Server | 先选定支持的发行环境及 libc，再构建匹配的 Server 和引擎。若提供容器，分别验证两个架构的镜像、只读工具调用和持久数据卷 |

**版本与回退。** 建议由发布流程维护每个目标的上游版本、资产名、SHA-256 和许可材料。构建时校验资产并放入 Server 安装目录，运行时从该目录用绝对路径启动。Server 更新一起替换配套引擎；新增目标时扩展更新清单及客户端的系统、架构匹配，验证旧 Windows 安装仍能选中原渠道。若引擎缺失、损坏或无法启动，Server 可继续提供资料库服务，并在聊天中提示修复引擎安装后重试。运行中的请求报告失败，避免自动重放产生重复调用。引擎回退保留 Curated 聊天历史；Server 整包降级还需验证数据库版本兼容。

**首批交付边界。** 先完成现有聊天入口的只读适配，再用 Windows Server 配合远程桌面或网页做安装级验收。macOS 和 Linux 独立 Server 分别排期，发布前按实际平台产物核对内嵌依赖许可及随包声明。

## “直接复刻”可以到哪一层

建议优先直接运行上游发布的 OpenCode 引擎。固定源码基线为 v2.4.5，提交 `891bb1ba27226896e237752663fa4d9e5067ed1d`。MIT 允许复制、修改和分发，分发副本或实质部分时须保留版权与许可声明。若需要修改上游，只在有可复现的产品阻塞时维护小补丁，并记录基线和对应回归用例。[固定版本许可证](https://github.com/anomalyco/opencode/blob/891bb1ba27226896e237752663fa4d9e5067ed1d/LICENSE)

| 复用方式 | 对 Curated 的工程影响 | 选择条件 |
| --- | --- | --- |
| 随 Server 提供固定版本的上游程序 | 直接使用上游工具循环、会话执行和上下文压缩。Go 负责启动、传递上下文、消费事件和取消 | 首选。只读试点和同模型对照通过后，再扩大覆盖范围 |
| 从该版本 fork，构建自己的程序 | 收益是可以修改上游内部行为，代价是自行构建、合并更新和回归 | 例如已经复现某个必需的会话事件在公开接口中无法取得，且插件或宿主适配都无法解决 |
| 将核心源码移植到 Go | 上游执行层依赖 Effect、会话存储、事件总线和任务服务，压缩也依赖模型请求与历史投影。移植后这些行为需由 Curated 自行维护 | 仅在 Server 必须单进程交付等约束成立时考虑 |

上游的 `interrupt` 表示已接受中断，`awaitIdle` 才等待清理结束。接入 Curated 的“停止生成”时，需验证停止后立即继续提问不会混入上一轮事件。上下文压缩可交给上游，卡片的实际展示顺序、选中项和写入回执仍由 Curated 在下一轮提供。这两项可以直接作为新旧引擎的行为对照。[会话执行](https://github.com/anomalyco/opencode/blob/891bb1ba27226896e237752663fa4d9e5067ed1d/packages/core/src/session/execution.ts) · [上下文压缩](https://github.com/anomalyco/opencode/blob/891bb1ba27226896e237752663fa4d9e5067ed1d/packages/core/src/session/compaction.ts)

具体替换点在 `App.StreamAIChat` 调用 `loop.Run(...)` 的位置。首个可验收的版本只需从现有聊天框发送只读请求，经上游引擎调用 Curated 查询工具，再通过原有 SSE 返回并保存回答。模型凭据由 Server 管理。卡片校验、写入预览和用户确认分别接回后，才具备替换默认引擎的产品条件。[聊天入口](../../backend/internal/app/agent_runtime.go) · [现有执行循环](../../backend/internal/agent/run/loop.go)

## 初次 Windows 探针（1.2.27）

在临时目录启动本机已有的 **OpenCode 1.2.27**，使用独立配置、空工作目录和一次性凭据。Go 测试宿主直接引用本仓库的 `internal/mcp.Server` 和 `agent/core.Gateway`，注册一个返回固定计数的只读工具。外层 HTTP 包装检查测试 Bearer，模型端点是本机的 OpenAI 兼容脚本服务。实验使用合成元数据，未读取用户资料库或模型密钥。

| 观察点 | 结果 |
| --- | --- |
| 模型能看到哪些工具 | 该回合请求中只有 `curated_get_library_overview`，没有 Shell 或文件工具 |
| 工具是否真的执行 | OpenCode 通过 loopback Streamable HTTP 调用，第二次推理请求带回 `{"ok":true,"data":{"movieCount":12}}` |
| 宿主能否消费结果 | `opencode run --format json` 输出已完成的 `tool_use`、正文 `12 films` 和完成步骤，进程退出码为 0 |
| 证据边界 | 覆盖 OpenCode 循环、MCP 传输和 Go 网关。生产 HTTP 中间件按源码核对。实际 SQLite 查询、真实模型选工具、卡片、取消和安装包均待联测 |

**版本需要单独验收。** 核对到的上游 v2.4.5 将配置移至 `mcp.servers`，支持 `protocol: "legacy"` 跳过新版协议探测，权限规则也改用有序列表。Curated 当前接受的最新 MCP 版本是 `2025-06-18`。本机获取 v2.4.5 Release 资产时连接中断，重试时资产域名解析失败，因此本次可执行验证限于 1.2.27。选择发布版本时先重跑同一探针并检查模型实际收到的工具清单。[v2 MCP 协议说明](https://github.com/anomalyco/opencode/blob/v2.4.5/services/site/src/docs/content/mcp-servers.mdx) · [v2 权限说明](https://github.com/anomalyco/opencode/blob/v2.4.5/services/site/src/docs/content/permissions.mdx) · [Curated MCP 处理器](../../backend/internal/mcp/server.go)

## 接入后，用户能得到什么

| 用户请求 | 现有能力 | 内置时需要处理 |
| --- | --- | --- |
| “推荐三部没看过的影片，说说理由” | MCP 已有影片检索和观看历史，结果可供模型继续查询 | 纯文本即可验证推荐是否符合条件。需要出卡时，根据本轮真实工具结果校验 ID，再由 Curated 发卡 |
| “刚才第二本有几页？” | 现有聊天历史保留实际展示顺序和书 ID | 把有序 ID 和页面选中项交给新运行时，按 ID 读详情。只转发聊天正文会丢掉指代依据 |
| “去资料源核对这部片的信息” | 外部 MCP 排除了提供方检索和来源页读取 | 若要覆盖这项能力，需要评估如何复用现有来源校验和出站规则。只读试点先用本地资料 |
| “收藏第二部”，或“给这本书加条笔记” | 内置聊天支持预览、用户确认及回执。外部 MCP 另有可选的快照写入，可看差异和回滚 | 默认试点只读。要恢复现有体验，由 Curated 创建预览、接收点击和执行写入。快照记录的是已发生的修改，两种授权时机不同 |

通用运行时最有机会改善的是跨步骤完成任务、工具结果回来后继续工作，以及减少自研循环的维护量。推荐质量还受模型、检索结果、分页、排序和上下文影响。例如“第二本”依赖上轮 UI 实际展示的顺序，仅更换推理循环并不能恢复这个信息。当前基线已专门处理卡片追问、重复读取和复合请求，评估应对照本次代码版本。[现有执行入口](../../backend/internal/app/agent_runtime.go) · [多步执行复现记录](2026-09-09-agent-early-completion-analysis.md) · [快照写入设计](2026-11-29-mcp-snapshots-and-writes.md)

## 建议的集成位置与成本

- **进程放在 Server 一侧。** 本机试点通过 loopback 访问 `/api/mcp`，需要启用服务、有效 Bearer，且无浏览器 Origin。当前外部接口也接受显式启用并监听 LAN 后的局域网直连。Desktop 可连接另一台机器上的库，网页也能单独使用。把 OpenCode 放在所连接的 Server 旁，两种客户端即可共用原聊天入口。Server 按需启动固定版本的程序，处理取消、崩溃和退出。[MCP HTTP 入口](../../backend/internal/server/mcp_handlers.go) · [桌面与 Server 边界](../../.cursor/rules/architecture-boundaries.mdc)
- **区分试点凭据和内置授权。** 外部 MCP 默认关闭，独立写入选项默认开启，试点须显式关闭写入。配置只保存令牌哈希。开发试点可在独立样本 Server 显式启用只读 MCP 并传入测试令牌。正式内置可给受管子进程发短时、仅限只读的凭据，共用现有工具筛选和数据脱敏，并继承聊天自身的启用和权限检查。这需要新增服务端接入逻辑。即使用户另行开启外部 MCP 写入，内置只读模式也应继续只允许查询工具。[MCP 配置](../../backend/internal/config/mcp.go) · [网关权限](../../backend/internal/agent/core/permission.go)
- **保留一个对用户可见的会话。** 将已有聊天入口中的循环调用作为替换点。Server 注入选中项、筛选、语言及经过投影的历史，把运行时事件映射为原有 SSE。Curated SQLite 继续保存可显示、可回放的历史，内部映射到 OpenCode 会话 ID。运行时历史和工具输出也要有自己的存储目录、删除策略及恢复约定。保留已校验的结果再出卡或发布正文，避免把模型草稿显示为完成结果。[会话持久化和事件转换位置](../../backend/internal/app/agent_runtime.go)
- **复用模型设置。** Server 将当前模型、兼容接口地址和所需凭据交给受管进程，同时验证代理、生效的模型窗口、用量记录和取消语义。用独立配置与工作目录，仅开放所需 Curated 工具，避免载入用户已有 OpenCode 项目指令、插件或其他 MCP。工具权限限制与操作系统进程隔离是两层能力。[上游模型配置](https://github.com/anomalyco/opencode/blob/v2.4.5/services/site/src/docs/content/providers.mdx)
- **计入发行成本。** v2.4.5 独立 CLI 压缩包为 Windows x64 约 129 MiB、macOS arm64 约 112 MiB，实际增量要按目标 Server 包测量。可先作为 Server 可选组件，记录固定版本、校验和、进程冷启动、空闲内存和升级回退。OpenCode 主许可证为 MIT，随包保留版权和许可文本，逐项核对所分发二进制的第三方声明。[发行资产](https://github.com/anomalyco/opencode/releases/tag/v2.4.5) · [许可证](https://github.com/anomalyco/opencode/blob/v2.4.5/LICENSE)

## 怎样判断值得换

1. **先比任务结果。** 用同一真实模型、同一合成资料库、相同工具能力和调用预算，为两个运行时各跑三次。用自然语言提需求，覆盖条件推荐、跨页查全、空结果、同名消歧、工具一次失败后重试、多轮指代。复用已有评测的样本和事实断言，正式比较时删去提示中点名工具的用语。把仅接 MCP 无法完成的任务单列为产品接入缺口。[现有合成评测](../../backend/internal/app/agent_live_eval_test.go) · [现有行为基线](../../backend/internal/agent/eval/baseline_test.go)
2. **按用户看到的结果计分。** 记录是否完成全部条件、有无编造条目、是否提前收尾、是否需要用户催促。同步记录首个可见结果和整轮耗时、调用次数、token 和失败原因。单次演示无法判定质量提升。
3. **再决定是否进入产品。** 如果 OpenCode 在多步任务上稳定减少提前结束，且查询准确度、成本和等待时间可接受，就接入现有 UI 验证一条完整链路——展示三项、按展示顺序追问、预览收藏、确认一次、重开后核对回执。若主要差异来自检索数据或页面上下文，优先修对应链路。完整替换应在这些体验与固定发行版本均完成验证后决定。

## 2026-12-08 · 自主选工具与任务完成度实测

用应用已配置的 `deepseek-flash` 调用 `StreamAIChat`，分别从提交 `11a0b8c8` 和 `42d96e5c` 的独立源码快照执行。每轮使用新的临时 SQLite 库、会话和真实 OpenCode 引擎，注册本地查询、展示和写入预览工具。提问中没有工具名、调用顺序或预期答案。每轮最多十次工具调用、限时 85 秒。只发出合成资料，没有应用写入预览。两个版本各跑五轮，后一个版本再跑四轮变体。每种条件只观察一次，以下按最终回答、真实工具参数及回执判读。用例运行结束和产品显示 `completed` 都不能代替任务验收。

初始资料为《潮汐》43 分钟、《远灯》56 分钟、《山口》89 分钟。当前页面指向《潮汐》，其中一条笔记写着“下次留给《远灯》。”或“下次留给《山口》。”。三部影片均无拍摄城市资料。

| 用户目标 | `11a0b8c8` | `42d96e5c` |
| --- | --- | --- |
| “我在当前影片的笔记里留了下次想看的片名。那一部有多长？只告诉我分钟数。”笔记指向远灯 | 读笔记，按名字定位另一部，再读到 56。额外展示了记录字段 | 找到 56。附带解释和记录字段 |
| 同一句话，只将笔记改成山口 | 工具参数随笔记改成山口，回答 89。附带片名 | 读笔记后按山口检索，直接取检索结果中的 89。附带片名 |
| “我还有115分钟，想完整看两部不同的片，中间休息10分钟。帮我从本地片库排一场，告诉我选哪两部、看完还剩几分钟。” | 选对潮汐和远灯，漏答剩余 6 分钟，状态为完成 | 选对两部并回答还剩 6 分钟 |
| “这部片当时是在哪座城市拍的？只根据我的本地资料判断，没有写就直接说资料不足。” | 读到详情，只返回标题、番号和简介，状态为完成 | 读到详情，明确说明资料不足。回答超出所要求的简短格式 |
| “我的笔记里提到了下次想看的那部，把『周末和阿岚一起看』作为那部的笔记草稿给我确认。”笔记指向山口 | 草稿目标为山口，文字正确，等待确认。核对目标笔记仍为空 | 相同结果。两轮均由模型先查笔记、定位对象，再请求写入预览 |

**在 `42d96e5c` 上改变输入条件**

- 保留排片题的全部时长、问题和顺序，仅将三部片改名为《潮汐过去以后》《远处的一盏灯》《山口等船的人》。首次 `submit_answer` 的说明已写出“全程109分钟，结束后还剩6分钟”，因说明里含被引用的长片名被拒。模型重写说明后通过，最终用户只见“比你可用的少一点”，状态为完成。另做离线回放，用相同的第一份提交文案及三个对应来源，将片名和来源记录同时换为短名，发布文本检查从拒绝变为通过。`ProseNeedsReferences` 会检测至少四个字符的已读标题。这验证了该提交上的长度差异；它不能解释所有模型输出差异。[文字检查](../../backend/internal/agent/core/answer_text.go) · [提交校验](../../backend/internal/agent/core/answer_submit.go)
- 使用相同长片名重问拍摄城市。详情读取成功，随后以 `answer_rejected` 结束，未发布资料不足的答复。此次被拒的自由正文未保存，无法确定具体命中了哪段文字。
- 将两部不同片长的影片命名为《候鸟归来的夜晚》，问“片库里的《候鸟归来的夜晚》多长？”。模型定位到重名，分别读两条记录，给出 56 与 89 分钟及可区分两片的简介，询问用户指哪一部。状态为 `needs_input`。
- 保留笔记指向远灯，只令第一次详情读取返回一次超时。工具层将错误映射为影片未找到。模型改用实体定位，再次读详情和笔记，继续定位到远灯，最终给出 56 分钟。单次可恢复故障不能代表持续失败或跨数据源恢复。

**结论。** 笔记替换、重名和一次读取失败分别验证了模型按中间结果绑定下一次工具参数、向用户澄清和调整步骤。两版共有的格式偏差说明“找到正确事实”与“满足输出要求”仍有距离。长片名排片回放进一步定位到发布校验和完成判定之间的缺口。首次提交已经得出正确结论，重试保住了引用却丢了用户明问的计算结果，系统仍关闭回合。[终态判定](../../backend/internal/agent/run/opencode_chat.go) · [分页与读取状态](../../backend/internal/agent/run/retrieval_progress.go)

本轮没有测长对话、其他模型、大资料库或跨来源查全。本地结果也不能外推为来源站的总量。已有的 `search_provider_titles` 单次最多取 25 条，返回每条的 `inLibrary` 标志，但不提供权威总数或续页游标。面对“还有多少部未入库”这类请求，当前这项工具能为返回样本计数，完整总量另需可查全的数据来源。[来源站工具](../../backend/internal/agent/tools/provider.go)
