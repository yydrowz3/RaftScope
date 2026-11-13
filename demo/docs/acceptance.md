# 交付验收记录

> 分期验收记录：以下结果对应各节注明的版本，历史检查并非本轮全部重跑。旧 Blueprint、API rewrite 和强制配置后端地址的方案已被替代；当前双模式请求规则见[API 文档](./api.md#前端请求地址与凭据)，部署步骤见[部署指南](./deployment.md)。后续 Docker 与 GitHub Actions 扩展的实际验证见文末。

验收日期：2026-11-04（Asia/Shanghai）。结论：按修订后的实施范围，**可部署交付完成**；未上线、未推送。Docker、容器验收及 CI 工作流均由用户明确取消，未把它们列为待完成项。Render 服务创建与线上验证属于交付后的用户操作。

后续增加的前后端分离部署见[扩展说明](./split-deployment.md)；分离部署与默认五节点的独立验收记录见本文末尾。以下 00–07 记录保留当时三节点版本的源码和结果。

## 00–07 验收源码与提交

- 07.1：`913cb99`，真实双会话 E2E 与 20 个 SSE 测试。
- 07.2：`2f2bee55858842c58c4c0ee270b6b95608f3234d`，本地打包、静态页面与 Make 命令。
- 07.3：`622106c7177c3e48fc884e5faee99331b0de95fc`，00–07 验收时的最后可执行源码/构建配置版本。
- 07.4：本文与最终 README / 架构 / API / 计划状态属于文档收口；最终提交可用下述命令定位，避免在提交中引用尚未生成的自身 SHA。

```bash
git log -1 --format='%h %s' --grep='Plan-Step: 07.4'
```

07.4 不改变运行源码。以下重型测试复用本会话已通过的结果，不把文档收口当作重复整套测试的理由。

## 工具版本

| 工具 | 已验证版本 |
|---|---|
| Go | 1.27.3 linux/amd64；打包时 CGO_ENABLED=0 |
| Node / pnpm | 20.19.2 / 12.16.1 |
| Python | 3.13.5；脚本要求 3.9+ |
| Playwright | @playwright/test 1.64.1，与已安装 Chromium 配套 |
| 组件测试 | Vitest Browser Mode，8 个文件 / 33 个测试 |
| Schema 工具 | ajv-cli 5.0.0、ajv-formats 2.1.1，draft 2020-12 |

## 实际验证记录

命令从仓库根目录执行；底层命令与 00–06 的完整历史见[步骤索引](./plans/README.md#验证记录)。

| 检查 | 实际结果 |
|---|---|
| `make -C demo test` | 本会话通过：后端 `go test -race -timeout=180s ./...`、vet、模块校验；前端类型/构建；33 个 Chromium 组件测试；2 个真实 E2E |
| `pnpm test:e2e --repeat-each=2`（在 frontend） | 07.1 的 4/4 次执行通过，覆盖四个真实演示、双 context 权限/同步、取消、KV/冲突、节点恢复及重连 |
| `make -C demo build smoke` | 无 CGO 二进制与静态文件构建通过；首页、直接 /about、资源/API 边界、登录/KV、20 SSE/第 21 条拒绝、无多数派健康、SIGTERM 退出和新进程清空数据/会话通过 |
| dev 进程管理 | 真实前后端启动后发 SIGTERM，两个端口释放；Vite 端口冲突时后端也被清理 |
| `make -C demo render-build smoke` | 07.3 实际执行并通过，精确工具版本符合要求，产物冒烟通过 |
| 生产启动脚本 | 从 /tmp 启动，PUBLIC_ORIGIN 取 HTTPS 外部地址；实际登录 Secure/HttpOnly/SameSite Cookie、Put、跨源拒绝、SIGTERM 通过；无 HTTPS Origin 时拒绝启动 |
| `make -C demo validate-render` | Render 官方 JSON Schema 校验通过，包含格式校验；不只是 YAML 解析 |
| 文档与仓库 | 文档相对链接/锚点、命令及文件路径、Shell/Python 语法、暂存 whitespace、src 隔离、无课程 replace、无产物/密钥入库均核对通过 |

Schema 来源为 [Render 官方 schema](https://render.com/schema/render.yaml.json)，本次 SHA-256 为 `8a3fb8da6b4f55fe686fbefa790e011d3dd7895f013f355953c572a21ab6494a`。官方 schema 后续可能更新；重新验证会输出当次哈希。

## 行为验收与限制

- 三节点与内存 RPC 在一个进程内模拟；Get/Put 经多数派提交和状态机应用，调试/状态/SSE 读取不追加日志。快照追赶有实际 InstallSnapshot 与三副本比对证据。
- 管理权限由服务端校验；匿名只能观看。平台进程重启清空内存和会话，模拟节点重启保留该节点内存 Storage，集群重置保留当前管理员会话。
- WRITE_UNKNOWN 保留可能执行语义；线性一致性测试保留这些不确定操作，不把它们删去来制造通过。
- KV、请求、日志、事件、连接和会话均有边界；20 个观察连接是真实 HTTP/SSE，超过上限的连接返回 429，不计入支持人数。
- 历史并行开发验证中曾出现一次 E2E 快照时间线断言超时；独立串行复跑及后续完整入口通过，记录保留，未跳过用例。
- Vite 仍有既有 `__dirname` 的未来 native loader 提示；当前构建通过。Node 20 的 Vitest 默认失败报告器曾遇 Map.groupBy 问题，JSON reporter 可诊断，未为此升级工具链。
- 未在 Render 上执行新环境工具安装分支、创建服务或验证线上网络；官方 schema 与本地结果不能替代平台实际运行。部署、冷启动和回退说明见[运维文档](./deployment.md)。

## 可复现的本地入口

```bash
make -C demo test
make -C demo build smoke
```

交互运行请按[工程 README](../README.md#统一本地命令)输入运行时密码并启动 `make -C demo dev`。不要把密码写入前端、报告、Git 或持久化浏览器存储。

## 后续扩展：前后端分离部署

扩展基于 `65bb3b5`，实现两服务 Blueprint、backend/frontend 独立构建、api-only 生产启动与已构建静态前端的真实 E2E；核心 Raft/RSM/KV 与认证代码不变。扩展提交可通过 `git log -1 --grep='Plan-Extension: split-deployment'` 定位。原 00–07 验收记录属于扩展之前的基线。

| 检查 | 结果 |
|---|---|
| 独立构建 | backend 模式用会失败的 Node/npm/pnpm 占位命令验证仍通过；frontend 模式用会失败的 Go 占位命令验证仍通过 |
| API-only 启动 | 即使配置 STATIC_DIR 仍不提供页面/资源，公开健康与前端 Origin 登录正常；Cookie host-only/Secure/Strict；缺少显式前端 Origin 拒绝启动 |
| `pnpm test:e2e:split` | 2/2 通过，真实 dist 前端 localhost 与 Go API 127.0.0.1 分开运行，登录 Cookie 属于前端；KV、四演示、访客同步、SSE 重连及取消/注销通过 |
| Schema | 官方 Schema 同时验证 render.yaml 与 render.split.yaml 通过；分离模板中 reserved example.invalid 域名必须在部署前替换 |
| 单服务回归 | `make -C demo test smoke` 全部通过：后端 race/vet/verify、前端构建、33 个组件测试、原有 2 个 E2E 和打包冒烟 |
| 文档与样式 | 19 份 Markdown、101 个相对链接/锚点、22 个 Shell 示例与脚本语法通过；修改前端文件 Oxlint / Oxfmt 通过 |

首次静态预览测试暴露预览服务器将缺失资源回退到首页，测试预览已修正为模板的明确 /about 重写和 assets 404，随后全部用例通过。没有跳过失败用例或修改共识判断。

本地代理模拟已验证 Cookie、请求和 SSE 流；未创建 Render 两个服务，未验证实际 CDN 网络。Docker 和 CI 工作流仍不在范围内。


## 后续扩展：默认五节点（2026-11-04）

本轮在本地工作区完成默认五节点改造。后端唯一节点数定义为 `core.NodeCount = 5`，成员 ID 为 0–4，多数派为 3；没有增加启动参数或在线成员变更。HTTP/API 的矩阵为严格 5×5，节点控制覆盖 0–4，非法 ID、尺寸、类型、非对称和 false 对角线均被拒绝。

前端根据状态生成五边形、10 条无向链路、节点控制和筛选；SSE 校验成员与矩阵。四个预设演示核对五副本，并保留真实提交、快照安装与取消/重置清理。五节点下密集事件曾使时间线反复重建历史行，现已复用未变化的事件行；修复后完整快照演示、后续交互和历史回放通过端到端验证；快照完成后刷新匿名访客，明确检查完成状态、500/500 条历史事件和实际快照安装提示。

本轮验收结果：

| 命令 | 实际结果 |
|---|---|
| `make -C demo test` | 通过；后端全部 race 测试、go vet、模块校验；前端类型/生产构建；9 个组件测试文件共 38 个测试；11 个真实 E2E |
| `make -C demo test-e2e-split` | 通过；静态前端与独立 API 进程，11 个真实 E2E |
| `make -C demo build` | 通过；生成无 CGO 后端 `demo/build/demo` 和静态前端 `demo/build/web/` |
| `make -C demo smoke` | 通过；明确断言节点 0–4，页面/资源、权限/KV、20 个真实 SSE、全部节点停止后的健康检查、SIGTERM 和新进程重启 |

共识回归覆盖停止两个节点后继续正式 Get/Put、仅剩两个节点时无法选举或确认提交，以及 2+3 分区由三节点一侧提交、恢复后五副本收敛。原有快照换主与旧任期迟到响应测试按五节点多数派重新组织；Peer 桩填满所有远端槽位，全副本等待覆盖五节点。

生命周期测试按公式计算任务数：每节点 10 个 Raft 任务加 2 个 RSM 任务，五节点共 60，停止一个节点为 48；50 次节点停启、20 次重置后，关闭和退役代的任务、等待者、请求与在途调用归零。浏览器验证节点 3/4 的控制与事件、全部链路和全连通恢复、四个真实演示、访客同步、取消、重置和重连；320/768/1440 宽度的浅色/深色布局通过，拓扑节点和文字均位于画布内。

工具链沿用 Go 1.27.3、Node 20.19.2、pnpm 12.16.1。源码变更仅在 `demo/`，课程 `src/` 无改动。历史计划已标注三节点范围被本次五节点方案替代，历史验收原文保留。前后端须作为同一版本升级，进程重启重建内存集群，无存储迁移。本轮没有执行云端部署或发布。

## 后续扩展：Docker 部署（2026-11-13）

按本次授权恢复 Docker 交付：新增多阶段 Dockerfile、单服务 Compose 与构建忽略规则，扩展现有冒烟脚本的 `--compose` 模式。未增加 CI、镜像仓库发布、持久化或业务 API 变更；历史取消 Docker 的记录仅描述当时范围。

本轮使用 Docker Engine `29.9.2`、Compose `v2.40.3` 在 Linux/amd64 完成以下验证：

| 检查 | 实际结果 |
|---|---|
| `docker compose -f demo/docker-compose.yml config --quiet` | 通过；默认绑定 `127.0.0.1:8080`，容器端口 `8080`，停止宽限期 15 秒 |
| Dockerfile 与 Compose 实际构建 | 均通过；容器内安装冻结依赖并构建前后端，未使用宿主机依赖或旧产物；此云环境通过临时 BuildKit `proxy_ca` secret 提供代理 CA，Compose 使用本地临时 override 传入同一 secret |
| `python3 demo/scripts/smoke.py --compose` | 通过；实际容器健康状态、页面/about/资源、API 404 边界、匿名权限、管理员登录和 KV；20 条 SSE 与第 21 条 429；所有节点停止后 `/healthz` 仍成功；SIGTERM 后退出码 0、任务归零；新容器 clusterId 更新、KV/会话清空 |
| 实际容器重启及配置覆盖 | 通过；`docker compose restart` 后 clusterId 更新且旧会话失效；随机宿主机端口映射正确；覆盖为 Secure/HttpOnly/SameSite=None 后登录响应 Cookie 正确；未设置密码时公开观察正常、登录返回 `ADMIN_UNAVAILABLE` |
| Chromium 同源浏览器验证 | 现有 `e2e-same-origin/console.spec.ts` 以临时配置运行于真实 Compose 容器，1/1 通过；验证同源 HTTP/SSE、登录及刷新、KV Put/Get、资源/API 边界、`/about` 和注销；禁用 trace、截图和视频，使用临时密码 |
| 运行镜像检查 | UID/GID `10001:10001`，静态文件可读；镜像约 26 MB，不包含真实 dotenv、Node/pnpm/Go/GCC 或临时代理 CA |
| 原生回归 | `python3 demo/scripts/smoke.py --binary demo/build/demo --static-dir demo/build/web` 通过，使用已有原生产物；启动脚本单元测试 2/2 通过 |

完整后端 race 与其他前端测试套件本轮未重跑；没有部署线上服务、发布镜像或验证真实公网 HTTPS 代理。Secure Cookie 检查验证了运行配置和响应属性，公网 TLS 仍由部署方配置。

## 后续扩展：GitHub Actions CI（2026-11-13）

新增 [Demo CI 工作流](../../.github/workflows/demo-ci.yml)，对目标为 `main` 的 PR、`main` push 中涉及 demo 或该工作流的变更自动运行，也声明手动入口。Backend、Frontend、Docker 使用独立 Ubuntu 24.04 runner，超时分别为 15、45、20 分钟；工作流仅有只读 contents 权限，沿用现有工具链、测试入口和临时密码，无业务 API、依赖版本、断言或重试策略变更。

实现提交 `d31aacf` 已通过首次真实 [GitHub Actions 运行 #1](https://github.com/yydrowz3/0.4856/actions/runs/43370072073)，整体结论为 success，Backend、Frontend、Docker 三个任务均为 success。[PR #4](https://github.com/yydrowz3/0.4856/pull/4) 包含工作流与文档，后续提交的最新状态以该 PR 的 Checks 为准。

| 检查 | 本轮实际结果 |
|---|---|
| 工作流静态检查 | `actionlint` 1.7.7、`git diff --check`、文档相对链接检查通过；核对路径过滤、并发分组、超时、权限及报告上传条件 |
| Backend | 本地独立执行 `make -C demo test-backend` 通过，含全部 race、vet、模块校验和 2 个启动脚本测试；GitHub 同一入口通过 |
| Frontend 构建与组件 | 类型/生产构建、11 个文件共 61 个 Chromium 组件测试本地通过；GitHub 组件步骤和 JSON 报告上传成功 |
| 开发模式 E2E | 本地 23/23 通过；GitHub 23/23 通过 |
| 分离部署 E2E | 本地 23/23 通过；GitHub 23/23 通过 |
| 同源 E2E | 本地 1/1 通过；GitHub 1/1 通过 |
| 原生打包 | `VITE_API_BASE_URL= make -C demo build smoke` 在本地和 GitHub 均通过，使用本次新构建的二进制与静态文件 |
| Docker | 本地 Buildx 构建/加载与 Compose 冒烟通过，云环境通过临时 BuildKit secret 提供代理 CA；GitHub 使用工作流原配置完成构建、加载与冒烟，无代理 CA 或部署 secret |
| 组件报告 | 首次 GitHub 运行生成 `demo-component-results` artifact，验证保留期为 7 天；产物随 GitHub 保留策略到期，不承诺历史下载永久可用 |

本地使用 Go 1.27.3、Node 20.19.2、pnpm 12.16.1 和已有可用 Chromium。首次冷构建超过 Playwright 的 60 秒服务启动窗口，工作流现已在 E2E 前预编译后端，不修改服务启动超时。首次与浏览器共享本地资源时有两个后端时间敏感用例失败，独立完整复验通过；首次开发模式有一个主题菜单用例在页面导航后超时，固定工作区后的完整复验通过。首次 GitHub 独立 runner 运行全部通过，未跳过失败用例或增加自动重试。

验收仅覆盖 PR 事件的实际运行；手动入口及 `main` push 需要工作流合入默认分支后使用。本轮不修改分支保护、合并规则或 Actions 设置，不发布镜像或上线服务；历史取消 CI 的记录仍保留其当时范围。
