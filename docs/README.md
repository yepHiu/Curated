# Curated 文档目录说明

本目录同时存放共享文档和本地工作材料。新检出的仓库只包含共享文档。

[需求台账](prd/requirements.csv)、[实施方案与原型](plan/README.md)、产品设计、[项目看板](reference/project-overview-dashboard.html) 和[代码地图快照](reference/code-atlas.html)经脱敏后随 Git 同步。使用角色名、相对路径、示例媒体编号和文档示例 IP。提交前检查 HTML 内嵌数据、截图、元数据和链接。原始日志、个人配置、私有文件地址及未处理的报告放在 `.workspace/`。

- **对外短入口**：仓库根目录 `README.md`（及 `README.zh-CN.md` / `README.ja-JP.md`）
- **详细手册与文章索引**：[guide.md](guide.md)
- **对外公开 API**：仓库根目录 `API.md`

新同学或 Agent 先读根 README，再读 [guide.md](guide.md)；不要把操作细节重新堆回根 README。

## 一级子目录

| 目录 | 内容 |
|------|------|
| **`reference/`** | 长期有效的规范与事实：前后端与 UI 规范、合约约束、**项目记忆**（`2026-03-20-project-memory`）、`library-config` 与资料库整理说明、**现行组件版本**（`component-versions.md`）、**实现与功能对照** `architecture-and-implementation.html` 等 |
| **`product/`** | 产品设计/域设计长文（如主设计文档、演员库设计等） |
| **`ops/`** | 研发与发版向：Agent 构建与测试说明、**打包历史 CSV** 与相关 Markdown、CI/CD 运行说明。历史后端笔记和播放实测报告留在本机 |
| **`review/`** | 仅本机维护的一次性架构评审、代码/前端质量与性能类审计（历史快照性质） |
| **`plan/`** | 排期与实施计划、分阶段技术方案（持续更新同主题时优先**改**旧文） |
| **`prd/`** | 需求表与 PRD 材料（`requirements.csv`、消息政策台账 `message-catalog.csv`） |
| **`release-notes/`** | 发版说明 |
| **`features/`** | 已实现功能目录。单项功能设计放在 `product/` |
| **`demos/`** | 可随仓库提交的独立演示。密钥、音视频和转写成品仍留在 `.workspace/` |

`docs/film-scanner/` 若存在，为**参考/实验**材料，不视为生产运行时代码树的一部分。

## 新文档放哪里

- 实施计划、里程碑、技术落地清单 → `docs/plan/`
- 需要长期追溯的技术取舍 → [架构决策记录（ADR）与模板](reference/adr/README.md)
- 可长期当「规范/真相」引用的内容 → `docs/reference/`
- 产品愿景与域模型、与具体 sprint 无强绑定的长文 → `docs/product/`
- 构建、发布台账、环境/CI、运维向说明 → `docs/ops/`
- 仅反映某次评审结论文档 → `docs/review/`
- 根 README 变长的操作说明、跨目录文章索引 → 更新 [guide.md](guide.md)，不要把长文写回根 README
