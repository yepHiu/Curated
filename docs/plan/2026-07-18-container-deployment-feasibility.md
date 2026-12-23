# Curated 容器化部署可行性调研

状态：in-progress

## NAS Docker 首次部署与升级（Intel x86-64）

适用于单机、单实例。以下使用新项目名 `curated`、宿主机端口 `8081` 和示例媒体目录 `/mnt/library`。接管已有部署时先核对项目名、卷名和库路径，沿用原值。普通 Linux 压缩包不能用 `docker load` 导入。

1. **准备离线包。** 等包含核显改动的提交在远端可用后，在 Actions 运行 **Linux Server and Docker**，选择 `amd64` 和 `docker`。将 `docker-server-amd64-*` 产物解压到 NAS 独立部署目录。尚未推送时也可按[维护者构建说明](../guide.md#维护者构建与验证)在 amd64 Linux 构建镜像。使用打包生成的 Compose 文件，镜像标签已经填好。
2. **确认权限。** NAS 管理员运行以下命令。用已有 Docker 权限的账号可省略 `sudo`。Intel 模板要求 Compose 2.23.1 及以上。为容器 UID 10001 授予目标影片文件的读取权和目录的读取及遍历权，先用小型样例目录验证。容器不需要特权模式或 Docker 套接字。

```bash
sudo docker version
sudo docker compose version
grep -H 0x8086 /sys/class/drm/renderD*/device/vendor
sha256sum -c DOCKER-SHA256SUMS.txt && sudo docker load -i Curated-Docker-*.tar.gz
```

3. **保存配置。** 在解压目录创建 `.env`。将示例路径改为实际绝对路径。根据上一步的 Intel 节点运行 `stat -c %g /dev/dri/renderD128`，把最后一行的示例数字换成实测的组 ID。已有部署保留原配置。校验失败或未找到 Intel 设备时先停下排查。

```dotenv
CURATED_MEDIA=/mnt/library
CURATED_PORT=8081
CURATED_INTEL_RENDER_NODE=/dev/dri/renderD128
CURATED_RENDER_GID=105
```

4. **启动并验收。** 在该目录执行。下方函数仅在当前 shell 有效。首次启动会将只读的 `/media` 登记为影片目录，关闭自动整理。新卷使用 Intel 模板默认开启推流和硬件加速，已有播放设置优先。Docker 命名卷 `curated_curated-data` 挂载到 `/data`，保存数据库、服务标识、配置、缓存和日志。

```bash
curated_compose() {
  sudo docker compose -p curated -f compose.yaml -f compose.intel.yaml "$@"
}
curated_compose config --quiet && curated_compose up -d --wait
curated_compose ps
curl -fsS http://127.0.0.1:8081/api/health
curated_compose exec -T curated sh -ec '
  test -r /media
  test -x /media
  test -w /data
  test -r "$CURATED_INTEL_RENDER_NODE"
  test -w "$CURATED_INTEL_RENDER_NODE"'
```

确认服务健康后扫描样例目录，分别验证直放和需要转码的影片。转码时检查播放统计中的 Intel QSV 或 Intel VA-API，并测试拖动。若为 libx264，检查设备、组权限、驱动及持久化播放设置。故障日志用 `curated_compose logs --tail 100 curated` 查看。没有渲染设备时可用 `sudo docker compose -p curated -f compose.yaml up -d --wait` 启动基础模板。基础模板的新卷默认未开启推流。

5. **从电脑访问。** 默认端口仅在 NAS 回环地址可用。此前该 NAS 的 SSH 策略拒绝端口转发。管理员允许后，可在客户端用 `ssh -N -L 127.0.0.1:18081:127.0.0.1:8081 nas` 连接，再打开 `http://127.0.0.1:18081`。另一选择是在 NAS 宿主机配置带身份验证的 HTTPS 反向代理，保留 Range 和 SSE，限制在可信网络。不要将测试端口直接发布到公网。转发与代理不会获得本机管理权限。PIN 初始化、库路径变更和应用内备份等仍受限制。
6. **升级与恢复。** 使用 `curated_compose stop` 停机，备份整个数据卷、原镜像包、模板和 `.env`。核对备份可恢复后，在新目录校验并加载新版镜像，沿用同一项目名、数据卷及配置，重新启动并验证服务 ID、资料和播放。若新版迁移过数据库，回滚时先停止新版，保留故障副本，用升级前的数据快照配合同期镜像恢复。避免两个实例同时写一个数据库。日常停机不使用 `down -v`。

## 2026-12-22 · Curated 的 Intel HLS 实现与验收

本节记录最新实现。后文保留早期调研与旧版本基线。启用方式见[操作手册](../guide.md#intel-核显转码)。

| 运行环境 | 实现与验证 |
|---|---|
| Windows x64 | 用 Intel 厂商 ID 选择 D3D11 适配器并派生 QSV。混合显卡可显式优先 QSV。已检查参数构造并交叉编译 Server 与播放测试程序。仍需 Windows Intel 实机运行 `TestIntelHLSOnDevice`。 |
| Linux x64 NAS | 在隔离数据目录使用开发版 Server 和宿主机 FFmpeg。自动选择 `h264_qsv`，指定 VA-API 时使用 `h264_vaapi`。两种编码器均验证首片和跳转。 |
| Docker amd64 | 使用 Debian 测试镜像临时派生安装 iHD，挂载开发版 Server，以非 root 用户访问单个渲染节点。两种编码器得到与原生相同的选择结果。另行验证 Compose 覆盖文件，两段均选中 QSV。普通模板不映射设备。 |
| 无渲染节点或权限 | 不映射设备的容器自动选择 `libx264`。临时授权撤销后，重新打包的 Linux x64 Server 在 NAS 上通过播放模块测试，设置 API 返回 `no_device`。关闭再开启硬件加速时依次为 `disabled` 和 `no_device`。指定 VA-API 仍可用 CPU 起播与跳转。 |

硬件验证使用两段 14 秒合成的 720p24 HEVC，Main 从头播放，Main 10 从第 4 秒起播。原生与容器分别核对播放描述符、2 秒首片及初始化段和首片合并后的解码。未映射设备的容器也通过同样检查。授权到期后在 NAS 使用两段 360p 合成 HEVC 复查软件回退。测试资源已清理，未变更正式库或常驻服务。

QSV 使用 `-forced_idr 1` 让强制关键帧形成独立分片，解决本机首片长达约 10.4 秒的问题。Linux QSV 使用低功耗 CQP。优先在显存内解码、转换和编码，驱动不支持 VPP 时可在系统内存转换 NV12 后硬编。硬解不支持时还可软解硬编。设置页报告试编码结果，会话报告实际编码器，两者都不证明每一步由 GPU 完成。

本次重新构建并校验了 Linux amd64 和 arm64 原生归档。最终 Dockerfile 的镜像仍需在带核显的主机重建复测。发布前还需核对 Windows 实机、长时间播放及应用内 4K 负载。下文的 4K GPU 数据来自独立 FFmpeg 对照。当前实现不包含 HDR 色调映射和单独的 GPU 并发配额。

## 2026-12-22 · NAS CPU 容量评估

**这台 NAS 足够运行单人或家庭使用的 Curated Server。现有 CPU 可保留。优先直放和转封装，常规软件转码按单路 1080p 规划。频繁转码 4K 前先接入 Intel 核显。** 双路 1080p 在此次短测中有余量，暂不作为持续并发保证。

测试使用 i7-10710U（6 核 12 线程）、约 16 GiB 内存、标准 amd64 Docker 测试镜像（Server 2.0.0，源码 8da8ce5d）。测试前约 12 GiB 内存可用。独立容器只开测试内网，启用推流，无 CPU 硬上限，降低竞争时的 CPU 权重，未挂载用户资料库。媒体为本机合成文件。测试结束已删除 NAS 测试资源。

下表容器 CPU 包含 Server 和 FFmpeg，按 cgroup CPU 时间除以实际耗时及 12 个逻辑处理器计算，100% 代表整机。温度按 0.5 秒间隔采集 CPU 封装温度。转码取启动后窗口，HLS 输出为原分辨率 H.264，软件编码使用 libx264 veryfast CRF 22，应用设有 1.5 倍读取限速。1 倍表示每秒生成一秒视频。

| 场景 | 平均容器 CPU | 封装温度峰值 | 结果 |
|---|---:|---:|---|
| 入库后空闲 12 秒 | 0.43% | 60°C | 匿名内存约 30 MiB |
| 扫描 1,000 个小型占位文件 | 21.87% | 58°C | 3.68 秒入库，未变更重扫 0.76 秒。未计真实大文件读盘与联网刮削 |
| 4 个客户端合计每秒 20 次列表、搜索和详情请求 | 1.27% | 49°C | 1,003 条记录，300 次请求 P95 为 49 毫秒 |
| 4 路 MP4 Range 读取，合计约 80 Mbps | 0.43% | 48°C | 15.2 秒读取 152 MB，测试使用 NAS 本机客户端及热缓存 |
| 单路 1080p30 HEVC，约 6.8 Mbps | 17.68% | 62°C | 60 秒窗口，约 1.50 倍 |
| 两个独立会话转同一 1080p30 样本 | 38.03% | 76°C | 36 秒窗口，两路均约 1.5 倍。同期每秒两次分页请求 P95 为 6 毫秒 |
| 单路 4K24 HEVC，约 21 Mbps | 46.34% | 88°C | 24 秒窗口，约 1.43 倍，已到片尾 |
| 单路 4K30 HEVC Main 10，约 39 Mbps | 仅启动阶段 72.16% | 95°C | 测试脚本设置 92°C 停止阈值，采样达到 95°C 时停止测试容器。无完整稳态数据，无法据此承诺持续播放 |

**大库基准**在 NAS 上运行同一源码的 BenchmarkHomepageLargeLibrary，每组测两次。1 万条合成记录按每页 500 条顺序读取并编码 JSON 共约 271–276 毫秒，首页题材查询约 326–697 毫秒。该基准不含海报加载、网络和浏览器渲染。

**核显对照**在 NAS 宿主机单独执行 FFmpeg VAAPI 硬解和硬编，使用相同的两段 4K 输入，各取 30 秒。24 帧样本输出 720 帧，进程 CPU 折合整机 4.44%，峰值 50°C。30 帧 Main 10 样本输出 900 帧，折合 4.82%，峰值 56°C。两次均核对 HLS 解码帧数和 DRM 视频引擎活动。该对照使用宿主机 FFmpeg 及不同编码参数，仅用于评估硬件卸载潜力。该基线构建的 Linux 版 Curated 使用 CPU 软件转码。

实际容量还受片源复杂度、字幕处理、散热、磁盘及同时进行的其他 NAS 任务影响。以上是短时样本，不包含长期满载、真实大库扫描、HDR 色调映射或后台 AI 推理。4K 直放只需传输原文件，软件转码的温度结论不适用于直放。

### 2026-12-22 · Docker 与核显实机复测

**Docker 部署和持久化通过。Intel 硬件编码在独立 FFmpeg 测试中通过，Curated 2.0.0 在 Linux 上仍使用软件转码。** 下文早期记录的权限问题在本次验证窗口中已通过定时 ACL 临时解决。测试沿用 8da8ce5d 的 amd64 产物，未改变用户组、系统驱动、Docker 配置或产品代码。测试容器、网络、卷、临时镜像标签和 NAS 工作目录已清理。

| 项目 | 实测证据 |
|---|---|
| 构建与离线包 | Docker Engine 28.5.2、Compose 2.40.3。NAS 镜像代理获取基础镜像时返回 401。由 Mac 从 Docker Hub 获取官方 amd64 Debian bookworm-slim，核对清单和各层摘要后离线导入 NAS。测试副本仅替换基础镜像引用和 Compose 镜像名。构建、导出、校验、重新加载并比对镜像 ID 通过。 |
| Compose | 分别使用空卷和 1.8.2 样例库启动。检查回环映射、健康状态、Web、非 root 用户、只读媒体、可写数据目录和 FFprobe 读取样本。两个项目强制重建后服务 ID 和保存视图均一致。 |
| NAS 原生 | 实际加载 NAS 媒体运行库的 iHD 25.4.4，FFmpeg 7.1.3 的 VAAPI 与 QSV 各输出 90 帧 720p H.264。另测 1080p 各 60 帧，两个进程的 DRM 视频引擎计数均大于零。 |
| 容器驱动对照 | 非 root 用户附加渲染设备组，仅透传 renderD128。标准镜像可读写设备但 VAAPI 初始化失败。在临时派生镜像中添加 intel-media-va-driver 和 vainfo 后，Debian FFmpeg 5.1.9 加载 iHD 23.1.1。 |
| 容器编码 | 用上述派生镜像将 1080p HEVC 合成样本软解后硬编码为 H.264 fMP4 HLS。VAAPI 使用 NV12 和 hwupload，QSV 从 VAAPI 设备派生，使用 NV12 软件帧及 `-low_power 1 -q:v 24`。两份播放列表分别解码出全部 144 帧。QSV 的显式 hwupload 尝试报无效 surface，使用 `-global_quality 24` 时码率控制模式不受支持。此结果限于本机与本次驱动组合。 |
| 应用选择 | 派生镜像开启推流、硬件解码及自动编码器后，Curated 对 MP4 返回直放，对同一 HEVC MKV 返回 HLS 和 `transcodeProfile=libx264`。该旧版尚无 Linux 硬件编码候选。 |

## 2026-12-22 · x86-64 NAS 实测 · REQ-0070

**Linux 原生 Server 在这台 NAS 上通过验证。Docker 通过了 Compose 配置检查和应用层隔离测试，尚未完成真实镜像验收。** 本轮使用已提交的 `8da8ce5d` 构建 Server 2.0.0，未包含工作区未提交的修改。目标为 Debian 12、定制 Linux 6.18 内核、amd64、FFmpeg / ffprobe 7.1.3。测试使用临时数据库、合成媒体和回环网络，结束后已清理 NAS 测试目录。未接入实际资料库，未验证 ARM64。

| 验证项 | 实测结果 |
|---|---|
| 原生启动与 Web | Web API 构建和 `release,headless` 出包成功。NAS 校验 SHA-256 后解包，运行 `deploy/linux/smoke.py` 两次启动，健康检查、Web 静态资源、前端路由、服务 ID 持久化和正常退出均通过。 |
| 数据与升级 | `deploy/linux/lifecycle_smoke.py` 从 1.8.2 基线升级到 2.0.0，核对收藏、评分、进度、SQLite 迁移及完整性。备份恢复、分块上传中断恢复、迁移换盘与回滚、只读 MCP 审计和字幕任务取消均通过。 |
| 播放 | 从只读中文目录扫描两段 12 秒合成视频。H.264 MP4 直放的 HTTP 206 响应逐字节匹配指定范围。MPEG-4 Part 2 MKV 经 libx264 转成 HLS，取回初始化文件和全部 7 个分片。NAS 解码首片成功。本机 Chromium 离线回放下载的 MP4 和 HLS 至结束，分别报告 288 和 289 帧。未覆盖长片、多路并发或远程 Web 端到端播放。 |
| 自动化测试 | 在 NAS 执行 Linux amd64 版 Go 测试程序，`app`、`server`、`config`、`processlock`、`storagehealth` 和 `webui` 六包通过。本机构建脚本的 4 项 Linux 测试通过。 |
| Compose 与打包 | Compose v2.40.3 成功解析生成的模板，核对回环端口、只读 `/media` 和 `/data` 命名卷声明。原生压缩包与 Docker 构建目录共有的 322 个文件逐项校验一致，后者另含 `container.json`。 |
| 容器配置下的应用行为 | 在独立 Linux 用户、挂载、进程和网络命名空间中使用原样的 `container.json` 和容器入口命令。仅启用隔离网络的回环接口，UID/GID 均为 10001，有效 capabilities 为空，启用 `no_new_privs`。实际写入 `/media` 返回只读错误，`/data` 可写。空库启动、扫描、播放描述和健康检查通过。另用 1.8.2 样例库完成升级，重建隔离环境后服务 ID 和新旧保存视图一致。这里使用宿主机运行依赖和临时目录。 |

### 本机环境限制与剩余验收

- Docker CLI 28.5.2 已安装，当前 SSH 账号访问 Docker socket 返回 `permission denied`，Rootless Docker 缺少 `newuidmap` 和 `newgidmap`。需在目标 NAS 上获得授权的 Docker 执行环境，按 `.github/workflows/linux-server.yml` 验证镜像构建、容器健康状态、桥接端口、命名卷初始化、旧库升级与强制重建。验证时使用独立项目和测试卷。
- 当前 SSH 连接拒绝本地端口转发，返回 `administratively prohibited`。[手册](../guide.md#linux-server-and-docker)中的回环转发方式需 SSH 服务端和登录凭据允许。远程浏览仍待验证。
- 当前账号无权读写渲染设备，`vainfo` 无法打开设备。播放结论仅覆盖 CPU 软件转码，未验证 VAAPI 或 QSV。

### 2026-12-22 · Intel 核显复查与验证步骤

宿主机是 i7-10710U 的 Comet Lake UHD，PCI 设备为 `8086:9bca`，内核已绑定 `i915`。已安装 iHD 驱动、libmfx1，FFmpeg 7.1.3 列出 `h264_qsv` 和 `h264_vaapi`。直接读写打开 `/dev/dri/renderD128` 返回 `EACCES`，设备为 `root:render 0660`，组 ID 为 105。当前 SSH 账号不含该组，VAAPI 初始化失败。尚未验证此驱动的实际编码能力。

**宿主机一次性验证**可在支持指定运行组的 sudo 策略下执行下列命令。两个进程用当前 UID 和 render 组运行，不持久修改账号、设备或 Docker 权限。需要在本人的终端输入 sudo 密码。

~~~bash
ssh -t nas '
  set -e
  sudo -u "$(id -un)" -g render -- /usr/bin/vainfo --display drm --device /dev/dri/renderD128
  sudo -u "$(id -un)" -g render -- /usr/bin/ffmpeg -nostdin -hide_banner -xerror \
    -vaapi_device /dev/dri/renderD128 -f lavfi -i testsrc2=size=1280x720:rate=30 \
    -vf format=nv12,hwupload -frames:v 90 -c:v h264_vaapi -f null -
'
~~~

确认 VA 显示初始化成功、H.264 支持编码入口，且 FFmpeg 以 `h264_vaapi` 完成 90 帧并正常退出。此测试只覆盖硬件编码。若设备可访问但驱动不提供编码入口，需再检查用户态驱动的编码支持和 QSV 实测结果。原生长期运行时给实际 Server 进程附加 render 组，例如 systemd 服务使用 `SupplementaryGroups=render`。

**Docker** 可直接给容器进程附加渲染设备组，SSH 登录账号无需永久加入 render 组。通过可选 Compose 覆盖文件只映射该设备，启动前执行 `export RENDER_GID=$(stat -c %g /dev/dri/renderD128)`。保留非 root 用户和现有权限限制。实际镜像需具备兼容的 Intel 用户态驱动，容器内另做编码验证。

~~~yaml
services:
  curated:
    devices:
      - /dev/dri/renderD128:/dev/dri/renderD128:rw
    group_add:
      - "${RENDER_GID:?set RENDER_GID}"
~~~

**早期基线** 当时的 Linux 版没有硬件编码候选。原计划依第 10 节补 Linux QSV / VAAPI，使用相同设备、帧格式和上传参数做探测与实际转码，避免硬件输出被共享的 `-pix_fmt yuv420p` 覆盖。优先直放或转封装，硬件转码启动失败时保留 `libx264`。应用验收需检查 HLS 会话实际编码器、分片解码、核显视频引擎活动和无设备时的软件回退。

### 在 NAS 上临时验证 Docker 权限

本机 Docker 服务处于 active 状态，`/run/docker.sock` 为 `root:docker 0660`。当前 SSH 账号属于 NAS 管理员组，但不属于 `docker` 组。重新登录不会改变已配置的组成员。非交互式 sudo 需要密码。已在临时 Unix 套接字上验证 ACL 添加和撤销，未修改 Docker 套接字，未实际运行管理员定时任务。

仅验证一次时，管理员可对单条命令使用 `sudo docker version`。若需让同一账号的其他 SSH 会话连续运行构建和 Compose 验收，可在可信账号上临时授予套接字访问权。授权期间该账号的所有进程都能控制 Docker，权限接近宿主机 root。只有在接受这一范围时才执行。以下示例假设本地 SSH 别名为 `nas`、NAS 支持 systemd 和 POSIX ACL。密码只在自己的终端输入。

```bash
ssh -t nas '
  set -e
  uid=$(id -u)
  sock=/run/docker.sock
  test -S "$sock"
  if getfacl -cpn "$sock" | grep -q "^user:$uid:"; then
    echo "Existing ACL for this user. Check before continuing."
    exit 1
  fi
  sudo -v
  sudo /usr/bin/systemd-run --unit="curated-docker-revoke-$uid" \
    --on-active=30m --timer-property=AccuracySec=1s --collect \
    /usr/bin/setfacl -x "u:$uid" "$sock"
  sudo /usr/bin/setfacl -m "u:$uid:rw" "$sock"
  docker version --format "{{.Server.Version}}"
'
```

先创建 30 分钟后撤销授权的定时任务，成功后才写入 ACL。新连接执行 `ssh nas docker version`，确认输出包含 Server。测试完应先清理本次创建的测试容器、网络和卷，再提前撤销权限。撤销只限制新连接，已连接的客户端和已启动的容器不会自动停止。Docker 重建套接字时授权可能提前失效。定时器执行前不要重复授权。

```bash
ssh -t nas 'sudo /usr/bin/setfacl -x "u:$(id -u)" /run/docker.sock'
ssh nas 'getfacl -cpn /run/docker.sock && docker version'
```

撤销后应看不到当前 UID 的单独授权条目，未通过其他方式授权的新连接应再次被拒绝。若需要长期运行测试，可由管理员评估专用账号的 Docker 组权限，或独立的 Rootless Docker 环境。无需放宽套接字的全局权限、开放 TCP 管理端口或重启现有 Docker 服务。

## 2026-12-18 实施记录 · REQ-0070

分支 `codex/linux-docker-server-compat`。本轮实现平台构建隔离、包体裁剪与 CI 验收入口。构建与试用命令见[操作手册](../guide.md#linux-server-and-docker)。后文的管理员向导、局域网快速部署、硬件转码和镜像仓库分发仍属后续提案。

| 目标 | 当前编译与打包边界 | 验收情况 |
|---|---|---|
| Linux Server | `release,headless` 仅编译 HTTP 和离线维护入口，排除托盘、Windows 升级器、主机播放器启动、文件管理器与 stdio 命令。保留远程 Desktop 播放协议 | 本机交叉构建 amd64 和 arm64，压缩包分别约 38.5 MiB 与 37.1 MiB。macOS 同标签本机启动、首页、静态文件、版本、服务 ID、重启及 SIGTERM 通过 |
| Docker | 每个架构复用同一次编译的 Server 和 Web 文件，单独附加桥接配置。镜像只包含运行依赖和应用，使用非 root 账号。浏览器默认从宿主机回环访问 | 两个 Compose 文件通过 v2.40.3 配置检查。没有本地 Docker 引擎，镜像构建、启动、重建和媒体访问等待 Linux runner 验收 |
| Windows Server | 复用同一提交的 CI Web 产物，无需再次安装前端工具。Server 和安装器迁移工具去调试符号。Windows 原有托盘和更新仍保留 | x64 Go 交叉编译通过，安装与升级仍由 Windows CD 测试 |
| Windows / macOS Desktop | 生产主进程按操作系统打包并核对模块。两张本地页面共同构建，共用字体、Vue 等依赖。按清单复制当前平台宿主，排除调试映射和旧文件 | 两种目标主进程均构建通过。macOS 本机编译原生宿主并在隔离 Electron 中加载两页。完整安装、播放、升级需各端 CD |

本地 Linux amd64 比较使用同一 Go 版本。普通 release 约 61.02 MiB，增加 `-trimpath -ldflags="-s -w"` 后约 43.51 MiB，相同参数加 `headless` 后约 43.39 MiB。主要节省来自剥离符号。两张桌面页面原来各约 30 MiB，合并后整个 `electron-dist` 约 30 MiB，未计入 Electron 运行时与 libmpv。Web 原有首屏 JS 相对历史基线的两项体积提醒仍保留。

`.github/workflows/linux-server.yml` 可手动选择目标，也由 `ci.yml` 的双架构矩阵调用，正式批次通过 `cd-release.yml` 传递组件和固定提交。安装包与 Docker 离线镜像暂存为 Actions 产物，保留 14 天。Docker 验收包含非 root、只读媒体、FFmpeg/ffprobe、HTTP、重建后服务 ID。独立 CI 质量测试继续覆盖共享代码。首次真实流水线需确认仓库可使用 `ubuntu-24.04-arm`。同一轮生成的两个原生包内各 308 个文件与各自 Docker 构建目录逐文件比对一致，容器配置单独加入。

后续先在 Linux 与 NAS 实测，再实现管理员初始化、读写能力提示、断盘保护和真实片源验收。公开镜像与正式清单接入还需完成镜像来源与许可核验、版本和摘要绑定、升级恢复验证。未推送、未发布。

---

## 2026-12-18 更新：Linux 服务端与 Docker 快速部署

**建议先做可在无桌面设备上独立管理的 Server，首个用户交付物选官方预构建镜像和 Compose 模板。** Linux 原生包复用同一套程序、Web 管理和数据格式。有裸机需求时再分发压缩包与 systemd 服务。首版按单机、单实例、可信局域网设计，客户端沿用浏览器和独立 Desktop。

### 本次验证与尚未解决的问题

基于本地 `164fac4b`，在 macOS 的 `backend/` 分别以 `GOOS=linux`、`GOARCH=amd64` 或 `arm64`、`CGO_ENABLED=0` 执行 `go build -mod=readonly -tags release -o <临时输出路径> ./cmd/curated`。两个目标都生成了对应架构的静态 ELF。交叉编译只覆盖 Go 程序，未在 Linux、Docker 或 NAS 上启动，未验证随包前端、媒体依赖和硬件加速。

兼容分支 `codex/linux-docker-server-compat` 的 `8df2b4dc` 修正了 `log_defaults_release_test.go` 在 macOS 上套用 Windows 路径预期的问题，增加 Linux XDG、默认目录和 `CURATED_DATA_DIR` 覆盖测试，并将正式版检查加入 Ubuntu CI。本机 `go test -tags release ./internal/config ./internal/webui ./internal/processlock ./internal/storagehealth` 在默认环境及 `CGO_ENABLED=0` 下均通过。Linux 两种架构的 Server 与配置测试程序交叉编译通过，Ubuntu CI 和 Linux 实机运行待验证。该提交仅涉及测试与 CI，以下产品能力仍为提案。

| 现有实现 | 对部署的影响与待做工作 |
|---|---|
| `backend/cmd/curated/main.go` 有 HTTP 模式、SIGTERM 处理、数据库锁及维护命令，`internal/webui/handler.go` 支持同源页面 | 复用单进程运行方式，随包附带 `VITE_USE_WEB_API=true` 构建的完整 `frontend-dist`。在转码中停止服务，检查子进程、数据库关闭和重启 |
| `internal/config/default_http_addr_release.go` 默认 `127.0.0.1:8081`，`network_security.go` 在 LAN 关闭时强制回环 | 提供明确的无桌面部署配置。容器内启用 LAN 并监听 `0.0.0.0:8081`，宿主机只发布到选定地址。处理 `library-config.cfg` 合并优先级，避免重启后失联。保留现有桌面默认值 |
| `internal/server/local_management.go` 要求直接本机访问，`src/composables/use-server-local-access.ts` 也判断连接目标 | 设置 PIN、加库、备份等需要单独的管理员授权。按会话返回可用操作，服务端逐项鉴权。保留本机专属操作的限制，禁止用全局“视为本机”代替授权 |
| `internal/config/config.go` 默认开启自动整理，`internal/subtitles/service.go` 在影片旁写 `sub/` | 快速部署默认只读，关闭自动整理。扫描、刮削缓存与播放要能在只读库完成。整理、上传、删除、NFO 和字幕写回逐库检查权限，禁用时说明原因 |
| `internal/storagehealth/probe_other.go` 主要检查路径与可读性 | 区分挂载丢失、空目录与权限不足。无法确认原盘在线时暂停清理和破坏性同步，保留索引。验证 inotify、网络盘漏报和定时重扫 |
| `internal/playback/encoder_probe.go` 当前仅列 Windows/macOS 硬编方案 | 先测直放、拖动、HLS 转封装、字幕和软转码。低功耗 NAS 如依赖转码，需提前实测 VAAPI/QSV、设备组、驱动和失败回退。映射 `/dev/dri` 只解决设备可见性 |

### 两种交付分别增加的工作

| 交付 | 需要提供 | 验收重点 |
|---|---|---|
| Linux 原生 | 分架构 `tar.gz`、校验和、FFmpeg/ffprobe 版本说明或配套二进制、非特权账号、systemd 示例。程序放 `/opt/curated`，示例数据根 `/var/lib/curated` | 开机启动、媒体挂载依赖、日志、停机、替换程序并保留数据。无图形环境时隐藏托盘、打开目录及 Windows 安装器操作 |
| Docker | 多阶段构建，运行镜像带 Go Server、Web、FFmpeg/ffprobe、证书、时区及必要字体和运行库。非 root 运行，记录媒体组件许可。提供健康检查、停止宽限期、启动诊断和重启策略 | 在无编译器的干净主机拉取并启动。重建后保留配置、库、服务标识和进度。检查权限不足、端口冲突、媒体掉盘和磁盘耗尽时的提示 |

### 快速部署的用户流程

1. **选择入口。** 发布页提供固定版本的 `compose.yaml` 与 NAS 可直接粘贴的单文件模板，镜像地址和版本已填好。可用一个静态表单选择主机地址、端口、数据目录和媒体目录，在浏览器本地生成 YAML。高级选项再展开 UID/GID、附加组、多媒体目录和硬件加速。无需克隆源码、编译、配置外部数据库或安装 Electron。
2. **启动。** 命令行用户在模板目录运行 `docker compose up -d`，NAS 用户在支持 Compose 的管理界面导入并启动。预先创建本地可写数据目录，检查运行账号对媒体目录有读取与遍历权限。启动失败时明确指出路径和所需权限。无需特权容器或挂载 Docker socket。
3. **认领。** 首次启动仅开放向导和最小健康信息。建议将短时一次性配对码存入仅部署账号可读的数据目录文件，可通过 NAS 受控文件管理器读取，另支持只读挂载的初始化凭据。用户打开主机地址，输入配对码、创建管理员并设置日常访问保护。配对成功后作废并清理凭据，未完成前拒绝媒体和普通业务访问。避免日志明文、共享默认密码、局域网抢先注册，提供主机侧恢复方式。涉及不可信网络时先配置 HTTPS。
4. **添加媒体。** 管理员在 Web 中选择已授权的 `/media` 或子目录，选择影片、漫画或写真类型，检查读写状态后扫描。限制路径和符号链接解析范围。新增宿主机目录由部署者修改挂载。客户端使用主机地址连接，避免展示容器内部 IP，首版无需依赖 SSDP。

以下仅展示模板生成结果的形态，**当前不可直接部署**。`image` 为占位符，示例 IP、路径及用户组需要按主机生成。拟由镜像入口应用上述无桌面监听、初始化和只读策略，当前仅设置 `CURATED_DATA_DIR` 无法开启这些能力。

```yaml
services:
  curated:
    image: "<官方镜像>:<固定的Server版本>"
    user: "1000:1000"
    init: true
    restart: unless-stopped
    stop_grace_period: 30s
    ports:
      - "192.168.1.20:8081:8081"
    environment:
      CURATED_DATA_DIR: /data
    volumes:
      - type: bind
        source: /srv/curated
        target: /data
        bind:
          create_host_path: false
      - type: bind
        source: /mnt/library
        target: /media
        read_only: true
        bind:
          create_host_path: false
```

`create_host_path: false` 防止路径拼错时自动创建目录，仍需处理挂载点存在但底层磁盘离线的情况。SQLite 和完整 `/data` 留在本地持久盘，SMB/NFS 媒体可由主机先挂载。需要写回时由部署者明确开放对应挂载，再由管理员启用功能。备份另存，避免只保留同盘副本。

### 建议的发布顺序及验收

1. **Linux 运行验证。** 用独立测试库在真实 Linux 验证页面、API、扫描、直放、转码和停机。先覆盖目标机架构。补齐无桌面向导、权限隔离和只读访问后再开放给普通用户试用。
2. **Docker 快速部署。** 在空白 Linux 和至少一台目标 NAS 上分别跑命令行与图形导入。验收目标是用户从模板到播放第一部影片，全程无需进入容器或改内部配置。验证未认领、普通会话和管理员的权限差异。`/api/health` 用于检查进程响应，另测首页静态资源、数据库和媒体状态。
3. **正式发布与恢复。** 随 Server 发布批次推送已验收架构的同名多架构镜像，提供版本标签、digest 与对应模板。备份并校验后切换模板版本，执行 `docker compose pull` 和 `docker compose up -d`。数据库不向下兼容时，停服并同时恢复匹配的旧镜像和升级前数据。迁移 Windows 旧库先在副本上跑离线路径迁移预检。原生包、GPU 专用模板和 NAS 应用商店包按需求扩展。

---

## 2026-10-04 更新：Linux / 飞牛共用的 Docker 部署路线

### 讨论边界与当前依据

基于当前 HEAD `07932aa7` 静态阅读源码和既有规划。此次仅更新方案文档，没有新增 Dockerfile、Compose、管理接口或发布流程，没有构建镜像、运行测试、连接目标主机或部署。尚未确定宿主机 CPU 架构、GPU、飞牛版本以及是否迁移旧库；历史 NAS 硬件信息不作为本轮前提。

### 推荐方案

将 Docker 定位为 **Curated Server 的另一种交付方式**：继续使用现有 Go 后端、Vue Web UI、SQLite 和播放管线。通用 Linux 与飞牛共用同一镜像系列、相同数据约定和 Compose 部署模型；飞牛侧主要适配宿主机路径、权限以及安装入口。不同 CPU 架构需要相应镜像产物，不能认为一个二进制通用所有主机。

首版面向单主机、单实例、局域网使用。镜像运行 Go Server、构建后的 Web UI、FFmpeg/ffprobe、CA 证书及必要运行库；Node/pnpm/Go 编译工具仅用于构建阶段。优先考虑 Debian slim 类运行环境，便于媒体运行库与后续 GPU 驱动适配。Go 同源提供页面与 API；无需额外拆出前端服务或迁移到外部数据库。浏览器与现有独立 Desktop 均通过服务器地址连接。

飞牛先使用 Docker/Compose 管理能力（具体导入入口需按实际系统版本确认），无需先制作原生应用包。未来若确有安装体验需求，再单独评估 FPK 及当时的官方规范。

### 数据和宿主机分工

| 内容 | 推荐约定 | 原因与边界 |
|---|---|---|
| 应用持久数据 | `CURATED_DATA_DIR=/data`，绑定宿主机本地持久目录 | 配置、SQLite、服务标识和不可再生资产随容器重建保留；不能只备份一个 DB 文件 |
| 媒体库 | 宿主机真实媒体目录映射到稳定的 `/media/movies` 等容器路径 | Linux 与飞牛只需改变映射来源；数据库使用容器路径，客户端路径无关 |
| 临时转码产物 | 初期沿用数据根下现有缓存路径，后续按现有配置独立挂载并限制容量 | 先核实每类缓存是否可再生，不把含用户资产的整个目录当作可随意删除的临时空间；大视频缓存优先磁盘 |
| 备份 | 与活动数据分开存放并另有副本 | 同盘备份可支持升级恢复，但不覆盖磁盘损坏；媒体原文件另有备份策略 |
| 运行账号 | 非 root，映射合适 UID/GID 和附加组 | 让 NAS ACL 与容器权限一致；只读库适合扫描播放，上传、整理、删除、NFO 写回需要对应写权限 |

NAS 本地文件系统上的绑定目录适合承载活动 SQLite；若媒体来自另一台机器，由宿主机挂载 SMB/NFS 后再提供给容器，活动数据库仍留在本地。需区分媒体盘未挂载与空库，并验证目录监听、现有周期扫描和手动扫描在目标文件系统上的表现。

### 首要适配：从“服务端本机管理”到“经过认证的管理员管理”

当前 `backend/internal/server/local_management.go` 同时验证请求来源、Host、Origin 和代理头，设置与库目录管理要求直接 loopback 请求。NAS 地址访问通常不满足条件；即使能打开首页，也不代表能完成初始化、配置 AI、添加媒体目录和维护备份。现有 PIN 解锁不等于容器管理员授权。

推荐长期方案为**显式启用的无桌面服务端管理模式**，先提供单一管理员身份，无需首版建设完整多用户体系：

1. 部署者通过本机受控操作或只读挂载的引导 secret 获得首次设置权限；不能让任意局域网访问者抢先成为管理员，也不在镜像内预置统一密码。
2. 首次设置建立管理员凭据；Web 管理请求验证管理员会话，日常浏览/播放权限与服务器管理权限分别表达。引导凭据使用后失效，丢失凭据的恢复需要主机访问权。
3. 将允许的设置、资料库目录、维护等操作接入同一授权规则，并同步前端能力展示、会话保护和日志；保留桌面本地安装的既有使用方式。
4. 目录输入或浏览仅面向明确挂载的媒体根，首版允许手填 `/media/...`；客户端文件选择器不能代替服务端目录选择。新增挂载仍由宿主机管理员完成。

以上均为拟议能力，不是现有命令或接口。PoC 可采用受控的离线配置/维护流程；长期版本不应要求用户经常进容器改文件。不通过放宽全部 LAN 权限、伪造 loopback 或去掉代理头来绕过现有边界。若暂不愿改变应用管理模型，则明确将首版限定为运维人员使用的试运行版本。

### 网络、播放和升级

- 网络：默认 bridge 加端口映射，服务在容器内显式开启 LAN 监听；现有 release 默认 loopback，只有端口映射仍不可访问。首版通过主机地址连接，SSDP 不作为上线条件。外部 HTTPS/域名入口按需添加，并验证 Host/Origin、Cookie、SSE、Range 和长上传；容器化本身不等于开放公网。
- 播放：先验收浏览器直传、拖动、HLS remux 和软件转码。Linux 硬件编码 profile 当前尚未实现（`encoder_probe.go` 仅列 Windows/macOS），仅透传 `/dev/dri` 不会自动启用核显。目标主机确认后再选择 Intel QSV/VAAPI 等路径，验证设备组权限、用户态驱动、真实片源、并发和回退。低功耗 NAS 若经常需要转码，应把 GPU 验证提前到可用版本验收前。
- 无桌面体验：按服务端能力呈现目录操作、本机播放器、开机启动、日志访问及更新入口；Docker/NAS 负责启动和重启，镜像负责 Server 更新，Desktop 自己的更新机制继续独立。
- 发布：镜像作为 Server 的新增发行产物，沿用 Server 版本与现有发布批次，提供固定版本和 digest。初期验证目标架构，随后扩展 `linux/amd64`、`linux/arm64`；每个架构都需要运行验收。
- 升级恢复：验证 SIGTERM、子进程退出和 SQLite 关闭，再设置合适停止宽限期。升级前保存一致备份；发生不兼容数据库迁移时，恢复旧镜像必须配套恢复相应数据快照。一个数据目录同一时间只运行一个 Server。旧 Windows 库复用现有离线路径迁移工具，但仍需验证映射和资产覆盖。

### 建议路线图（阶段建议，不是执行排期）

| 阶段 | 主要产出 | 进入下一阶段的条件 |
|---|---|---|
| 0. 收敛边界 | 确定主机架构、是否迁移旧库、媒体读写需求、管理员流程及实际转码需求 | 首版范围明确；可以继续保持讨论状态 |
| 1. 通用 Linux PoC | 一套 Server 镜像和 Compose，使用独立测试库 | 页面/API、媒体扫描、直传、容器重建后的数据保留、正常停机均通过；初始化可暂由受控运维完成 |
| 2. 长期自用 beta | 可用的管理员初始化与 Web 管理、目录权限、无桌面体验、备份恢复、旧库迁移 | 不进入容器也能完成日常管理；升级/恢复闭环成立；普通连接不能取得管理权限 |
| 3. 目标飞牛与播放验收 | 在真实 fnOS 测试权限、开机恢复、媒体挂载；按需加入 Linux GPU | 真实媒体可播放，硬件链路或受限的软件转码能力符合需求；完成所选架构验收 |
| 4. 稳定分发 | 镜像 CI、版本标签、部署说明、升级与恢复说明 | Linux / 飞牛可重复安装与更新；FPK 按需求另立后续阶段 |

建议第一版承诺 Linux 与飞牛上的单实例 Compose 自用部署，支持完整持久化和必要 Web 管理。多副本、集群、完整多用户权限系统、开发容器、FPK 与公网服务均不作为首版前置条件。硬件加速是否前移由真实片源和 NAS 性能决定，不预先绑定 Intel 主机。

当前只是方案选择。进入实施前再根据目标硬件和管理模式重新估算工作量，不能直接沿用历史文件数与周数作为工期承诺。

---

## 2026-09-29 更新：飞牛 NAS 的剩余工作与改动量

本次基于工作区源码（HEAD `f5fde49c`，存在其他任务的未提交修改）做静态评估，仅更新本文，不实现容器功能。未登录 NAS，未构建或启动镜像，未复验当前版本 Linux 编译与 GPU。历史主机盘点和交叉编译结果不代表本次验证结果。

### 当前判断

可行，属于中等规模的部署适配，不需要重写业务。建议目标为单台 NAS、单实例 Server、SQLite 本地持久卷、媒体目录挂载，浏览器或独立 Desktop 连接。运行容器包含 Go Server、完整前端静态产物、FFmpeg/ffprobe 和必要运行库；无需运行 Electron、Node 或 Vite，也无需先拆数据库或引入 Kubernetes。

先交付 Docker Compose 自用版本，再考虑飞牛 FPK 安装包。FPK 改善安装、入口和生命周期体验，但不是在飞牛运行 Curated 的前提。远程外网访问也不是首版 LAN 部署的前提。

### 相比历史调研的关键变化

| 项目 | 当前源码事实 | 对剩余工作的影响 |
|---|---|---|
| Server / Desktop | 已有独立发行和 Desktop 服务器连接能力 | 容器只承载 Server；客户端沿用服务器地址连接 |
| 持久目录 | release 支持 `CURATED_DATA_DIR`；Go 可托管静态前端；默认有 HTTP 模式和 SIGTERM 处理 | 可复用，仍需镜像内启动、停止、权限和持久化验收 |
| Windows 路径迁移 | 已有离线 `path-migrate-plan` / `path-migrate-apply`，配合备份与确认 | 不再从零开发迁移工具；需验证 Windows→Linux 路径映射、备份恢复与媒体可访问性 |
| 请求安全 | 已有 Host / Origin 校验和额外 origin 配置 | 历史“任意 Origin 回显”结论已过时；代理后的 scheme、cookie 与域名配置仍需验证 |
| Server 管理权限 | 设置写入、PIN 初始化、维护、资料库目录修改要求 direct loopback；前端同步限制远程管理 | **首要产品适配点**：从 NAS 地址访问通常会被判为远程，必须提供可用的首次初始化与管理员入口 |
| Linux GPU | `encoder_probe.go` 仍只列 Windows、macOS 硬件 profile；Linux 没有 QSV/VAAPI profile | 核显转码仍需代码、运行库、设备权限及真实片源验证 |
| 容器交付 | 未发现项目 Dockerfile / Compose / 专用镜像发布工作流 | 镜像、部署示例、验收和发布链仍待建设 |

主要源码依据：`backend/cmd/curated/main.go`、`backend/internal/config/datapaths_release.go`、`backend/internal/config/network_security.go`、`backend/internal/server/local_management.go`、`backend/internal/server/request_security.go`、`backend/internal/server/auth_handlers.go`、`backend/internal/playback/encoder_probe.go`。

### 需要修改的六个区域

1. **构建与启动**：新增多阶段 Dockerfile、构建上下文排除规则、Compose 和无个人数据的配置示例。前端显式使用 `VITE_USE_WEB_API=true`；Linux 后端使用 release 构建、`-mode http`、`CURATED_DATA_DIR=/data`。容器内开启 LAN 监听并绑定可接受容器外请求的地址，否则单有端口映射也不可访问。加入健康检查、重启策略、非 root 用户和停止等待时间。
2. **初始化与管理权限**：个人试运行可先通过受控的容器内维护/配置流程初始化；完整版本需明确容器管理员凭证、首次设置流程和后台管理授权，并同步前端权限展示。不能把所有 LAN 请求都当本机管理员，也不能仅伪造代理头绕过 `isDirectLocalRequest`。PIN 解锁当前不等于远程管理员授权。
3. **数据与文件系统**：配置、数据库、服务标识、备份持久化；转码缓存明确容量和清理策略。NAS 媒体路径映射为稳定的 `/media/...`，按扫描/上传/整理需求分配读写权限。SQLite 放 NAS 本地数据卷，避免用网络共享承载活动数据库；监听事件需验证，必要时保留手动或周期扫描。旧库使用现有迁移工具验收，不能直接替换 SQL 字符串。
4. **无桌面运行体验**：按服务器能力处理目录选择、打开目录、启动服务端本机播放器、开机启动和 Windows 安装器更新入口；保留 Web 播放与适用的客户端操作。镜像更新由容器平台负责，设置页需表达清楚。NAS 媒体根目录可先手填容器路径，不强制首版实现目录浏览器。Docker bridge 下 SSDP 不一定可跨网段，首版以手动填写 NAS 地址为准。
5. **播放与核显**：先验证原画直传、Range、HLS remux 和软件转码；浏览器能直接播放的片源不必转码。需要核显时增加 Linux QSV/VAAPI profile、设备配置、主动探测和失败回退，映射 `/dev/dri` 的必要节点并匹配实际 render 组权限。历史 NAS CPU/GPU 信息需重新确认。
6. **升级与交付**：镜像版本和 Server 版本关联、固定版本部署、升级前备份、恢复步骤、镜像发布 CI 和 NAS 冒烟检查。数据库迁移后不能假设仅退回旧镜像即可恢复。FPK 元数据、安装向导、权限资源、入口及生命周期脚本可在 Compose 稳定后独立实施。

### 量级估算（设计前预算，不是已完成清单或工期承诺）

以下为各阶段累计范围，假设一名熟悉项目的开发者、可访问目标 NAS、单实例自用且不同时建设公网多用户权限体系。文件数包含新增/修改的配置、源码、测试和文档，存在重叠，不能逐行相加。

| 交付层级 | 预计涉及文件 | 开发与验证量级 | 完成标准 |
|---|---:|---|---|
| 基础运行 PoC | 约 5–10 个 | 约 1–3 个工作日 | 新库启动、页面/API、扫描/直传、持久化、重建恢复；初始化可由维护命令完成，不承诺完整 Web 管理 |
| 可长期自用的 NAS beta | 累计约 15–30 个 | 约 1–2 周 | 可用管理流程、权限/目录/升级体验、备份恢复、旧库迁移验收；GPU 先不作为完成条件 |
| 加核显转码及飞牛安装交付 | 累计约 25–45 个或更多 | 约 2–4 周或更长 | Linux GPU 实测、镜像发布、FPK 安装/更新/卸载与恢复验收 |

这些是工程量级估计，最大变动因素为管理认证方案、NAS 驱动与权限、旧数据迁移和 FPK 平台规则。第一次 PoC 后应重新估算；不宜用代码行数或上述区间作为固定排期。

### 推荐实施顺序与验收

1. 先做 Compose PoC，以独立测试数据验证启动、媒体挂载、扫描、直传、持久化与停止；不占用现有生产数据库。
2. 尽早打通首次初始化与容器管理员入口，再完成无桌面能力展示、备份和旧库迁移。仅能显示首页不代表可交付。
3. 如果该 NAS 需要播放不兼容格式，再接 Linux Intel 核显；以实际编码与播放成功为验收依据，而非仅看到 encoder 列表。
4. 最后补镜像自动发布和 FPK。容器内开发环境单独评估，不并入“把 Server 托管到 NAS”的首版范围。

关键验收至少包含：重建容器后资料和配置保留；停止/启动后数据库可用；管理员能管理、普通连接不能越权；扫描与上传符合目录权限；拖动播放、SSE、长上传可用；备份能恢复；旧库路径正确；若启用核显，设备不可用时能明确诊断并回退。

本次只完成评估文档，未运行应用构建/测试，因为没有修改应用代码或交付脚本；实施时需执行项目规定的相关检查，并在真实 Linux 容器和目标 NAS 验证。

---

> 调研日期：2026-07-18
> 调研范围：当前 `master` 分支（调研时 HEAD `6fb3752b`）的 Vue 前端、Go 后端、SQLite、FFmpeg、Intel 核显、桌面能力、数据目录、开发环境与发布脚本。
> 本文区分“当前已经实现”“容器化目标方案”“迁移前待补能力”，不把建议误写成现状。

## 1. 结论摘要

**结论：可行，且目标已经明确为“Linux 主机上的单节点、单实例 Curated 服务”。Intel 核显转码应从原计划中的可选 Phase 4 前移为 Linux beta 的核心能力；容器化开发环境则作为独立工作流建设，不能通过进入生产容器开发来代替。**

### 1.1 本轮确认的目标基线

后续方案按以下前提设计：

1. **宿主机是 Linux**：Docker Engine / Compose 或兼容 OCI 运行时负责 Curated 生命周期，Electron 和 Windows 托盘不进入服务器部署链。
2. **宿主机有 Intel 核显**：希望把 `/dev/dri` 中的 DRM render node 提供给 Curated，优先用于 H.264 HLS 转码；实际支持的解码 / 编码格式由 CPU 代际、宿主机内核驱动、容器用户态驱动和 FFmpeg 构建共同决定，不能只凭“Intel 核显”四个字静态假设。
3. **长期可能在 Linux 容器内开发**：需要可复现的前端 + Go + FFmpeg 开发容器、热更新、缓存卷、测试命令和 iGPU 调试能力；生产镜像继续保持最小、不可变、无编译工具。
4. **部署仍是单实例**：SQLite、上传会话、任务和 HLS session 不做多副本共享。

因此本文把工作拆为三条互相配合但不混用的链路：

| 链路 | 目标 | 镜像特征 |
|---|---|---|
| 生产运行 | Linux 主机长期托管 Curated | 最小运行时、非 root、只含 Curated + 前端 + FFmpeg / Intel 用户态运行库 |
| GPU 验证 | 证明 Intel 核显在目标主机与目标镜像中真实可用 | 可带 `vainfo`、FFmpeg 诊断和主动编码测试；验证完成后可独立为 debug target |
| 容器化开发 | 在 Linux 主机容器内写代码、跑 Vite / Go / 测试 | Node、pnpm、Go、Git、调试工具、命名缓存卷、源码 bind mount，可映射同一 iGPU |

当前项目已经拥有容器化最关键的基础：

- Vue 前端可构建为纯静态文件。
- Go 后端可同时托管 `/api` 与前端静态文件，运行时不需要 Node.js 或 Vite。
- 主数据库是单文件 SQLite，并已有自动 migration。
- release 构建支持通过 `CURATED_DATA_DIR` 把配置、数据库、缓存和日志放到程序目录之外。
- 后端使用纯 Go SQLite 驱动，不依赖系统 SQLite 或 CGO。
- HTTP 服务已处理 `SIGTERM` 上下文取消，并有 5 秒 HTTP graceful shutdown。
- 当前代码已经用 build tag / stub 隔离大部分 Windows 专属能力。

本次在 Windows 开发机上进行了实际交叉编译验证：

| 目标 | 构建参数 | 结果 |
|---|---|---|
| Linux x86-64 | `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags release` | 成功，二进制约 34.9 MB |
| Linux ARM64 | `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -tags release` | 成功，二进制约 32.8 MB |

这证明后端并非只是“代码看起来跨平台”，而是已经能生成常见服务器与 NAS 架构的 Linux release 二进制。

不过，当前仓库还没有 `Dockerfile`、Compose 文件、容器 CI 或容器运行模式。要达到可公开交付的容器版本，至少还要解决以下五类问题：

1. **跨系统路径迁移**：现有 Windows 数据库会保存 `D:\...` 一类绝对路径；Linux 容器需要 `/media/...`。当前 API 只能修改资料库标题，不能事务性替换资料库根路径及其派生资源路径。
2. **运行时能力识别**：托盘、Electron 目录选择、打开文件管理器、本机播放器、开机启动和 Windows `.exe` 自动更新在无桌面的 Linux 容器里无意义；目前部分功能只会执行失败，而不会统一显示为“不受支持”。
3. **远程访问安全**：PIN 默认关闭，CORS 当前会回显任意 `Origin` 并允许凭据，认证 cookie 未设置 `Secure`。因此当前后端不应不经保护直接暴露到公网。
4. **Linux Intel 媒体链路**：FFmpeg 软件转码可用，但当前硬件编码 profile 只为 Windows 和 macOS 生成；Linux 即使映射 `/dev/dri`，也仍只会回退到 `libx264`。这不是容器权限配置就能解决的问题，还要修改播放 profile、配置契约和能力探测。
5. **开发态数据隔离**：当前 `CURATED_DATA_DIR` 只在 `release` build 生效；普通 `go run` 仍使用仓库相对路径和根目录 `config/library-config.cfg`。若要把开发环境放进容器，需要补统一的数据根 / 设置文件覆盖机制。

综合判断：

| 目标场景 | 可行性 | 结论 |
|---|---:|---|
| 新建一个可信 LAN 内的单实例容器，使用新数据库 | 高 | 可直接进入 PoC |
| NAS / 家庭服务器长期运行，媒体目录挂载到容器 | 较高 | 补齐镜像、权限、备份、安全与降级能力后可发布 beta |
| 从现有 Windows 安装版携带完整数据库迁移 | 中 | 必须先实现或提供受控的路径迁移工具 |
| 依赖 HLS 软件转码 | 中高 | 功能可用，但需要评估 CPU、并发和散热 |
| Linux 主机 Intel 核显转码 | 中高（需开发） | 设备透传本身成熟；当前代码缺 Linux QSV/VAAPI profile、驱动探测和设备配置，完成后适合作为 beta 核心能力 |
| Linux 容器内开发 | 高（需工程化） | Vite 已监听 `0.0.0.0`，Go 可原生运行；需补 dev image、Compose、缓存卷、非 release 数据根与 GPU 调试入口 |
| 直接公网开放端口 | 低 | 当前安全边界不满足，必须放在 TLS 反向代理 / 身份代理后并加固应用侧 |
| 多副本、滚动扩容、共享同一数据库 | 低 | SQLite、内存任务、上传会话和 HLS 会话决定了当前只能单实例 |

## 2. 当前架构与容器映射

### 2.1 当前已经实现的运行链路

生产态的核心并不是 Electron 本身，而是：

```text
浏览器 / Electron BrowserWindow
          │
          │ HTTP，同源 /api
          ▼
Go HTTP 服务
  ├─ 托管 frontend-dist/
  ├─ REST API + SSE
  ├─ SQLite
  ├─ 扫描 / 刮削 / 目录监听
  └─ FFmpeg / ffprobe
```

Electron 只是桌面生命周期和目录选择壳；业务 API 仍走 Go HTTP 服务。因此容器版不需要把 Electron 放进容器，只需保留浏览器 Web 入口。

### 2.2 推荐的 Linux 主机目标架构

```text
浏览器 / 手机 / 平板
          │
          │ HTTPS（推荐）
          ▼
可选反向代理 / 身份代理
  Caddy / Nginx / Traefik / Tailscale
          │
          │ HTTP :8081
          ▼
Linux 宿主机
  ├─ 内核 Intel i915 / xe 驱动
  ├─ /dev/dri/renderD*（DRM render node）
  ├─ /srv/curated/data（本地持久数据）
  └─ /mnt/media（宿主机媒体挂载）
          │
          ▼
Curated 单容器、单实例
  ├─ /app/curated
  ├─ /app/frontend-dist/
  ├─ /dev/dri/renderD*（设备映射，不要求 privileged）
  ├─ Intel 用户态媒体驱动 + FFmpeg
  ├─ /data（读写、本地持久卷）
  │    ├─ config/
  │    ├─ data/curated.db
  │    ├─ cache/
  │    └─ logs/
  └─ /media（通常读写、宿主机媒体挂载）
       └─ library-a / library-b ...
```

这里推荐继续让 Go 服务直接托管静态前端，而不是再加入 Nginx 前端容器，原因是：

- 当前同源 `/api`、SSE、视频 Range、HLS 和大文件上传已经围绕单一 HTTP 服务设计。
- 少一个容器和一层内部代理，能减少 Range、流式上传、SSE buffering 与超时配置错误。
- 反向代理只在需要 TLS、域名、SSO 或公网入口时放在 Curated 外部。

### 2.3 Linux 宿主机与容器的职责边界

| 层 | 负责内容 | 不负责内容 |
|---|---|---|
| Linux 宿主机 | 内核、Intel `i915` / `xe` 驱动、DRM 设备、磁盘 / NAS 挂载、Docker 生命周期、主机监控 | 不运行 Curated Node / Go 开发依赖，不直接打开 Curated SQLite |
| Curated 生产容器 | Go 服务、静态前端、FFmpeg、Intel 用户态媒体驱动、SQLite 访问、转码 session | 不加载内核模块、不管理宿主机驱动、不获得 Docker socket |
| 反向代理 | TLS、域名、可选外层身份认证、SSE / Range / 上传代理 | 不拆分 Curated 前端和后端状态 |
| 开发容器 | 编译、热更新、测试、GPU 命令诊断 | 不复用生产 `/data`，不作为正式服务长期运行 |

Intel 核显能否使用的完整依赖链是：

```text
CPU / iGPU 代际
  -> Linux 内核 i915 / xe 驱动
  -> /dev/dri/renderD* 设备存在
  -> 容器用户拥有 render node 权限
  -> 容器内 Intel VA-API / oneVPL 用户态驱动正确
  -> 容器内 FFmpeg 编译启用了目标 hwaccel / encoder
  -> Curated 生成匹配该设备和 encoder 的参数
  -> 使用真实片源主动测试成功
```

其中任意一层失败都必须可诊断，并安全回退到软件转码；不能只检查 `/dev/dri` 存在就报告“硬件加速可用”。

## 3. 组件级可行性矩阵

| 能力 | 当前容器可用性 | 说明 / 迁移要求 |
|---|---|---|
| Vue 页面 | 可用 | 构建阶段必须显式设置 `VITE_USE_WEB_API=true`，不能依赖被 Git 忽略的本机 `.env`。 |
| Go HTTP API | 可用 | release 默认监听 `:8081`，Linux 默认运行模式是 `http`。 |
| 前端静态托管 | 可用 | 将 `dist/` 复制为二进制同目录下的 `/app/frontend-dist/`。 |
| SQLite | 可用 | 纯 Go 驱动、单连接写入；数据库应放本地 `/data` 持久卷，不应直接放 SMB/NFS。 |
| 数据库 migration | 可用 | 启动时自动执行；升级前仍需备份数据库。 |
| 资料库扫描 | 可用 | 容器内保存的资料库路径必须是 `/media/...` 形式的容器路径。 |
| 元数据刮削 / 资源下载 | 可用 | 需要 DNS、CA 证书和出站网络；代理地址中的 `127.0.0.1` 在容器中指容器自己。 |
| 本地封面 / 预览图 | 可用 | 缓存目录和媒体目录权限必须正确；迁移旧库时需处理数据库中的绝对路径。 |
| 视频 Range 直传 | 可用 | 同源服务天然适合；若加反向代理，必须保留 Range 头且避免不必要缓存。 |
| HLS remux / 软件转码 | 可用 | 运行镜像需包含 `ffmpeg` 与 `ffprobe`；转码时 CPU 和缓存 I/O 可能较高。 |
| Linux Intel 核显设备映射 | 容器层可行 | 映射 DRM render node 并补 render/video 附加组即可，不需要 `privileged`；设备名和组 GID 必须从目标主机发现。 |
| Linux Intel 硬件转码 | 代码层当前不可用，目标可行 | 代码只在 Windows 添加 NVENC/QSV/AMF，在 macOS 添加 VideoToolbox；Linux 只生成 `libx264`。需新增 QSV/VAAPI profile、主动探测和软件回退。 |
| SSE 任务事件 | 可用 | 反向代理需关闭响应 buffering，并提高长连接超时。 |
| 浏览器导入 / 断点上传 | 可用 | `/media` 必须可写；代理需允许大请求体并关闭请求 buffering。上传会话状态在内存中，容器重启会丢会话状态。 |
| 目录监听 | 条件可用 | 本地 bind mount 通常可用；SMB/NFS/FUSE 的 inotify 事件可能不可靠，应支持关闭监听并使用周期 / 手动扫描。 |
| 存储在线检测 | 基础可用 | Linux 只做路径存在性和可读性探测，没有 Windows 卷序列号级身份能力。 |
| PIN 锁 | 条件可用 | 后端 PIN + cookie 可工作，但还不足以单独承担公网身份认证。 |
| Electron 目录选择 | 不可用 | 普通浏览器无法获得服务器文件系统绝对路径；容器版需要用户手工输入 `/media/...` 或使用服务端目录浏览器。 |
| 打开文件管理器 / 定位影片 | 实质不可用 | 当前 Linux 路径会尝试 `xdg-open`，在无桌面的容器里会失败；UI 应按 runtime capability 隐藏。 |
| 后端启动本机播放器 | 实质不可用 | 会尝试在容器内启动 `mpv` 等进程；应在容器模式禁用。浏览器协议模板仍可作为客户端本机能力单独保留。 |
| 托盘 / 开机启动 | 不适用 | Docker restart policy 取代托盘常驻与 Windows Run 注册表。 |
| Windows 安装器自动更新 | 不适用且有误导风险 | 当前服务按 GitHub Release 选择 `.exe`，Linux release 仍可能显示下载 / 安装入口；容器版应改为“镜像更新由容器平台负责”。 |
| Connected Clients | 可用但需代理适配 | 反向代理后 `RemoteAddr` 会变成代理地址；若要显示真实客户端，需要受信任代理与转发头策略。 |
| Linux 容器化开发 | 基础可行 | Vite 已监听 `0.0.0.0`；需新增 dev image / Compose、命名缓存卷、开发数据卷和非 release `CURATED_DATA_DIR` 支持。 |

## 4. 镜像设计建议

### 4.1 使用多阶段构建

建议单独新增容器构建链，不复用现有 Windows release 组装流程。现有 `scripts/release/release_lib/build_steps.py` 会注入 `-H=windowsgui`、输出 `curated.exe`、组装 Electron runtime 和 Inno Setup 产物，它适合 Windows 桌面包，不适合 Linux 镜像。

推荐三阶段：

1. **frontend-builder**
   - Node 24 或满足 Vite 8 要求的受支持 Node 版本。
   - Corepack / pnpm 10。
   - `pnpm install --frozen-lockfile`。
   - 显式执行 `VITE_USE_WEB_API=true pnpm build`。
   - 可注入 `VITE_APP_VERSION`，但不要写死外部 API 地址，保持同源 `/api`。

2. **backend-builder**
   - `golang:1.25.4`。
   - `CGO_ENABLED=0`。
   - `go build -tags release`。
   - 用 `-ldflags` 注入 `BuildStamp` 和容器镜像版本。
   - 同时构建 `linux/amd64` 与 `linux/arm64`。

3. **runtime**
   - Debian slim 作为第一版比 Alpine / distroless 更稳妥，主要原因是 FFmpeg 包与运行诊断更简单。
   - 安装 `ca-certificates`、`ffmpeg`、`tzdata`、Intel 对应代际的 VA-API / oneVPL 用户态运行库，以及在采用 HTTP healthcheck 时所需的极小 HTTP 客户端。
   - 复制 Go 二进制到 `/app/curated`。
   - 复制前端产物到 `/app/frontend-dist/`。
   - `WORKDIR /app`，让现有静态文件和 FFmpeg 邻接查找逻辑保持可预测。
   - 设置 `CURATED_DATA_DIR=/data`。
   - 入口固定使用 `-mode http`，避免未来默认模式变化影响容器。

### 4.2 不建议的镜像设计

- 不要在运行镜像中安装 Node、pnpm、Vite 或 Electron。
- 不要把 SQLite、配置和缓存烘焙进镜像层。
- 不要把用户媒体 `COPY` 进镜像。
- 不要直接复制当前本机 `config/library-config.cfg` 作为公共默认配置；该文件可能含代理凭据、Windows 路径或本机命令。
- 不要把 Windows FFmpeg 二进制复制到 Linux 镜像；直接使用目标平台 FFmpeg 包或明确的 Linux 静态发行物。
- 不要把 Windows 安装包版本治理与容器镜像更新强行绑成同一套运行时行为。版本号可以统一，更新机制应分开。

### 4.3 Intel 运行镜像策略

Intel 媒体驱动不能只写成一个永远不变的 apt 包名。不同 Linux 发行版、CPU 代际和 FFmpeg 版本可能使用不同的 Intel media driver / oneVPL 组合，因此建议把镜像治理拆成：

1. **生产 target**：只保留已经在目标 Linux 主机验证过的运行库，不携带编译器和大批诊断工具。
2. **GPU debug target**：在同一 Dockerfile 中额外包含 `vainfo`、`ffmpeg` 完整诊断、`lspci` / DRM 查看工具，供部署前和驱动升级后检查。
3. **构建时门禁**：CI 至少检查 `ffmpeg -hwaccels` 和 `ffmpeg -encoders` 中包含预期的 `qsv` / `vaapi` 能力；这只证明 FFmpeg 构建支持，不等于宿主机设备已可用。
4. **运行时门禁**：目标主机上实际打开 render node，并执行短时编码测试；成功后才向 Curated 报告硬件 profile 可用。

推荐优先顺序不是在文档中永久写死“只用 QSV”或“只用 VAAPI”，而是：

```text
auto
  -> 主动验证 QSV H.264 编码，成功则优先
  -> 否则主动验证 VAAPI H.264 编码，成功则使用
  -> 否则标记硬件不可用并回退 libx264
```

理由：现有设置与 profile 已有 `qsv` 语义，扩展 Linux QSV 的改动较集中；VAAPI 则是 Linux DRM 原生、覆盖面较好的后备路径。最终选择必须以目标镜像中的实际 FFmpeg 和目标机器的主动测试为准。

Intel GPU runtime 不应通过浮动 `latest` 镜像隐式升级。正式发布至少固定：

- 基础发行版版本。
- FFmpeg 主版本或完整包版本。
- Intel 用户态媒体驱动版本。
- Curated 镜像 digest。

因为同一份 Curated Go 代码在 FFmpeg / 驱动变化后可能出现 encoder 名称仍存在、实际设备初始化却失败的情况。

## 5. 运行配置、存储与权限

### 5.1 推荐卷布局

| 容器路径 | 权限 | 用途 | 备份策略 |
|---|---|---|---|
| `/data` | 读写 | 配置、SQLite、缓存、日志 | 配置与数据库必须备份；缓存和日志可选 |
| `/media` | 通常读写 | 资料库、导入目标、NFO、封面及文件整理 | 媒体由用户现有备份策略管理 |
| `/tmp` | 临时读写 | FFmpeg 或系统临时文件 | 不备份，可使用 tmpfs |

当前 Curated 不只是“只读媒体索引器”：

- `organizeLibrary` 可能移动 / 重命名视频。
- 刮削可能在媒体旁写 NFO 和资源。
- 浏览器导入会把文件写入资料库根目录。
- 删除 / 恢复与上传 staging 会修改资料库。

因此不能简单把 `/media` 设为只读后仍承诺全部功能可用。如果未来要支持严格只读部署，应新增明确的 `readOnlyLibrary` 运行模式，在服务端统一关闭所有写文件 API，而不是只依赖 Docker mount 报权限错误。

### 5.2 SQLite 卷约束

- `/data/data/curated.db` 推荐位于宿主机本地 ext4、xfs、btrfs、ZFS dataset 或 Docker local volume。
- 不建议把 SQLite 文件直接放到 SMB / NFS / WebDAV / 云盘同步目录。
- 当前数据库只允许一个打开连接，能降低 SQLite busy 风险，但也意味着单实例是明确边界。
- 同一数据库禁止同时被 Windows 桌面实例和容器实例打开。
- 容器升级前先停止写入并备份数据库；至少保留最近一次可回滚镜像对应的数据库副本。

### 5.3 用户与文件权限

正式镜像不应长期以 root 写媒体目录。建议：

- 镜像内默认非 root 用户，或在 Compose 用 `user: "${PUID}:${PGID}"` 与宿主机媒体目录所有者对齐。
- 启动前验证 `/data` 可创建文件、SQLite 可写、所有资料库根可读；启用整理 / 导入时还需验证可写。
- Intel render node 的权限通常来自宿主机 `render` 附加组；如需要访问 `card*`，可能还需要 `video` 组。Compose 应使用宿主机实际数字 GID 做 `group_add`，不能假设所有发行版的 `render` GID 相同。
- `cap_drop: [ALL]`、`no-new-privileges:true`。
- Intel 核显只需映射必要的 DRM render node；不需要 privileged、host PID、host IPC 或 Docker socket。

### 5.4 概念性 Compose 形态

以下仅用于说明目标接口；正式落地时应由实际 `Dockerfile`、镜像名和 healthcheck 能力验证后再提交：

```yaml
services:
  curated:
    image: ghcr.io/<owner>/curated:<version>
    restart: unless-stopped
    user: "${PUID:-1000}:${PGID:-1000}"
    group_add:
      - "${RENDER_GID}" # 宿主机 render 组的数字 GID
      # 只有实际需要 card* 节点时再增加 VIDEO_GID
    environment:
      CURATED_DATA_DIR: /data
      TZ: Asia/Shanghai
    command:
      - -mode
      - http
      - -config
      - /data/config/app.json
    ports:
      - "8081:8081" # 仅 LAN；接本机反向代理时改绑 127.0.0.1
    devices:
      - "/dev/dri/renderD128:/dev/dri/renderD128"
    volumes:
      - /srv/curated/data:/data
      - /mnt/media:/media
    stop_grace_period: 30s
    security_opt:
      - no-new-privileges:true
    cap_drop:
      - ALL
```

建议的 `/data/config/app.json` 最小基线：

```json
{
  "httpAddr": ":8081",
  "databasePath": "/data/data/curated.db",
  "cacheDir": "/data/cache",
  "libraryPaths": [],
  "autoScanIntervalSeconds": 0,
  "libraryWatchEnabled": false,
  "player": {
    "hardwareDecode": false,
    "hardwareEncoder": "software",
    "nativePlayerEnabled": false,
    "streamPushEnabled": true,
    "ffmpegCommand": "ffmpeg"
  }
}
```

上面的 `app.json` 是当前代码可以接受的软件回退基线。完成 Intel 支持后，建议扩展现有 player 配置，而不是另造一套互不兼容的 GPU 配置：

```json
{
  "player": {
    "hardwareDecode": true,
    "hardwareEncoder": "auto",
    "hardwareDevice": "/dev/dri/renderD128",
    "hardwareFallback": true,
    "maxConcurrentTranscodes": 1,
    "nativePlayerEnabled": false,
    "streamPushEnabled": true,
    "ffmpegCommand": "ffmpeg"
  }
}
```

其中 `hardwareDevice`、`hardwareFallback` 和 `maxConcurrentTranscodes` 是**建议新增、当前尚未实现**的字段。在实现前不能直接写进 `app.json`，因为主配置启用了未知字段拒绝策略。`hardwareEncoder` 还应增加 `vaapi` 合法值，并同步后端 normalize、HTTP DTO、前端类型、设置页选项与测试。

说明：

- `libraryWatchEnabled=false` 是 NAS / 网络挂载的保守默认值；本地文件系统验证可靠后可开启。
- 资料库根应通过 UI 手工填写 `/media/...`，或在首次初始化配置中写入容器路径。
- 应把 `organizeLibrary` 的容器默认值单独确认。对首次 beta，建议默认关闭，待用户确认挂载与权限无误后再开启。

### 5.5 Linux 宿主机部署前检查

在写 Compose 前先在目标 Linux 主机记录以下事实，避免把驱动、设备名和 GID 猜进镜像：

```bash
uname -a
cat /etc/os-release
lspci -nn | grep -Ei 'vga|display'
ls -l /dev/dri
getent group render
getent group video
```

然后在宿主机或 GPU debug 容器中验证：

```bash
vainfo --display drm --device /dev/dri/renderD128
ffmpeg -hide_banner -hwaccels
ffmpeg -hide_banner -encoders | grep -E 'qsv|vaapi'
ffmpeg -hide_banner -decoders | grep -E 'qsv|vaapi'
```

检查结果应记录到部署台账：

- CPU / iGPU 型号和代际。
- 内核版本以及使用 `i915` 还是 `xe`。
- render node 路径。
- render / video 数字 GID。
- FFmpeg 版本与构建参数。
- 可用 H.264 / HEVC / AV1 decode、encode 能力。

不同 Intel 代际的 8-bit / 10-bit、HEVC、AV1 能力不同。Curated 不应仅根据设备厂商字符串推断支持矩阵，应以 FFmpeg 主动测试结果为准。

## 6. Windows 现有数据迁移

### 6.1 两种迁移策略

#### 策略 A：新数据库重新扫描

优点：

- 最简单，避免 Windows 路径进入 Linux。
- 可以快速验证容器本体。

缺点：

- 会丢失或难以自然恢复用户评分、收藏、播放进度、评论、PIN 会话、推荐状态、萃取帧等数据库状态。
- 即使影片 ID 扫描后碰巧稳定，也不能把它当作完整迁移保证。

适合 PoC，不适合作为已有用户的正式迁移方案。

#### 策略 B：复制数据目录并事务性改写路径

这是正式迁移推荐方案，但当前尚缺受支持工具。路径映射示例：

```text
D:\Media\JAV  ->  /media/jav
E:\Curated    ->  /media/curated
```

至少需要审计 / 迁移以下 SQLite 路径字段：

- `library_paths.path`
- `movies.location`
- `media_assets.local_path`
- `actors.avatar_local_path`
- `library_path_storage_bindings.root_path` 及原 Windows 卷身份字段
- `scan_items.path`（历史任务，可选择清理而非迁移）
- `app_update_status.downloaded_file_path`（应清空，不应映射 Windows installer）

同时要审计 `library-config.cfg` 中的：

- `logDir`
- `player.nativePlayerCommand`
- `player.ffmpegCommand`
- `proxy.url`，尤其是 `127.0.0.1` / `localhost`
- `launchAtLogin`
- 任何手工保存的 Windows 绝对路径

### 6.2 为什么当前“存储重绑”接口不够

现有 `storage-binding/rebind` 只重建资料库路径对应的存储设备身份，不会修改 `library_paths.path`，也不会级联更新影片、资源和演员缓存路径。现有 `PATCH /api/library/paths/{id}` 只修改显示标题。

因此，正式迁移前建议实现一个独立、可回滚的路径迁移能力，二选一：

1. `curated migrate-path --from <old-root> --to <new-root> --dry-run` CLI；或
2. 只对管理员开放的事务性资料库根迁移 API。

推荐 CLI，因为它可以在服务离线时执行，避免边扫描边改路径。应具备：

- `--dry-run` 输出命中行数和示例。
- 要求旧根和新根都是规范化绝对路径。
- 单事务更新所有相关表。
- 更新前自动生成数据库备份或明确要求备份存在。
- Windows `\` 与 Linux `/` 的分隔符转换。
- 清理旧存储 binding，并在新路径上重新探测。
- 迁移后校验每个 `movies.location` 都位于某个新资料库根下。
- 可生成迁移报告，便于回滚与人工抽查。

### 6.3 正式迁移顺序

1. 停止 Windows Curated，避免 SQLite 和媒体目录继续变化。
2. 备份完整用户数据目录和 `library-config.cfg`。
3. 记录每个 Windows 资料库根到容器根的映射。
4. 在宿主机挂载媒体，并从容器内验证 `/media/...` 可读 / 可写。
5. 复制数据库到新的 `/data/data/curated.db`，不要让两个实例共享同一文件。
6. 离线运行路径迁移 dry-run，人工检查命中范围。
7. 执行迁移并清理 Windows installer 状态、Windows 卷 binding 和桌面专属配置。
8. 启动容器，只做健康检查和只读浏览验证。
9. 抽查海报、预览图、直传播放、HLS、萃取帧和用户状态。
10. 最后才开启自动监听、整理、导入与删除能力。

## 7. 安全边界

### 7.1 当前风险

容器发布端口后，Curated 从“本机桌面后端”变成持续监听局域网或远程网络的服务。当前实现需要注意：

- PIN 默认关闭；关闭时所有业务 `/api/*` 都无需认证。
- PIN setup / unlock 是公开入口；如果在首次设置前暴露到不可信网络，存在被他人抢先初始化的风险。
- PIN 是隐私锁，不是完整账号、角色和审计系统。
- `lanRequiresPin` 当前只被保存和返回，认证中间件并未用它建立一条独立的“远程请求必须认证”策略；真正的保护条件仍是全局 `pin_enabled`。
- CORS 当前对任意请求 Origin 原样设置 `Access-Control-Allow-Origin`，并设置 `Access-Control-Allow-Credentials: true`。
- `curated_auth` 是 HttpOnly + SameSite=Lax，但未设置 `Secure`，应用本身也不终止 TLS。
- 当前未见专门的登录速率限制、反向代理可信 IP 配置或 CSRF token。
- 反向代理后客户端 IP 默认会被识别为代理的 `RemoteAddr`。

### 7.2 分阶段安全要求

**LAN alpha 最低要求：**

- 仅在受信任家庭 LAN 发布端口，或只绑定 `127.0.0.1` 后通过 Tailscale / 反向代理访问。
- 首次启动后立即初始化 PIN。
- 不做路由器公网端口转发。
- `/data` 权限只授予容器运行用户。

**可远程访问 beta 最低要求：**

- TLS 反向代理。
- 推荐外层 SSO / Basic Auth / OIDC 身份代理，PIN 作为应用内第二层保护。
- CORS 改为同源默认或显式 allowlist。
- 在 HTTPS / 可信代理场景为 auth cookie 设置 `Secure`。
- 登录 / PIN unlock 速率限制。
- 定义可信反向代理和 `X-Forwarded-For` / `Forwarded` 解析边界。
- 为首次初始化增加一次性 bootstrap secret、仅 loopback 初始化或文件式预配置方案。

**公网正式服务：**

- 在完成上述加固并做独立安全评审前，不建议支持。

## 8. 反向代理与流媒体注意事项

如果加入 Caddy、Nginx 或 Traefik，需要针对 Curated 的实际流量做配置，而不能只套普通 CRUD 应用模板：

- `/api/events`：关闭响应 buffering，允许长连接，避免 heartbeat 被缓存。
- `/api/import/movies` 与 `/api/import/movies/uploads/*`：允许大请求体，关闭请求 buffering，增加读写超时。
- `/api/library/movies/*/stream`：保留 `Range` / `If-Range` / `Content-Range` 行为，不做整段代理缓存。
- `/api/playback/sessions/*/hls/*`：允许连续小分片请求，避免过度缓存陈旧 playlist。
- 浏览器认证依赖 cookie，跨域拆分前后端会显著增加 CORS / SameSite 复杂度；推荐同域同源。
- Curated 当前以根路径和 `/api` 为约定，第一版不要部署到复杂的 URL 子路径前缀。

## 9. 单实例、备份与升级

### 9.1 为什么只能单实例

除 SQLite 外，以下状态也是进程内的：

- 当前任务管理器状态。
- Connected Clients 列表。
- 断点上传 session 状态。
- 活跃与最近 HLS session。
- SSE 事件订阅。

因此：

- `replicas` 必须为 1。
- 不要让两个容器共享同一 `/data`。
- 第一阶段不做 Kubernetes Deployment 横向扩容。
- 更新采用 stop → backup → replace image → start，而不是两个版本同时滚动。

### 9.2 备份建议

第一版至少提供一份运维文档和脚本，覆盖：

- 停止容器或进入应用静默写入窗口。
- 备份 `/data/config/`。
- 通过 SQLite backup API、`VACUUM INTO` 或停机复制备份 `/data/data/curated.db`。
- 可选备份 `/data/cache/`；通常可重建。
- 不备份日志或只做短期保留。
- 升级失败时恢复旧镜像和对应数据库备份。

不要在数据库持续写入时把普通文件复制当成唯一可靠备份策略。

### 9.3 更新机制

容器版的更新模型应是：

```text
镜像 registry 发布新 tag / digest
  -> 用户或 Watchtower / NAS UI 拉取
  -> 停止旧容器
  -> 备份数据库
  -> 启动新镜像并执行 migration
```

应用内 Windows installer 下载 / 执行入口在容器 runtime 应报告 `unsupported`，不能下载 `.exe` 到 Linux 数据卷后再尝试执行。

## 10. Linux Intel 核显转码方案

### 10.1 当前代码事实

当前已经具备：

- FFmpeg / ffprobe 媒体探测。
- 浏览器友好媒体 direct play。
- 满足条件时 HLS remux：`-c:v copy -c:a copy`。
- HLS 软件转码：`libx264 -preset veryfast -crf 17`。
- profile 顺序尝试：一个 profile 启动失败后会清理 session 目录并尝试下一个 profile。
- session 诊断已能记录最终成功的 `ProfileName`，并有 active / recent session API。

但 Intel Linux 支持仍有四个明确缺口：

1. 配置和前端接受 `qsv`，但 `buildTranscodeProfiles` 只在 Windows 生成 `h264_qsv`；Linux 选择 `qsv` 最终仍只有 `libx264`。
2. `vaapi` 尚未进入后端 normalize、前端类型或设置页选项。
3. `hardwareDecode=true` 当前把共享 `inputPrefix` 改为 `-hwaccel auto`，该前缀随后被 remux、硬件转码和软件 fallback 共用。不同 profile 对 frame format / device 的要求不同，不应共享这一套输入参数。
4. 当前没有检查 render node、文件权限、FFmpeg encoder、Intel 用户态驱动或实际设备初始化。

因此，“Compose 增加 `/dev/dri`”只是宿主机接入步骤，不等于 Curated 已经支持 Intel 转码。

### 10.2 推荐的后端能力模型

建议新增独立的 playback capability provider，不要让设置页直接猜运行环境。它负责：

- 解析最终使用的 FFmpeg 路径和版本。
- 枚举 `ffmpeg -hwaccels`、`-encoders`、`-decoders`。
- 枚举 Linux DRM render node，默认候选为 `/dev/dri/renderD*`，但不写死只有 `renderD128`。
- 检查当前进程对设备节点的打开权限。
- 在受控超时内执行 QSV / VAAPI 短时主动编码测试。
- 缓存最近一次探测结果，并允许从设置页人工重新检测。
- 将失败分成稳定的错误码，而不是只返回 FFmpeg stderr 文本。

建议增加受 PIN / 管理认证保护的接口：

```text
GET  /api/system/capabilities
POST /api/system/capabilities/playback/test
```

响应至少包含：

```json
{
  "runtime": "container",
  "os": "linux",
  "arch": "amd64",
  "ffmpeg": {
    "available": true,
    "version": "...",
    "path": "ffmpeg"
  },
  "videoAcceleration": {
    "configuredDevice": "/dev/dri/renderD128",
    "deviceAccessible": true,
    "qsv": { "available": true, "testedAt": "...", "errorCode": "" },
    "vaapi": { "available": true, "testedAt": "...", "errorCode": "" },
    "selectedEncoder": "qsv",
    "softwareFallback": true
  }
}
```

不要把完整宿主机文件系统、任意命令行或未脱敏的 stderr 暴露给普通客户端。详细诊断进入后端日志；API 只返回受控字段和短消息。

建议的错误分类：

- `GPU_DEVICE_NOT_FOUND`
- `GPU_DEVICE_PERMISSION_DENIED`
- `FFMPEG_NOT_FOUND`
- `FFMPEG_QSV_NOT_BUILT`
- `FFMPEG_VAAPI_NOT_BUILT`
- `INTEL_DRIVER_INIT_FAILED`
- `GPU_ENCODER_TEST_FAILED`
- `GPU_CODEC_UNSUPPORTED`
- `GPU_BUSY`

### 10.3 配置契约调整

保留现有配置以降低迁移成本，但补充以下能力：

| 字段 | 状态 | 建议语义 |
|---|---|---|
| `hardwareDecode` | 已有 | 是否允许对应硬件 profile 使用硬件解码；不再作为“是否生成硬件 encoder”的唯一开关 |
| `hardwareEncoder` | 已有，需扩展 | `auto / qsv / vaapi / software / ...`；Linux Intel 默认 `auto` |
| `hardwareDevice` | 新增 | Linux DRM render node，例如 `/dev/dri/renderD128`；空值时自动探测 |
| `hardwareFallback` | 新增 | 硬件启动失败时是否允许软件回退，容器默认 `true` |
| `maxConcurrentTranscodes` | 新增 | 限制需要重新编码的并发数；初始默认 `1`，remux 是否计入应单独定义 |

需要同步修改：

- `backend/internal/config.Config` 和 `library-config.cfg` merge / write。
- `config.NormalizeHardwareEncoderPreference`。
- playback manager `Config`。
- HTTP contracts 与 `src/api/types.ts`。
- `playback-settings-normalize.ts`。
- 设置页 encoder 选项和运行时 capability 展示。
- Mock adapter、文档和中英文文案。
- 配置、profile、回退和 API 单元测试。

UI 不应在 Linux 容器里继续展示 AMF / VideoToolbox 等不相关选项作为普通推荐。更好的呈现是：

- `自动（推荐）`
- `Intel Quick Sync（已检测 / 不可用）`
- `VA-API（已检测 / 不可用）`
- `软件 libx264`

其他平台选项只在对应 runtime capability 中显示。

### 10.4 按 profile 独立生成 FFmpeg 参数

当前共享 `inputPrefix` 的结构应拆开。推荐 profile 顺序：

```text
direct play（不启动 FFmpeg）
  -> remux_copy（不启用 hwaccel）
  -> h264_qsv_linux（仅 capability 测试成功时加入）
  -> h264_vaapi（仅 capability 测试成功时加入）
  -> libx264（无 hwaccel 的可靠软件回退）
```

实现边界：

- **remux**：不需要硬件解码，不能因为 `hardwareDecode=true` 自动加入 `-hwaccel auto`。
- **QSV**：显式绑定选定 render node，使用 QSV 能接受的像素格式和设备初始化方式；参数需按镜像内 FFmpeg 主版本验证。
- **VAAPI**：显式绑定 render node，正确处理 `format=nv12` / `hwupload` 或硬件 frame 流；不能直接复用软件 `-pix_fmt yuv420p` 参数块。
- **libx264**：不带任何 QSV / VAAPI 设备参数，保证驱动损坏或权限变化时仍可独立工作。
- **音频**：当前继续转 AAC 双声道；视频硬件后端不应改变 HLS 音频兼容目标。
- **seek**：保留现有快速 seek + 精确 seek 语义，但要分别验证 QSV / VAAPI 在 seek 后首片段和时间轴上的行为。
- **HLS readiness**：继续复用当前 playlist、首分片、第二分片检查，硬件 profile 只有通过同一 readiness 标准才算成功。

不建议在计划阶段永久固化一条未经目标机器验证的 FFmpeg 命令。实现时应把 QSV / VAAPI 参数生成器独立成纯函数，以目标镜像的 FFmpeg 版本和真实片源测试确定参数，并用单元测试固定最终 argv。

### 10.5 回退、熔断与并发

现有顺序回退循环可以复用，但需要加强：

- capability 已判定不可用的 profile 不进入候选列表，避免每次播放都等待超时。
- 运行中首次硬件失败时记录 profile attempt、稳定错误码和 stderr 摘要，然后尝试另一个硬件后端或软件。
- 连续多次相同驱动初始化失败后，对该 profile 做进程内短期熔断；用户手工重新检测或冷却到期后恢复。
- `lastSuccessfulProfile` 只能在同一设备和 capability revision 下复用；设备、FFmpeg、配置变化后清空。
- recent playback session 增加 `attempts[]`，记录尝试顺序、耗时和失败分类，便于判断“最终用了软件”是配置选择还是硬件故障。
- 增加全局 transcode semaphore，初始只允许一个真正的视频重编码 session；direct play 不占用，纯 remux 可单独定义更高上限。
- 容器收到 SIGTERM 时停止 FFmpeg，释放 semaphore，并在 `stop_grace_period` 内完成清理。

`hardwareFallback=false` 只适合调试或严格要求 GPU 的环境：硬件不可用时直接返回清晰错误，不能静默使用 CPU。生产家庭环境默认应为 `true`。

### 10.6 Intel 主机主动测试

能力列表只能说明 FFmpeg 编译时支持某个名字，主动测试才说明整条设备链可用。建议分两层：

1. **容器外预检**：用 `vainfo` 确认宿主机内核和用户态驱动基本正常。
2. **容器内测试**：在映射设备、指定非 root 用户和附加组后，运行 FFmpeg 生成的短视频或短时真实样本编码，确认输出非空、进程成功并使用预期 encoder。

测试动作必须：

- 最长数秒，受 context timeout 控制。
- 输出到 `/data/cache/diagnostics` 或临时目录，完成后删除。
- 不使用用户私人影片作为默认诊断素材；可用 FFmpeg test source。
- 同时测试设备初始化和 H.264 encode，不只运行 `ffmpeg -encoders`。
- 把完整命令与 stderr 写入受控日志，并对路径 / 凭据脱敏。

驱动或镜像升级后应重新运行。启动时可以做轻量被动探测，主动编码测试可在首次设置、用户点击“检测硬件加速”或 capability cache 失效时执行，避免每次容器重启都无条件启动 GPU 工作负载。

### 10.7 性能验收矩阵

至少准备以下合法测试素材：

| 样本 | 期望路径 | 重点指标 |
|---|---|---|
| 1080p H.264 + AAC MP4 | direct play | 不启动 FFmpeg、Range seek 正常 |
| 1080p H.264 + AAC MKV | remux | 使用 `remux_copy`、低 CPU、首帧和 seek 时间 |
| 1080p HEVC 8-bit | Intel transcode | QSV / VAAPI H.264 输出、GPU busy、CPU、实时速度 |
| 1080p HEVC 10-bit | Intel transcode 或明确不支持 | 按 iGPU 代际验证，不允许错误宣称 |
| 4K HEVC 样本 | 能力测试，不作为所有设备硬门槛 | 温度、GPU/CPU、实时速度、内存、首帧 |
| 不支持的 codec / profile | 软件回退或清晰失败 | 回退耗时、错误分类、UI 提示 |

每个样本记录：

- descriptor decision 与最终 `transcodeProfile`。
- 首个 playlist、首分片、可播放首帧耗时。
- seek 后恢复耗时。
- FFmpeg 实时速度。
- 宿主机 CPU、容器 CPU / 内存。
- `intel_gpu_top` 或等价工具显示的 Video / VideoEnhance 利用率。
- 连续播放 30 分钟的稳定性、温度和 session 清理。

性能门槛应在知道具体 Intel CPU 型号后确定。计划阶段可以先以“单路 1080p HEVC → H.264 必须持续高于实时速度，且确实产生 GPU video engine 利用率”为 beta 基线，而不是预先承诺任意 Intel 核显都能做 4K 多路转码。

### 10.8 驱动异常时的运维行为

需要覆盖以下真实故障：

- `/dev/dri` 未映射。
- 映射了错误 render node。
- 宿主机 render GID 变化。
- 容器内缺 Intel 用户态驱动。
- FFmpeg 更新后 QSV / VAAPI 参数不兼容。
- iGPU 被 BIOS 禁用或宿主机内核没有创建设备。
- iGPU 支持解码但不支持目标编码格式。
- GPU reset、设备忙或长时间转码失败。

这些故障不能导致整个 Curated 启动失败。默认行为是：应用健康、direct play / 扫描可用、设置页明确显示硬件不可用、HLS 在允许时回退软件；只有用户选择 `hardwareFallback=false` 时，相关转码请求才快速失败。

## 11. Linux 容器化开发环境

### 11.1 生产容器与开发容器必须分开

后续“在 Linux 主机的容器内工作”应解释为使用专门的 dev container，而不是 `docker exec` 进入生产容器安装 Go、Node 或修改源码。

| 维度 | 生产容器 | 开发容器 |
|---|---|---|
| 源码 | 不挂载，镜像内只有构建产物 | 仓库 bind mount 到 `/workspace` |
| 工具链 | 无 Node / Go 编译器 | Go 1.25.4、Node、pnpm、Git、FFmpeg、调试工具 |
| 数据 | `/srv/curated/data` 正式数据 | 独立 named volume，禁止复用生产 SQLite |
| 媒体 | 正式 `/mnt/media`，按功能读写 | 优先测试素材；挂正式媒体时默认只读 |
| GPU | 只映射运行所需 render node | 映射同一 render node 并附带 `vainfo` / FFmpeg 诊断 |
| 进程 | 固定 Curated server entrypoint | 开发者在两个终端分别运行 Go 与 Vite，或使用可替换的开发编排 |
| 安全 | 最小权限、无 Docker socket | 仍不默认挂 Docker socket；需要构建镜像时从宿主机执行 Docker |

这样可以保证生产镜像仍然可复现、可回滚，开发工具升级也不会污染正式服务。

### 11.2 建议新增的开发资产

```text
.devcontainer/
  devcontainer.json          # 可选：VS Code /兼容编辑器入口
  Dockerfile                 # 或复用根 Dockerfile 的 dev target
compose.yaml                 # 生产服务
compose.dev.yaml             # 开发覆盖
docker/
  app.json                   # 生产配置示例
  app.dev.json               # 开发配置示例
  entrypoint.sh              # 仅确有初始化需求时添加
```

如果希望减少重复，更推荐一个多 target Dockerfile：

- `frontend-builder`
- `backend-builder`
- `runtime`
- `gpu-debug`
- `dev`

`dev` target 应包含：

- Go 1.25.4 和 `gopls` 等必要工具，版本固定。
- 满足 Vite 8 的 Node 版本、Corepack 和 pnpm 10。
- FFmpeg、ffprobe、`vainfo` 及 Intel 用户态运行库。
- Git、CA、curl 和最小 shell 工具。
- 与宿主机用户 UID/GID 对齐的非 root 用户。

不建议无边界地装入所有全局 npm / Go 工具；工具清单和版本应进 Dockerfile，避免开发容器变成不可复现的个人工作站。

### 11.3 开发 Compose 基线

概念形态：

```yaml
services:
  curated-dev:
    build:
      context: .
      target: dev
    working_dir: /workspace
    user: "${PUID:-1000}:${PGID:-1000}"
    group_add:
      - "${RENDER_GID}"
    environment:
      CURATED_DATA_DIR: /data
      VITE_USE_WEB_API: "true"
      TZ: Asia/Shanghai
    command: ["sleep", "infinity"]
    ports:
      - "5173:5173"
      - "8080:8080"
    devices:
      - "/dev/dri/renderD128:/dev/dri/renderD128"
    volumes:
      - .:/workspace
      - curated-dev-node-modules:/workspace/node_modules
      - curated-dev-pnpm-store:/pnpm/store
      - curated-dev-go-build:/home/dev/.cache/go-build
      - curated-dev-go-mod:/go/pkg/mod
      - curated-dev-data:/data
      - /mnt/media-test:/media:ro

volumes:
  curated-dev-node-modules:
  curated-dev-pnpm-store:
  curated-dev-go-build:
  curated-dev-go-mod:
  curated-dev-data:
```

说明：

- Go build cache、Go module cache、pnpm store 和 `node_modules` 使用命名卷，不写进仓库；符合现有构建测试规则对仓库内缓存的限制。
- 测试素材优先使用独立 `/mnt/media-test`。如果必须调试写入、整理或导入，再显式改为受控读写挂载。
- Linux 宿主机上的原生 bind mount 通常能提供可靠的 Vite 文件监听，不需要默认启用轮询。
- Vite 已监听 `0.0.0.0:5173`。浏览器通过 Linux 主机 IP 访问时，前端可继续走 Vite 的同源 `/api` proxy 到同容器 `127.0.0.1:8080`。
- 不建议一开始引入复杂 supervisor。开发者可在两个 dev container terminal 中分别启动前后端；若后续需要一键启动，再增加明确的 dev script。

### 11.4 开发态数据目录缺口

当前 `datapaths_dev.go` 的 `curatedDataRoot()` 固定返回空字符串，所以 `CURATED_DATA_DIR=/data` 在普通 `go run` 下没有效果；`DefaultLibrarySettingsPath()` 仍会回到仓库根 `config/library-config.cfg`。

建议调整为：

- 非 release 构建在**显式设置** `CURATED_DATA_DIR` 时也使用该路径。
- 未设置时继续保留当前 repo-relative 默认行为，不破坏 Windows 本地开发。
- 或新增更细的 `CURATED_LIBRARY_SETTINGS_PATH`，但应避免数据库、缓存、日志和业务设置各有一套互相冲突的覆盖方式。

推荐优先让 `CURATED_DATA_DIR` 跨 build tag 保持一致：

```text
dev，无环境变量   -> 当前 backend/runtime + repo config 行为
dev，有环境变量   -> /data/config、/data/data、/data/cache、/data/logs
release            -> 保持当前 /data 或 OS 用户数据目录行为
```

这样 dev container 可以完全隔离本机 `config/library-config.cfg`、开发 SQLite 和日志。

### 11.5 容器内标准开发流程

首次进入 dev container：

```bash
pnpm install --frozen-lockfile
```

终端 1：

```bash
cd /workspace/backend
go run ./cmd/curated -mode http -config /data/config/app.dev.json
```

终端 2：

```bash
cd /workspace
pnpm dev
```

检查与测试继续遵循仓库统一命令：

```bash
pnpm typecheck
pnpm lint
pnpm test
pnpm build

cd /workspace/backend
go test ./...
```

GPU 调试在同一个 dev container 中执行 `vainfo`、FFmpeg capability 和主动编码测试，确保开发时看到的用户态驱动与生产 runtime target 同源。生产镜像最终仍要单独 build 并做 smoke test，不能因为 dev container 可用就跳过生产镜像验证。

### 11.6 开发数据与密钥安全

- dev container 使用独立 SQLite，绝不挂生产 `/srv/curated/data`。
- 开发代理地址、PIN、GitHub token 等通过未跟踪的 `.env.dev.local`、Docker secret 或宿主机环境注入，不写进镜像和 Compose 示例。
- 不把宿主机 Docker socket 默认挂入开发容器；确需容器内构建时，单独评估 rootless BuildKit / 远程 builder，而不是直接给开发容器宿主机 root 等价权限。
- 调试真实媒体时优先只读；需要测试删除 / 整理时使用副本。
- `.devcontainer` 只描述环境，不改变仓库规定的 pnpm / Go 工作目录和测试命令。

## 12. 建议实施阶段

### Phase 0：目标 Linux 主机盘点与 Intel GPU 透传 spike

目标：在改业务代码前确认目标硬件、驱动、设备和镜像 FFmpeg 组合成立。

- 记录发行版、内核、CPU / iGPU 型号、`i915` / `xe`、DRM 节点和组 GID。
- 在宿主机运行 `vainfo`，确认驱动基本正常。
- 构建临时 `gpu-debug` target，映射 render node 并以目标非 root 用户运行。
- 验证容器内 `vainfo`、FFmpeg hwaccel / encoder 列表和短时 H.264 主动编码。
- 记录 QSV、VAAPI 哪一条链在该机器上真实成功，以及所需用户态包版本。
- 用一份真实但可公开 / 合法的 HEVC 测试素材完成一次手工 FFmpeg 转码。

退出标准：至少 QSV 或 VAAPI 有一条在目标主机与目标容器中完成 H.264 编码；如果都失败，先解决宿主机 / 驱动 / 镜像问题，不进入 Curated profile 开发。

工作量粗估：0.5–1.5 人日，受 Linux 主机驱动现状影响。

### Phase 1：基础生产容器 PoC

目标：证明不依赖 Electron 的 Curated server 镜像能长期启动。

- 新增多 target `Dockerfile`、`.dockerignore` 与生产 Compose。
- 显式以 `VITE_USE_WEB_API=true` 构建前端。
- 构建 `CGO_ENABLED=0` 的 Linux release 后端。
- runtime 安装 CA、FFmpeg、时区和 Phase 0 确认的 Intel 用户态运行库。
- `/data`、`/media`、render node 和附加组挂载。
- 固定 `-mode http`，健康检查 `GET /api/health`。
- 使用全新数据库验证持久化、扫描、direct play、remux 和软件 fallback。
- 首次只验证 `linux/amd64`；Intel 核显目标通常是该架构，ARM64 镜像不与 Intel GPU 目标强绑定。

工作量粗估：1–2 人日，不含 registry CI。

### Phase 2：Curated Intel QSV / VAAPI 核心实现

目标：Curated 自己能够探测、选择、使用并诊断 Intel 核显，而不是依赖手工 FFmpeg 命令。

- 新增 playback capability provider 与受保护的检测 API。
- 扩展 player 配置、DTO、前端类型和设置页；加入 `vaapi`、设备、软件回退和并发限制。
- 重构 profile 参数生成，移除跨 remux / hardware / software 共用的 `-hwaccel auto` 前缀。
- 实现 Linux QSV 与 VAAPI H.264 profile，保留 `libx264` 独立回退。
- 复用现有 profile 启动 fallback，增加 attempts、错误分类、熔断和 capability revision。
- 增加全局转码并发控制。
- 用 Phase 0 的目标主机执行单元、集成、seek、HLS readiness 和长时播放测试。
- Settings 显示实际设备、FFmpeg 版本、已验证后端和当前 session profile。

退出标准：单路目标样本持续高于实时速度，GPU video engine 有明确利用率，硬件故障可快速回退软件且不影响应用健康。

工作量粗估：4–8 人日；FFmpeg 参数与 Intel 代际兼容问题可能扩大测试时间。

### Phase 3：Linux 容器化开发环境

目标：日常前后端开发、测试和 Intel GPU 调试可在 Linux dev container 内完成。

- 新增 `dev` target、`compose.dev.yaml` 和可选 `.devcontainer/devcontainer.json`。
- 让显式 `CURATED_DATA_DIR` 在非 release 构建中也生效。
- 为 pnpm store、`node_modules`、Go build cache、Go module cache 和开发数据建立命名卷。
- 保持源码 bind mount，暴露 5173 / 8080，验证 Vite HMR。
- 映射 render node，确保 dev / gpu-debug / runtime 使用同一类用户态驱动基线。
- 固化容器内 `pnpm typecheck / lint / test / build` 与 `go test ./...`。
- 验证开发容器不接触生产 SQLite，真实媒体默认只读。

工作量粗估：2–4 人日，取决于编辑器集成和 UID/GID 兼容范围。

### Phase 4：可信 LAN beta

目标：让 Linux 主机作为家庭服务器稳定运行 Curated。

- 定义 `container/server` runtime capability。
- 容器模式隐藏 / 禁用 reveal、后端 native player、launch-at-login、Windows installer 更新。
- 明确资料库路径是容器路径，并改进设置页提示。
- 验证目标媒体文件系统上的扫描、写入、删除、导入和 fsnotify；不可靠时启用周期扫描。
- 增加 SQLite 备份 / 恢复和镜像回滚流程。
- 默认要求 PIN，限制监听 / 发布范围。
- 验证 SSE、Range、HLS、长上传、Intel 转码和正常 SIGTERM 停机。
- 连续运行和转码压力测试，记录温度、CPU、GPU、内存和 HLS session 清理。

工作量粗估：3–6 人日。

### Phase 5：Windows 数据正式迁移

目标：现有桌面用户可保留数据库状态迁入 Linux 容器。

- 实现路径迁移 CLI / 事务工具与 dry-run。
- 覆盖全部路径字段及 Windows 配置清理。
- 增加迁移前备份、迁移报告和回滚流程。
- 使用真实副本验证海报、预览、播放、萃取帧和用户数据。
- 禁止桌面实例与容器实例同时使用同一数据副本。

工作量粗估：3–5 人日；多资料库、多盘符和历史脏数据需要额外测试。

### Phase 6：镜像发布与远程访问加固

目标：可以在 GHCR 等 registry 发布可追踪 beta / stable 镜像。

- CI 构建目标架构 manifest；Intel GPU 集成测试仍在自托管 Linux runner 上执行，不能由普通无 GPU runner 替代。
- 镜像 tag 同时提供产品版本和不可变 commit SHA / digest。
- 固定 FFmpeg / Intel 用户态驱动，生成 SBOM、漏洞扫描和镜像签名。
- CORS allowlist、Secure cookie、可信代理、登录速率限制。
- 提供 Caddy / Nginx 示例并验证 SSE、上传、Range。
- 明确数据库升级与镜像回滚兼容策略。

工作量粗估：3–6 人日，不含独立安全审计。

## 13. 上线验收清单

### 13.1 构建与镜像

- [ ] 干净构建上下文中前端确定使用 Web API，不依赖开发机 `.env`。
- [ ] `linux/amd64` 与目标架构二进制可启动。
- [ ] 镜像内有可执行的 `ffmpeg` 和 `ffprobe`。
- [ ] `/app/frontend-dist/index.html` 存在，任意前端路由可 SPA fallback。
- [ ] 镜像不含 Node、Electron、源媒体、本机配置和凭据。
- [ ] 版本、commit 和构建时间可由 `/api/health` 追踪。

### 13.2 运行与存储

- [ ] `CURATED_DATA_DIR=/data` 时数据库、配置、缓存和日志都落在持久卷。
- [ ] 非 root 用户可写 `/data` 与需要写入的资料库。
- [ ] `/data` 为空时可首次启动并自动 migration。
- [ ] 重建容器后配置、数据库和用户状态仍存在。
- [ ] 同一 `/data` 不会被第二实例并发打开。
- [ ] SIGTERM 后服务停止，无残留 FFmpeg 子进程，数据库可再次打开。

### 13.3 业务功能

- [ ] 添加 `/media/...` 资料库并完成扫描。
- [ ] 封面、头像、预览图可显示。
- [ ] MP4 Range 直传可 seek。
- [ ] MKV 等目标样本能 remux 或软件 HLS 播放。
- [ ] SSE 任务进度可持续接收。
- [ ] 大文件断点上传可完成；重启导致的 session 丢失行为有清晰提示。
- [ ] 导入、整理、删除 / 恢复只作用于预期挂载目录。
- [ ] 网络存储在关闭 fsnotify 时仍可通过手动 / 周期扫描工作。

### 13.4 Intel 核显

- [ ] 目标 Linux 主机记录了 CPU / iGPU、内核、驱动、DRM 节点和 render/video GID。
- [ ] 非 root 生产用户能打开选定 render node，无需 privileged。
- [ ] 容器内 `vainfo` 能针对 render node 返回能力。
- [ ] 容器内 FFmpeg 构建包含计划使用的 QSV / VAAPI hwaccel、decoder 和 H.264 encoder。
- [x] Curated 在 NAS 原生和临时派生镜像中执行短时试编码，并通过真实 HLS 起播检查。
- [ ] 1080p HEVC 目标样本最终使用 `h264_qsv` 或 `h264_vaapi`，GPU video engine 有可观测利用率。
- [x] remux profile 不因开启硬件加速而加入不必要的 hwaccel 参数。
- [x] libx264 profile 不携带 QSV / VAAPI 设备参数。
- [ ] 设备未映射、组权限错误、驱动缺失和不支持 codec 时均产生稳定错误码并按设置回退。
- [ ] 最大并发转码限制有效，超限行为明确，不会把主机拖入失控负载。
- [ ] seek、首分片、长时间播放、容器停止和 FFmpeg 子进程清理通过验收。

### 13.5 容器化开发

- [ ] dev container 使用独立数据卷，无法误开生产 SQLite。
- [ ] pnpm / Go 缓存均在命名卷或容器用户目录，不写入仓库。
- [ ] Vite 从另一台 LAN 客户端通过 Linux 主机 `5173` 可访问，HMR 正常。
- [ ] Go API 在 `8080` 可用，Vite `/api` proxy、SSE、上传和播放调试正常。
- [ ] 显式 `CURATED_DATA_DIR=/data` 在 `go run` 下生效，设置写回不污染仓库根 `config/`。
- [ ] dev container 中可执行完整前端检查和 `go test ./...`。
- [ ] dev / gpu-debug / runtime 的 FFmpeg 与 Intel 驱动基线可追踪，避免“开发可用、生产不可用”。
- [ ] 默认不挂 Docker socket，真实生产媒体默认不以读写方式进入开发容器。

### 13.6 安全与运维

- [ ] 未配置 PIN 的实例不会暴露到不可信网络。
- [ ] 远程入口使用 HTTPS，并有外层身份控制或明确的受信任网络边界。
- [ ] CORS、cookie、可信代理与速率限制达到选定发布级别。
- [ ] Windows updater、reveal、后端 native player 在容器模式不显示为可用。
- [ ] 数据库有可恢复的备份，并实际演练过恢复。
- [ ] 反向代理下 SSE、Range、HLS 和上传均通过验收。

## 14. Go / No-Go 建议

### 建议 Go

- 立项做单容器 PoC。
- 首发定位为 Linux 主机上的单节点、单用户 / 家庭、可信 LAN server mode。
- 保持 Go 同时托管前端和 API 的单容器形态。
- 先做目标 Linux 主机 Intel GPU 透传 spike，再实现 Curated QSV / VAAPI 能力；Intel 核显不再放到不确定的远期可选项。
- 先支持新数据库、direct play、remux、Intel 单路硬件转码和软件回退，再处理完整 Windows 数据迁移。
- 建立独立 dev container，使后续日常开发能在 Linux 容器内完成，同时保持生产镜像最小化。
- 生产目标优先 `linux/amd64`；已能编译的 `linux/arm64` 可继续纳入 CI，但它不是本次 Intel 核显主线的发布门槛。

### 条件 Go

- 携带现有 Windows 数据迁移：路径迁移工具与备份 / 回滚完成后再开放。
- NAS 网络挂载：针对目标协议验证扫描与 fsnotify；不可靠时默认使用周期扫描。
- Intel HLS：必须在目标 CPU 代际、目标 Linux 内核、目标 FFmpeg / 驱动镜像组合上主动测试。
- 4K、多路并发、HEVC 10-bit 或 AV1：按具体 iGPU 能力单独承诺，不能由 1080p H.264 测试外推。

### 当前 No-Go

- 未启用认证和 TLS 就直接公网开放。
- 多副本共享 SQLite。
- 只映射 `/dev/dri`、没有 Curated profile 和主动测试就宣称 Linux GPU 硬件转码已支持。
- 在没有路径迁移工具的情况下直接复制 Windows SQLite 并让用户手工修库。
- 在容器里继续提供 Windows `.exe` 自动安装或服务器端桌面操作入口。
- 进入生产容器安装编译器、修改源码或把生产 `/data` 当开发数据库。

## 15. 最终判断

Curated 容器化不是一次架构重写。核心运行形态已经非常接近容器友好的单体服务：静态 SPA、Go HTTP、SQLite、外置数据目录和 FFmpeg。针对已经明确的 Linux 主机目标，推荐同时建设三个清晰边界：**不可变的生产 Server runtime、可主动验证 Intel 核显的 GPU capability 层、与生产数据完全隔离的 dev container**。

Intel 核显链路的关键不是 Compose 中多写一行 `/dev/dri`，而是把宿主机驱动、容器用户态驱动、设备权限、FFmpeg 构建、Curated profile、真实编码测试和软件回退连成一条可诊断链。现有 playback manager 已有 profile 顺序回退和 session readiness 检查，这是很好的复用基础；需要重构的是 profile 参数和能力选择，而不是推翻播放器架构。

如果目标是先在这台 Linux 主机上运行，建议执行顺序是：**主机 / GPU spike → 基础生产镜像 → Curated Intel profile → dev container → LAN beta → Windows 数据迁移与镜像发布**。这样最早暴露硬件与驱动风险，也能让后续开发逐步迁入同一台 Linux 主机，而不污染正式服务。

## 16. 目标 Linux 主机调试容器准备

### 16.1 是否现在就需要创建容器

需要目标主机上的真实容器测试，但不建议一开始就创建正式 Curated 容器。推荐按以下顺序准备：

1. 先采集宿主机发行版、内核、CPU / iGPU、DRM 设备、设备组和 Docker 版本信息。
2. 确认宿主机能够直接访问 Intel 核显；如果宿主机上的 `vainfo` 已经失败，先修复内核或宿主机驱动，不进入容器排查。
3. 创建一个不挂生产数据的临时 `gpu-debug` 容器，只验证设备透传、用户态驱动、FFmpeg QSV / VAAPI 和一次真实硬件编码。
4. `gpu-debug` 验证通过后，再据此固定 Curated 的 runtime / dev 镜像依赖和 Compose 权限模型。

因此，当前最有价值的准备不是先启动一个长期运行、拥有大量权限的通用容器，而是准备宿主机信息和一个可以随时重建、用途单一的 GPU 验证容器。

### 16.2 远程协作方式

仅仅在目标主机上启动容器，并不会自动让 Codex 获得该主机或容器的访问能力。可选协作方式按复杂度从低到高排列如下：

- 用户在目标主机运行本节命令，把输出返回到当前任务；适合完成第一轮主机与 GPU 盘点。
- 在目标 Linux 主机克隆本仓库，并将 Codex 工作区 / 终端连接到该工作目录；适合后续反复构建、修改和验证。
- 使用 SSH 连接目标主机；应预先创建受限的非 root 开发用户，使用密钥和主机别名，不要在对话中发送密码或私钥。该用户只有确有需要时才加入 `docker` 组，因为 Docker daemon 访问通常近似宿主机 root 权限。

无论采用哪种方式，调试容器都不需要 SSH server；调试入口应使用宿主机上的 `docker compose exec gpu-debug bash` 或等价命令。

### 16.3 第一轮宿主机预检

在创建镜像前，先在目标 Linux 主机执行并保存以下输出：

```bash
uname -a
cat /etc/os-release
lscpu
lspci -nn | grep -Ei 'vga|display'
ls -l /dev/dri
getent group render
getent group video
docker version
docker compose version
```

如果宿主机已经安装 `vainfo` 和 FFmpeg，再执行：

```bash
vainfo --display drm --device /dev/dri/renderD128
ffmpeg -hide_banner -hwaccels
ffmpeg -hide_banner -encoders | grep -E 'qsv|vaapi'
ffmpeg -hide_banner -decoders | grep -E 'qsv|vaapi'
```

注意事项：

- `/dev/dri/renderD128` 是常见 render node，但不是应写死的唯一值；必须先查看实际的 `/dev/dri/renderD*`。
- 新一代 Intel 平台通常使用 `iHD` / Intel media driver，老平台可能需要 i965；镜像包不能在不知道 CPU 代际和 Linux 发行版时提前写死。
- `ffmpeg -encoders` 中出现 `h264_qsv` 或 `h264_vaapi` 只代表 FFmpeg 编译时包含对应接口，不代表当前设备、驱动和权限链路真的可用。
- 如果系统使用 `xe` 而不是 `i915`，需要记录实际内核驱动和内核版本，不能套用只针对 `i915` 的排障结论。

第一轮需要回传的最小信息是上述命令输出；如果命令不存在，也应保留 `command not found` 信息，这有助于确定宿主机应补包还是只在调试镜像内补包。

### 16.4 临时调试目录与 Compose 基线

建议在目标主机建立独立目录，不与生产目录和生产数据卷混用：

```text
curated-gpu-debug/
├── Dockerfile.gpu-debug
├── compose.gpu-debug.yaml
└── samples/
```

`samples/` 只放可公开或合法使用的短测试素材。初始 Compose 可以采用以下安全基线；实际 render node 和 GID 由宿主机预检结果填写：

```yaml
services:
  gpu-debug:
    build:
      context: .
      dockerfile: Dockerfile.gpu-debug
    user: "${PUID:-1000}:${PGID:-1000}"
    group_add:
      - "${RENDER_GID}"
    devices:
      - "${DRI_RENDER_NODE:-/dev/dri/renderD128}:${DRI_RENDER_NODE:-/dev/dri/renderD128}"
    volumes:
      - ./samples:/samples:ro
    tmpfs:
      - /work:mode=1777,size=2g
    command: ["sleep", "infinity"]
    stdin_open: true
    tty: true
    cap_drop:
      - ALL
    security_opt:
      - no-new-privileges:true
```

目标主机可以按实际设备生成未提交版本的 `.env`：

```bash
id -u
id -g
stat -c '%g' /dev/dri/renderD128
```

对应变量示例：

```dotenv
PUID=1000
PGID=1000
RENDER_GID=993
DRI_RENDER_NODE=/dev/dri/renderD128
```

这里应填数字 GID，而不是假定所有发行版中的 `render` 组都使用同一编号。多数转码只需要 render node；只有验证结果表明确实需要访问 `/dev/dri/card*` 时，才增加该设备和宿主机 `video` 组的数字 GID。

### 16.5 `gpu-debug` 镜像内容

调试镜像选择与目标生产镜像相同系列的 Debian / Ubuntu 基础镜像，并至少包含：

- CA certificates；
- `ffmpeg` 与 `ffprobe`；
- `vainfo`；
- 与目标 Intel 代际匹配的 VA-API / oneVPL 用户态运行库；
- `bash`、`procps`、`pciutils` 等最小诊断工具；
- 可选的 `intel-gpu-tools`，用于在宿主机或具备所需设备权限的诊断环境中观察 video engine 利用率。

宿主机负责内核 DRM 驱动和设备节点，容器负责 FFmpeg 与 Intel 用户态媒体驱动。容器不需要安装内核模块，也不应尝试在容器里加载或替换宿主机内核驱动。

具体基础镜像 tag、Intel 驱动包名和 FFmpeg 来源，应在收到发行版、CPU 代际和 `vainfo` 输出后确定。调试镜像确定可用后应固定版本或 digest，避免同一 Dockerfile 随软件源更新后产生不可追踪的 GPU 行为差异。

### 16.6 两阶段权限验证

为了快速区分驱动问题与非 root 权限问题，临时容器按两轮验证：

1. **诊断轮**：临时覆盖为容器 root，但仍只映射选定 render node，不使用 `privileged`。验证 `vainfo`、FFmpeg 能力和一次短编码。若这一轮失败，优先排查设备、内核、用户态驱动或 FFmpeg 构建。
2. **正式权限轮**：恢复目标非 root UID / GID 和 `group_add: RENDER_GID`，重复完全相同的测试。若 root 成功、非 root 失败，问题集中在设备节点和附加组权限。

诊断轮可使用 Compose override 或一次性命令设置 `user: "0:0"`，测试结束后立即恢复；不应为了绕过权限问题把 `privileged: true` 留在配置中。

### 16.7 容器内验收步骤

容器启动后至少执行：

```bash
id
ls -l /dev/dri
vainfo --display drm --device /dev/dri/renderD128
ffmpeg -hide_banner -version
ffmpeg -hide_banner -hwaccels
ffmpeg -hide_banner -encoders | grep -E 'qsv|vaapi'
ffmpeg -hide_banner -decoders | grep -E 'qsv|vaapi'
```

然后使用 `samples/` 中的短视频分别执行候选 QSV / VAAPI 硬件编码，并检查：

- FFmpeg 返回码为 0，日志表明实际初始化了预期硬件设备和 encoder；
- 生成文件可被 `ffprobe` 读取，codec、分辨率、帧数和时长符合预期；
- 编码期间 Intel video engine 有利用率，而不是悄悄使用 `libx264`；
- root 与目标非 root 用户得到一致结果；
- 不支持的 codec / pixel format 能产生可识别错误，后续 Curated 可据此回退软件编码。

最终 FFmpeg 主动测试命令应根据容器中的实际 FFmpeg 版本、设备初始化方式、输入编码和 Intel 代际生成，不能仅凭通用模板宣告通过。至少应覆盖 Curated 首期真正需要的一个典型链路，例如 1080p HEVC 输入转 H.264 输出；AV1、10-bit、HDR 和多路并发另行验收。

### 16.8 不应授予或挂载的内容

第一轮 `gpu-debug` 明确禁止：

- `privileged: true`；
- 挂载 `/var/run/docker.sock`；
- 挂载生产 SQLite、生产 `/data` 或现有 Windows 数据副本；
- 把正式媒体库以读写方式挂载；需要真实素材时优先使用独立副本或只读挂载；
- 使用 host PID / network namespace，除非后续存在独立且可解释的诊断需求；
- 把 SSH 私钥、GitHub token、代理密码或其他凭据写进 Dockerfile、镜像层或 Compose 文件；
- 在未来生产容器中继续保留编译器、shell 调试套件和 GPU 诊断工具。

GPU 调试通过后，生产 runtime、开发容器和 `gpu-debug` 应继续保持三个不同 target：生产 runtime 最小化，开发容器承载源码和工具链，`gpu-debug` 专门复现驱动与 FFmpeg 能力。三者共享经验证的 FFmpeg / Intel 用户态驱动基线，而不是共享生产数据或不必要的宿主机权限。

### 16.9 本阶段退出标准

满足以下条件即可开始编写目标主机专用 Dockerfile 和 Curated GPU profile：

- 已记录目标发行版、内核、CPU / iGPU、DRM 驱动、render node 和组 GID；
- 宿主机与容器内 `vainfo` 均可识别 Intel 媒体能力；
- `gpu-debug` 在非 privileged、非 root 模式下能够打开选定 render node；
- QSV 或 VAAPI 至少一条路径完成一次真实 H.264 硬件编码，并有输出校验和 GPU video engine 证据；
- 已记录成功路径所需的基础镜像、FFmpeg 和 Intel 用户态驱动版本；
- 测试没有接触生产数据库，也没有给容器 Docker socket 或等价宿主机管理权限。

### 16.10 目标主机首次盘点结果（2026-07-18）

目标主机盘点摘要如下，主机名、账号及目录已替换为示例：

| 项目 | 实际结果 | 当前判断 |
|---|---|---|
| 主机 | `example-nas` | 单台目标 Linux 主机 |
| 发行版 | Debian 12（bookworm） | 可选择 Debian 12 系列作为首轮调试镜像基线 |
| 内核 | `6.18.18-trim`，定制 NAS 内核 | 后续需记录 DRM 驱动为 `i915` 还是 `xe`，不能完全按 Debian 官方内核假设 |
| 架构 | `x86_64` | 与 Curated 首期 `linux/amd64` 目标一致 |
| CPU | Intel Core i7-10710U，6 核 12 线程 | Comet Lake-U 平台 |
| iGPU | Intel Comet Lake UHD Graphics，PCI ID `8086:9bca` | 具备验证 QSV / VAAPI 的硬件基础；具体 codec 仍需主动测试 |
| DRM | `card0` 与 `renderD128` 均存在 | 宿主机内核至少已经创建 Intel DRM 设备节点 |
| 设备组 | `render` GID 105，`video` GID 44 | Compose 的 `group_add` 应使用实际数字 GID 105；首轮只映射 `renderD128` |
| Docker | Engine CLI 28.5.2，Compose v2.40.3 | 工具已安装，但当前用户无法连接 daemon |
| FFmpeg | 列出 `qsv`、`vaapi`、`drm` 等 hwaccel，以及多种 QSV / VAAPI encoder | 只证明 FFmpeg build 包含接口，尚未证明硬件会话可初始化 |
| `vainfo` | `Failed to open the given device!` | 结合设备权限，优先怀疑当前 SSH 用户不在 `render` 组；修复权限后才能判断驱动 |
| SSH 用户 | `curated-dev` 的 `/home/curated-dev` 不存在 | 在容器化开发前必须修复有效 home，供 SSH、Git、Docker 配置和开发缓存使用 |

当前用户执行 `docker version` 时连接 `/var/run/docker.sock` 返回 `permission denied`，因此现在还不能由该账户构建或启动调试容器。首次 `getent group render` 与 `getent group video` 的成员列表为空，但是否存在目录服务、主组或其他补充组情况仍以 `id` 输出为最终依据。

下一轮先执行以下只读检查：

```bash
id
getent passwd curated-dev
getent group docker
ls -ld /home /home/curated-dev
ls -l /var/run/docker.sock
lspci -k -s 00:02.0
readlink -f /sys/class/drm/renderD128/device/driver
test -r /dev/dri/renderD128 && echo render-readable || echo render-not-readable
test -w /dev/dri/renderD128 && echo render-writable || echo render-not-writable
```

如果该主机的管理方式允许通过标准 Debian 用户管理命令修改账户，并且 `curated-dev` 是受信任的容器开发账号，可以由管理员处理：

```bash
sudo usermod -aG render,video curated-dev
sudo usermod -aG docker curated-dev
```

加入 `docker` 组意味着该用户通常可以借助 Docker 获得近似宿主机 root 的能力，不应给普通或不受信任账号授予该组。若 NAS 系统要求通过管理界面维护用户和组，应使用管理界面，避免系统升级覆盖手工修改。

home 目录应由管理员按 `getent passwd curated-dev` 中记录的 home 和该用户实际主组创建；不要在尚未确认用户主组时直接假定组名也叫 `curated-dev`。修复组成员关系和 home 后需要完全退出 SSH 并重新登录，再检查：

```bash
id
docker version
vainfo --display drm --device /dev/dri/renderD128
```

只有重登录后的 `id` 包含预期的 `render` 和 `docker` 组、Docker client/server 均能返回版本、宿主机 `vainfo` 能打开 `renderD128` 后，才进入 `gpu-debug` 镜像构建。`video` 组对仅访问 render node 的首轮验证通常不是必需项，但可以为后续确需访问 `card0` 的诊断保留。

FFmpeg 当前列出了 `av1_qsv` / `av1_vaapi`，这不能推导 Comet Lake UHD 实际支持 AV1 硬件编解码。首轮应聚焦 H.264 与 HEVC 输入能力、H.264 输出能力；AV1、VP9、10-bit 和多路并发都必须根据主动测试单独记录。

## 17. fnOS FPK 交付方案

### 17.1 FPK 的定位

FPK 是飞牛 fnOS 的应用安装包格式。官方 `fnpack` 工具可以创建应用项目，并将项目打包为可在 fnOS 安装的 `.fpk` 文件；它既支持 Native 应用，也正式支持 Docker 应用模板。

FPK 不是 Docker 镜像格式，也不是 Debian 的 `deb` 包。一个典型 FPK 包含：

- `manifest`：应用标识、版本、平台、服务端口、启动 / 停止控制和桌面入口；
- `config/privilege`：FPK 本地脚本或原生进程的运行用户；官方明确说明它不负责指定容器内进程身份；
- `config/resource`：共享目录、Docker Compose 项目等 fnOS 资源声明；
- `cmd/`：安装、升级、配置、卸载和 `start` / `stop` / `status` 生命周期脚本；
- `wizard/`：安装、升级、卸载和配置向导；
- `app/ui/` 与图标：fnOS 桌面入口；
- `app/docker/docker-compose.yaml`：Docker 模板中的 Compose 项目。

安装后，fnOS 会在 `/var/apps/{appname}` 建立应用入口，并把应用文件、配置、持久化数据、临时数据和应用 home 分别映射到 `target`、`etc`、`var`、`tmp` 和 `home`。应用应使用 `TRIM_APPDEST`、`TRIM_PKGETC`、`TRIM_PKGVAR`、`TRIM_PKGTMP`、`TRIM_PKGHOME` 等变量，不能硬编码底层 `/vol{n}` 路径。

官方资料：

- [fnpack：创建与构建 `.fpk`](https://developer.fnnas.com/docs/cli/fnpack/)
- [fnOS 应用框架与安装目录](https://developer.fnnas.com/docs/core-concepts/framework/)
- [Docker 应用完整案例](https://developer.fnnas.com/docs/examples/docker/)
- [Manifest 字段](https://developer.fnnas.com/docs/core-concepts/manifest/)
- [应用资源与 Docker 项目](https://developer.fnnas.com/docs/core-concepts/resource/)
- [fnOS 环境变量](https://developer.fnnas.com/docs/core-concepts/environment-variables/)

### 17.2 三种交付形态比较

| 方案 | 运行形态 | 优点 | 主要代价 | 对 Curated 的建议 |
|---|---|---|---|---|
| 手工 Docker Compose | 用户手工拉镜像并运行 Compose | 最适合早期 GPU spike，排障透明 | fnOS 应用中心无完整安装 / 升级 / 桌面集成 | 保留为开发、诊断和紧急恢复入口 |
| Native FPK | FPK 直接携带 Go、前端和可能的 FFmpeg / 驱动用户态文件 | 无容器层，fnOS 生命周期直接管理进程 | FFmpeg / Intel 库打包、动态库兼容、进程权限和升级回滚更复杂 | 不作为首选发布路径 |
| Docker FPK | FPK 声明 Compose，Curated 在容器中运行 | 同时获得镜像可重复性与 fnOS 应用中心集成 | 仍需解决镜像分发、GPU 映射、数据授权和 Compose 兼容 | **推荐的正式交付方向** |

FPK 因此不替代现有容器化工作，而是成为容器镜像外层的 fnOS 安装与管理控制面。

### 17.3 Curated 推荐结构

首期建议新增一个独立 FPK 工程目录，避免把 fnOS 元数据混进通用 Docker runtime：

```text
deploy/fnos/curated/
├── app/
│   ├── docker/
│   │   └── docker-compose.yaml
│   └── ui/
│       ├── config
│       └── images/
├── cmd/
│   ├── main
│   ├── install_init
│   ├── install_callback
│   ├── upgrade_init
│   ├── upgrade_callback
│   ├── uninstall_init
│   └── uninstall_callback
├── config/
│   ├── privilege
│   └── resource
├── wizard/
│   ├── install
│   ├── upgrade
│   ├── uninstall
│   └── config
├── manifest
├── ICON.PNG
└── ICON_256.PNG
```

FPK 骨架可由官方工具创建：

```bash
fnpack create curated --template docker
```

首期 `manifest` 原则：

- `appname=curated`；
- `source=thirdparty`；
- `platform=x86`，因为当前目标主机和 Intel GPU 主线为 `linux/amd64`，不应在 ARM 镜像尚未等价验证时声明 `all`；
- `service_port` 使用安装时确认的端口，首期可从 8080 起；
- `checkport=true`；
- `ctl_stop=true`，让应用中心展示启动、停止和状态；
- `disable_authorization_path=false`，允许用户授权现有媒体目录；
- `os_min_version` 只填写已经实际安装验证过的 fnOS 最低版本。

### 17.4 数据、媒体和临时目录

推荐容器路径映射：

```text
fnOS TRIM_PKGVAR            -> Curated /data
fnOS TRIM_PKGTMP            -> Curated 转码临时目录
fnOS TRIM_DATA_ACCESSIBLE_PATHS -> 用户在 fnOS 授权的现有媒体目录
fnOS data-share             -> 可选的 Curated 导入、导出或备份共享目录
```

其中：

- SQLite、配置和必须跨重启 / 升级保留的状态进入 `${TRIM_PKGVAR}`；
- HLS 分片、转码中间文件等可重建内容进入 `${TRIM_PKGTMP}`；
- 用户现有媒体库不复制进 FPK，也不放入应用私有数据目录；通过 fnOS 授权路径传给容器；
- 只有确实需要让用户在文件管理器看到的导入、导出或备份目录才声明 `data-share`；
- 卸载默认不应静默删除用户媒体；是否保留或删除 Curated 私有数据应由卸载向导明确询问；
- 升级前对 SQLite 做一致性备份，并在镜像启动失败时保留回滚路径。

`TRIM_DATA_ACCESSIBLE_PATHS` 是以冒号分隔的宿主机授权路径列表。将多个动态路径安全转换为 Compose bind mounts 需要在 FPK 安装 / 配置流程中生成受控的环境或 override 文件，并验证每个路径，不能把未经检查的向导输入直接拼进 Shell 或 YAML。

### 17.5 Intel GPU 在 Docker FPK 中的处理

FPK 不会自动让 Curated 获得 Intel 核显能力。Compose 仍需显式映射：

```yaml
devices:
  - "/dev/dri/renderD128:/dev/dri/renderD128"
group_add:
  - "105"
```

其中 `renderD128` 与 GID `105` 来自当前目标主机盘点，只适用于该主机的首轮 PoC。要制作可分发 FPK，应在安装检查中：

1. 枚举 `/dev/dri/renderD*`；
2. 取得目标 render node 的实际数字 GID；
3. 验证设备可用；
4. 生成 Compose 使用的受控配置；
5. 在容器启动后执行 `vainfo` 和 FFmpeg 主动编码健康检查。

不能使用 `privileged: true` 代替检测与权限处理。`config/privilege` 只管理 FPK 本地脚本 / Native 进程，不会替代容器中的 `user`、`group_add` 和 `devices`。

FPK 安装也不会修复宿主机 Intel 用户态驱动或内核问题。当前宿主机 `vainfo` 尚未通过，因此 GPU spike 仍是 FPK PoC 的前置条件。

### 17.6 镜像交付

Docker FPK 可以采用两种镜像交付方式：

1. **Registry 拉取**：Compose 引用固定版本和 digest 的 Curated 镜像。FPK 小、升级清晰，是 beta 首选；缺点是安装时需要访问 registry。
2. **FPK 携带镜像归档**：安装时执行受控的 `docker load`。适合离线环境，但 FPK 很大，升级和磁盘空间管理更复杂；不建议作为首个 PoC。

首期建议发布 `linux/amd64` 镜像到选定 registry，并在 Compose 中固定不可变 digest。FPK 的 `version`、镜像产品版本和镜像 digest 应可追踪。不要使用浮动 `latest` 作为稳定发布依据。

### 17.7 Web 入口与认证

官方 Docker FPK 支持两种入口：

- 通过 `service_port` 暴露宿主机端口并注册 fnOS 桌面入口；
- 通过 fnOS 统一网关，把请求转发到容器创建的 Unix Socket。

Curated 当前 Go HTTP 服务按 TCP 端口运行，因此首个 FPK PoC 使用端口入口更直接。统一网关需要 Curated 新增或适配 Unix Socket 监听，并完整验证 SPA、API、SSE、Range、HLS、上传和 WebSocket（若后续使用），不能只改入口配置。

fnOS 桌面入口不应被视为 Curated 业务认证的替代品。Curated 的 PIN / 会话、可信代理、cookie、CORS 和 LAN 暴露边界仍需按发布范围实现和测试。

### 17.8 开发、调试与发布边界

- 日常源码开发仍使用独立 dev container 或目标 Linux 工作区，不把编译器塞进生产 FPK / runtime 镜像。
- `gpu-debug` 继续作为最小硬件链路诊断工具；FPK 只在该链路通过后接入相同 FFmpeg / Intel 驱动基线。
- 手工 Compose 是 FPK 失败时的重要诊断入口，但不能与 FPK 管理的同名容器、端口和 SQLite 同时运行。
- FPK 生命周期脚本必须幂等；`status` 应检查最能代表 Curated 可用性的容器健康状态，而不只检查容器是否存在。
- FPK 升级应停止旧容器、备份数据、更新 Compose / 镜像并运行数据迁移；失败时保留旧镜像 digest 和数据恢复点。

### 17.9 推荐实施顺序

1. 修复目标主机 SSH 用户 home、Docker daemon 权限和 render node 权限。
2. 在宿主机完成 `vainfo`，再用独立 `gpu-debug` 容器完成 QSV / VAAPI 主动编码。
3. 构建 Curated `linux/amd64` runtime 镜像，先用手工 Compose 验证 `/data`、媒体授权路径、端口和 GPU。
4. 使用 `fnpack create curated --template docker` 创建 FPK 骨架。
5. 接入 `manifest`、`config/resource`、Compose、桌面入口和 `status`，生成首个内部测试 `.fpk`。
6. 从 fnOS 应用中心安装，验证安装、启动、停止、重启、升级、卸载保留数据、端口冲突和镜像拉取失败。
7. 验证 FPK 容器内的真实 Intel 转码与软件回退，确认 FPK 管理路径和手工 Compose 结果一致。
8. 固定 FPK 版本、镜像 digest、最低 fnOS 版本、备份 / 回滚流程后，再考虑对外分发。

### 17.10 决策

将 Curated 改为通过 FPK 安装是可行且推荐的 fnOS 专用交付方向，但推荐形式是 **Docker FPK**：

```text
Curated FPK
├── fnOS 应用中心元数据、安装向导、权限与资源声明
├── 桌面入口、启动 / 停止 / 状态与升级脚本
└── Docker Compose
    └── Curated runtime 镜像
        ├── Go server + SPA
        ├── FFmpeg + Intel 用户态媒体驱动
        ├── /data -> TRIM_PKGVAR
        ├── media -> fnOS 授权路径
        └── /dev/dri/renderD* -> Intel iGPU
```

这条路线可以把“用户手工管理 Docker”变成“用户从 fnOS 应用中心安装和管理 Curated”，同时保留容器提供的可重复运行环境。它不取消宿主机 GPU 预检、Curated Linux GPU profile、数据迁移和安全加固工作，只是把最终交付体验变得更符合 NAS 平台。
