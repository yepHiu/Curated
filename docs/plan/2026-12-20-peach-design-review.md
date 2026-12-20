# Curated 可以借鉴的 Peach 设计

状态：proposed

对照 [Peach 945ae9b](https://github.com/peach-mitao/peach/tree/945ae9b) 与 Curated 的 d9328d11。依据为源码、设计决策和手册，未运行跨产品实测。下文的优先顺序和验收场景是建议，尚未排期。范围在演员订阅和网盘接入之外。

## 已登记的需求

2026-12-20 将以下四项登记到 [PRD 台账](../prd/requirements.csv)。需求已写明验收条件，具体技术选择仍在评审，尚未排期。编号按依赖关系排列，两组需求可以分别推进。其余调研方向保留为备选。

| 编号 | 用户能完成的事 | 关键验收场景 | 技术提案 |
|---|---|---|---|
| REQ-0071 | 查看元数据来源并保护单个字段 | 手动清空标题再重刮，标题仍为空、发行日可补全。解除保护后该字段允许更新，旧资料来源不详时显示未知 | [ADR-0002](../reference/adr/2026-12-20-0002-metadata-ownership.md) |
| REQ-0072 | 按任务复核自动刮削结果，逐项或整批撤销 | 一批改了两项，后来人工改过其中一项。撤销时只恢复未冲突项的旧值与来源，列明跳过原因，重复撤销不重复写入 | [ADR-0002](../reference/adr/2026-12-20-0002-metadata-ownership.md) |
| REQ-0073 | 查看文件失联状态 `vanished` 并保留个人记录 | 拔盘不新增失联标记。存储恢复后只缺 CD2，CD1 仍能播放，重启后 CD2 的进度、字幕关联和萃取记录仍可查 | [ADR-0003](../reference/adr/2026-12-20-0003-vanished-files.md) |
| REQ-0074 | 自动找回同一文件，人工确认有歧义的候选 | 外部改名后保留文件 ID，连续扫描不重复。原路径被另一版占用、跨盘身份不明或同番号多候选时可对比、拒绝，拒绝后旧记录仍保留 | [ADR-0003](../reference/adr/2026-12-20-0003-vanished-files.md) |

## 需求依据与边界

### 1. 重刮时保留人工修正，允许撤回自动改动

Peach 用[字段归属](https://github.com/peach-mitao/peach/blob/945ae9b/src/peach/field_owners.py)保护手填和复核值。[复核页](https://github.com/peach-mitao/peach/blob/945ae9b/docs/zh-CN/adr/0141-review-page-reverts-settlement-writes.md)支持撤回特定规则产生的字段覆盖和标签补充，后续已改动的记录会被跳过。

Curated 的[刮削保存](../../backend/internal/storage/metadata_repository.go)一次更新多个字段并重建演员和 NFO 标签关联。已有[用户封面](../../backend/internal/storage/movie_user_cover.go)和 [MCP 写入快照](../../backend/internal/storage/mcp_snapshots.go)可参考，后者覆盖的实体与刮削字段不同。

- 首批只做标题、厂牌、发行日。详情显示来源和时间，手动修改后自动保护，可单独恢复跟随来源。记录旧值、新值、写入来源和任务批次，区分用户有意清空与从未获取。
- 任务结果显示变更数、受保护跳过数和差异，可撤回选中项。执行前校验字段版本，避免覆盖后续修改。演员与标签涉及增删关系，另行设计。
- 验收时手改标题后重刮，标题保留、空缺的发行日补齐。用户随后修改发行日，再撤回该批次时标出冲突并保留手改值。

### 2. 在资料库健康检查中找回失联文件

Peach [优先按文件身份找回，严格限制番号匹配](https://github.com/peach-mitao/peach/blob/945ae9b/docs/zh-CN/adr/0131-scan-relocates-missing-row-by-code.md)，并[保留有个人记录的失联项](https://github.com/peach-mitao/peach/blob/945ae9b/src/peach/record_rehome.py)。Curated 已有[存储卷绑定](../../backend/internal/storage/library_path_storage_bindings.go)、[健康检查](../../backend/internal/storage/library_health.go)与[同作品多文件](../../backend/internal/storage/movie_files.go)。重点补上用户在应用外挪动文件的场景。

| 检查结果 | 建议动作 |
|---|---|
| 存储离线、挂载卷不符、读取超时或无权限 | 提示恢复连接，保留原记录，不清理、不重绑 |
| 同卷同一文件，原路径确定消失，新路径唯一 | 更新路径并保留文件 ID，复查关联字幕是否仍存在 |
| 番号相同但内容改变，或存在多分片、多个版本 | 并排展示路径、分片、时长、分辨率供确认。不同剪辑版本保留独立进度、字幕和萃取时间点 |

验收以外部改名、拔盘、CD1 与 CD2 并存、整片替换分片四组样本为准。仅在确认是同一文件改名后自动关联。用户主动删除沿用原有语义。

## 未纳入本次需求的备选方向

### 在愿望单里区分「想看」和「想换版本」

Peach 有[高清版目标列表](https://github.com/peach-mitao/peach/blob/945ae9b/frontend/src/react/quality-goals/quality-goals.ts)和[按发行日期更新资料的规则](https://github.com/peach-mitao/peach/blob/945ae9b/docs/zh-CN/guide/JAV_DISCOVERY.md)。Curated [愿望单](../guide.md#wishlist)已有插件添加、入库匹配和资料复用。建议在同一入口提供两类目标，分别判断完成条件。

- 「想看」中的预售作品显示预计发行日，到期刷新一次临时资料，失败时保留旧封面和上次成功时间。唯一匹配入库后完成。
- 「想换版本」允许从已入库影片详情标记「想要高清版」「想补字幕」「想找完整版本」。出现新文件后对比新旧版本，用户确认后完成，保留旧文件。分辨率只作为对比信息。
- 验收时为已有的 720p 影片导入第二分片，高清目标继续保留。现有待入库筛选与插件状态含义不变。

### 其他可独立采用的细节

| 场景 | Peach 参考 | Curated 建议与验证方式 |
|---|---|---|
| 让用户找回一直没看的收藏 | [馆藏探索与偏好证据](https://github.com/peach-mitao/peach/blob/945ae9b/docs/zh-CN/guide/JAV_DISCOVERY.md) | 沿用[每日推荐](../../backend/internal/app/homepage_daily_recommendations.go)的反馈和冷却，在首页试一行「收藏很久，还没看」。用真实记录解释入选原因，排除看完、不感兴趣和不可播放项。先用馆内信号，观察开始播放率和隐藏率。 |
| 让不同目录按需处理 | [按库选择处理步骤](https://github.com/peach-mitao/peach/blob/945ae9b/docs/zh-CN/adr/0116-library-processing-policy.md) | 沿用现有资料库路径配置。已整理目录只读已有资料，新片目录允许联网补全。让预览生成与联网许可分别可选，验证批量扫描、监听入库、重试都遵守同一设置。 |
| 演员合并后还能打开旧链接 | [合并重定向](https://github.com/peach-mitao/peach/blob/945ae9b/docs/zh-CN/adr/0088-entity-merge-leaves-a-redirect.md) | 在[别名和合并审计](../../backend/internal/storage/actor_merge.go)之外保留旧 ID 的指向。连续合并 A → B → C 后，从旧书签、历史消息打开 A 或 B 都到 C。删除最终目标后不跳转到无关人物。 |
| 扫描期间快速打开筛选和统计 | [后台写入后的聚合刷新](https://github.com/peach-mitao/peach/blob/945ae9b/docs/zh-CN/adr/0146-background-writes-serve-the-previous-aggregate.md) | Curated [列表刷新](../guide.md#library-refresh-and-daily-recommendations)已能保留上一份成功结果。先测批量刮削期间筛选与统计的等待时间，有瓶颈时合并重复计算。后台补图可短暂显示旧统计，用户刚改的评分、收藏和删除必须立即生效。 |
