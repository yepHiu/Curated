# 自动补刮缺少头像的演员

创建于 2026-08-16，更新于 2026-12-16
状态：implemented
关联需求：REQ-0027
上位方案：[2026-04-12-actor-auto-scrape-options.md](2026-04-12-actor-auto-scrape-options.md)、[2026-04-12-actor-auto-scrape-implementation.md](2026-04-12-actor-auto-scrape-implementation.md)

## 问题

原先只有头像和简介都为空的演员才能自动补刮。已有简介的演员即使没有头像也会被跳过。后台每次先取参演部数最多的 50 人，再排除冷却中的演员。如果这 50 人一直找不到头像，后续演员就可能一直排不上。

## 当前行为

「设置 → 元数据 → 自动刮削演员资料」沿用 `autoActorProfileScrape`，默认关闭。打开后立即检查资料库。已开启时，Server 启动约 20 秒后运行第一次，随后每 15 分钟运行一次。影片元数据刮削成功后也会立即检查该片演员。

- 远程头像地址和本地头像路径均为空即可入队。后台检查仅覆盖关联非回收站影片的演员。已记录的地址或路径失效时，本功能不会探测或修复。
- 先排除正在排队、执行中和冷却中的演员，再按参演部数优先选择最多 50 人。统一使用规范名去重，共享 `scraper.maxConcurrent` 并发上限。
- 自动查询完成后，同一 Server 进程内的后台检查等待 24 小时再试。影片刮削和手动刷新可提前重试。关闭开关后，仍在等待并发名额的自动任务会取消，不计入冷却。
- 后台写入只补充空缺字段，保留已有简介、生日、身高和来源等信息。写入时再次检查头像，若已补齐则跳过写入和下载。演员详情页按需刮削和手动刷新沿用原行为。

## 验证

在 `backend/` 运行以下命令。测试使用临时 SQLite 和本地图片服务，覆盖已有简介、远程或本地头像、并发写入、关闭及重开、前 50 人失败后处理第 51 人等情况。

```sh
go test -race ./internal/app ./internal/storage -run 'Test(AutoQueueMissingActor|MissingLibraryActor|ListActorsNeedingProfile|FillMissingActor)'
```
