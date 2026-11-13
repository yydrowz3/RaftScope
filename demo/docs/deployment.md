# 部署与运维

当前支持 Go 一体部署和前后端分离部署。一个 Go 进程内运行五个 Raft 节点，KV、日志、历史和管理员会话均在内存中；重启进程会清空这些数据。分离部署步骤见[分离部署指南](./split-deployment.md)，请求规则见[API 文档](./api.md#前端请求地址与凭据)。

仓库提供 Docker 一体部署及原生构建与启动脚本，已移除 Render Blueprint 文件；原生 Render 部署需在控制台手动创建服务并填写配置。下文为部署操作说明，不代表实际线上服务已采用这些配置或已完成平台验收。构建和测试由 [Demo CI](../../.github/workflows/demo-ci.yml) 自动验证，触发与排查方式见下文。

## 部署方式

所有构建、启动命令均从仓库根目录执行。

| 方式 | 前端构建变量 | 构建 | 运行与产物 |
|---|---|---|---|
| 一体部署 | `VITE_API_BASE_URL=`，覆盖 dotenv 中的旧值 | `VITE_API_BASE_URL= bash demo/scripts/render-build.sh` | `bash demo/scripts/render-start.sh`；Go 同时提供页面、`/api/...` 和 `/healthz`，产物为 `demo/build/demo` 与 `demo/build/web/` |
| 分离部署：API | 不需要前端变量 | `bash demo/scripts/render-build.sh backend` | `bash demo/scripts/render-start.sh api`；产物为 `demo/build/demo`，不提供页面 |
| 分离部署：前端 | `VITE_API_BASE_URL=https://api.example.com` | `VITE_API_BASE_URL=https://api.example.com bash demo/scripts/render-build.sh frontend` | 发布 `demo/frontend/dist/` 到静态站点，浏览器直接访问 API origin |

一体部署无需在构建时绑定公开域名。同源模式也可由已有反向代理将 `/api/...` 转发给独立后端，但部署方需要自行配置代理；静态站点本身不会自动提供 API。直接跨域访问的分离模式不需要 `/api` rewrite。

## Docker 部署

宿主机仅需 Docker Engine（启用 BuildKit）和 Docker Compose v2，不需要安装 Node、pnpm、Go 或原生构建工具。从仓库根目录执行：

```bash
export ADMIN_PASSWORD='choose-your-own-password'
docker compose -f demo/docker-compose.yml up --build -d
docker compose -f demo/docker-compose.yml ps
```

打开 `http://localhost:8080`。Compose 构建本地镜像 `raftscope-demo:local`，默认只绑定宿主机 `127.0.0.1:8080`。未设置管理员密码时仍可匿名观察，管理操作不可用。后续执行 `up` 或重建时保持相同环境配置，避免意外清空密码设置。

Dockerfile 分阶段使用 Node `20.19.2`、pnpm `12.16.1` 和 Go `1.27.3` 构建，冻结依赖锁文件，显式清空 `VITE_API_BASE_URL` 生成同源前端。最终为 Alpine `3.22` 镜像，仅包含运行所需二进制与静态文件，以 UID/GID `10001` 执行 Go。真实 dotenv、依赖目录、已有构建产物、缓存及测试报告由 `.dockerignore` 排除；管理员密码不参与构建。

| 配置 | Compose 行为 |
|---|---|
| `DEMO_BIND_ADDRESS` / `DEMO_PORT` | 宿主机绑定地址和端口，默认 `127.0.0.1` / `8080`；容器内部固定为 `8080` |
| `STATIC_DIR` | 固定为 `/app/web`，Go 同时提供页面、API 和 SSE |
| `ADMIN_PASSWORD` | 运行时传入，无默认密码 |
| `PUBLIC_ORIGIN` | 默认空，允许所有来源；可设为实际前端 origin 来限制来源 |
| `ALLOW_INSECURE_HTTP` | Compose 默认 `true`，用于本机 HTTP；镜像自身默认 `false` |
| `SESSION_SAME_SITE` | 默认 `strict`；跨站 HTTPS 可设为 `none`，须同时禁用不安全 HTTP Cookie |
| `TRUSTED_PROXY_CIDRS` | 默认空，仅按实际代理网段配置 |

上表变量通过 shell 环境或显式 `docker compose --env-file /path/to/runtime.env -f demo/docker-compose.yml ...` 传入。Compose 不自动读取 `demo/backend/.env` 或 `demo/frontend/.env`，镜像也不包含这些文件。宿主机 `PORT`、`STATIC_DIR` 不改变 Compose 固定的容器端口和静态目录。

```bash
# Change the host port and recreate the service.
DEMO_PORT=8081 docker compose -f demo/docker-compose.yml up -d
# Follow logs; Ctrl-C only stops following.
docker compose -f demo/docker-compose.yml logs --tail=100 -f demo
# Stop/start the existing container, or remove it and its network.
docker compose -f demo/docker-compose.yml stop
docker compose -f demo/docker-compose.yml start
docker compose -f demo/docker-compose.yml down
# Rebuild and recreate after updating the source.
docker compose -f demo/docker-compose.yml up --build -d
```

镜像每 15 秒检查 `/healthz`，启动宽限期 10 秒，连续 3 次失败标记为 unhealthy；健康检查不依赖 Raft 多数派。Compose 使用 `restart: unless-stopped`，但 Docker 不会仅因 unhealthy 自动重启。停止时直接向 Go 发送 SIGTERM，给予 15 秒清理请求、SSE 和集群。五个节点在一个 Go 进程中运行，不是五个容器；不要扩容该服务。没有磁盘持久化或数据卷，停止再启动、重启或重建都会生成新 clusterId，清空 KV、日志、历史及管理员会话。

外部 HTTPS 部署由已有反向代理终止 TLS，将请求转到该服务，并设置足够的 SSE 读超时、禁用流缓冲。设置 `ALLOW_INSECURE_HTTP=false`，可选设置 `PUBLIC_ORIGIN=https://实际公开域名`；同源部署保持 `SESSION_SAME_SITE=strict`。反向代理位于其他容器时需接入同一 Docker 网络并转发到 `demo:8080`，或按实际拓扑调整宿主机绑定。`TRUSTED_PROXY_CIDRS` 只填写已知代理网段。此配置不自动提供证书或创建反向代理。

也可不使用 Compose，直接构建和运行：

```bash
docker build -f demo/Dockerfile -t raftscope-demo:local demo
docker run --rm --name raftscope-demo \
  -p 127.0.0.1:8080:8080 -e ADMIN_PASSWORD \
  -e ALLOW_INSECURE_HTTP=true raftscope-demo:local
```

若构建网络使用自定义 HTTPS 代理 CA，可通过 BuildKit 临时挂载包含标准根证书与代理根证书的 CA bundle，保持 TLS 验证开启：

```bash
docker build --secret id=proxy_ca,src=/path/to/ca-bundle.pem \
  -f demo/Dockerfile -t raftscope-demo:local demo
docker compose -f demo/docker-compose.yml up --no-build -d
```

此 CA 仅用于依赖下载，不写入镜像。容器冒烟测试需要宿主机 Python 3.9+；先构建镜像，再执行 `python3 demo/scripts/smoke.py --compose`。测试使用独立随机项目、端口和临时密码，验证页面、权限/KV、20 条 SSE、无多数派健康检查、优雅退出与新进程状态清空，结束后删除测试容器和网络。实际容器与浏览器验证结果见[验收清单](./acceptance.md#后续扩展docker-部署2026-11-13)。

## GitHub Actions CI

工作流为 `.github/workflows/demo-ci.yml`，在目标为 `main` 的 PR 和 `main` 的 push 中，改动涉及 `demo/**` 或该工作流文件时触发；demo 文档变更也会运行。工作流进入默认分支后，可在 GitHub **Actions → Demo CI → Run workflow** 手动选择分支运行。其他路径的改动不自动触发。

三个任务使用独立的 `ubuntu-24.04` runner 并行执行：

| 任务 | 内容 | 超时 |
|---|---|---|
| Backend | `make -C demo test-backend`：race、vet、模块校验与启动脚本测试 | 15 分钟 |
| Frontend | `make -C demo test-frontend`、Chromium 组件测试、三套 E2E，最后 `VITE_API_BASE_URL= make -C demo build smoke` | 45 分钟 |
| Docker | Compose 配置检查、Buildx 构建并加载 `raftscope-demo:local`，再执行 `python3 demo/scripts/smoke.py --compose` | 20 分钟 |

Go 版本从 `demo/backend/go.mod` 读取；Node `20.19.2`、pnpm `12.16.1` 与部署构建一致。Frontend 安装冻结依赖和 Chromium 系统依赖，组件测试使用 JSON reporter，将结果写入 runner 临时目录；然后预编译 E2E 后端，将首次依赖下载和编译放在 Playwright 的 60 秒服务启动窗口之外。开发模式、分离部署及同源 E2E 按顺序运行，沿用单 worker、零自动重试、不复用既有服务的配置。

Go 缓存由后端 `go.sum` 决定；pnpm store 缓存使用工具版本和锁文件哈希；Docker 使用 GitHub Actions 构建缓存。相同 PR/ref 的新运行会取消旧运行，各任务独立失败，不忽略测试错误。组件 JSON 报告存在时通过 `demo-component-results` artifact 保留 7 天，包括失败运行；其余诊断查看各步骤日志。测试密码临时生成，trace、截图、视频保持关闭；工作流无需配置部署密码或镜像仓库凭据。

PR 的 **Checks** 页展示 Backend、Frontend、Docker 结果；点击失败检查可定位安装、构建或具体测试步骤。工作流权限为 `contents: read`，当前分支保护及合并规则保持原样。首次接入在 PR 事件上验收；手动入口和 `main` push 触发需要工作流合入默认分支后使用。仓库 Actions 设置、托管 runner 用量和分支保护由仓库设置管理，工作流不修改这些设置。

本地复现应使用上面的相同工具链和已有测试入口。完整步骤以工作流为准；首次运行需准备浏览器及 Go 依赖，三套 E2E 必须串行执行。实际本地结果和 GitHub 运行证据见[验收清单](./acceptance.md)。

## 本地构建与检查

先按[工程 README](../README.md#统一本地命令)安装依赖、浏览器和工具链，复制后端 dotenv 并设置管理员密码。然后在仓库根目录执行：

```bash
cp -n demo/frontend/.env.example demo/frontend/.env
make -C demo test
VITE_API_BASE_URL= make -C demo render-build
make -C demo smoke
```

同源浏览器测试和静态前端分离部署测试单独执行，与其他 E2E 串行运行：

```bash
(cd demo/frontend && pnpm test:e2e:same-origin)
make -C demo test-e2e-split
```

`make test` 包含普通开发前端 E2E，不包含上述两套独立部署测试。同源 E2E 使用一个 Go 服务监听 `localhost:18080`；普通和 split E2E 使用 API `localhost:18080` 与前端 `localhost:4173`。测试管理自己的进程，不复用已有服务。

本地 HTTP 交互使用 `make -C demo dev`，或运行一体部署产物：

```bash
(cd demo/backend && PORT=8080 STATIC_DIR=../build/web PUBLIC_ORIGIN=http://localhost:8080 ALLOW_INSECURE_HTTP=true ../build/demo)
```

打开 `http://localhost:8080`。此命令从 `demo/backend` 加载后端 `.env`；构建时清空前端 API base 后，请求会自动跟随当前页面 origin。生产启动脚本强制 Secure Cookie，不能替代此本地 HTTP 启动方式。

## 工具链与平台构建

`render-build.sh` 在涉及前端时检查 Node `20.19.2` 和 pnpm `12.16.1`；后端构建通过 `GOTOOLCHAIN=go1.27.3` 选择 Go 工具链。后端构建需要 Go、Make 和 Bash；前端构建需要 Node、npm、Make 和 Bash，以便准备固定工具版本，不需要 Go。缺少 Go 工具链时可能需要联网下载。[Render 语言版本](https://render.com/docs/language-support)、[Go 工具链选择](https://go.dev/doc/toolchain)

在 Render 服务环境中手动设置 `NODE_VERSION=20.19.2`。当 Node 版本不匹配且 `RENDER=true` 时，脚本在 `demo/.cache/render-tools/` 安装项目专用 Node/pnpm；非 Render 环境的 Node 版本不匹配会直接报错。pnpm 缺失或版本不匹配时也在该目录准备。脚本不改变全局工具版本。实际平台首次构建需检查工具准备及下载日志，历史本地验证不等同于平台验证。[原生运行环境](https://render.com/docs/native-runtimes)

## 配置与运行时变量

前端配置在构建时写入静态产物；后端配置在进程启动时读取，两者不能互相替代。

| 项目 | 当前行为 / 用法 |
|---|---|
| 服务与实例 | 应用要求一个后端实例来承载共享内存集群；实例数、套餐和自动部署开关需在平台手动设置，源码不配置这些平台选项 |
| 健康检查 | 平台设置 `/healthz`；失去多数派仍返回 200 |
| `PORT` | 后端未设置或为空时默认 `8080`，监听 `0.0.0.0:$PORT`；Render 上使用平台注入或手动设置的端口 |
| `STATIC_DIR` | 普通二进制默认空，不提供页面；生产启动脚本 all 模式在空值时使用仓库中的 `demo/build/web` 绝对路径，api 模式始终清空；自定义相对路径按启动脚本的 `demo` 工作目录解析 |
| `ADMIN_PASSWORD` | 只在后端运行环境设置；没有默认值，未配置时匿名观察可用、管理员操作不可用 |
| `PUBLIC_ORIGIN` | 后端可选的前端 origin；省略或为空允许所有来源，非空按 origin 精确限制，不能带路径或尾斜线；生产启动脚本要求 HTTPS，不从 `RENDER_EXTERNAL_URL` 补值 |
| `VITE_API_BASE_URL` | 前端构建时可选；未设置、空字符串或纯空白使用同源 `/api/...`；非空必须是后端 http(s) origin，不能含 `/api`、路径、凭据、查询或片段，尾斜线会移除；非法值阻止启动和构建 |
| `SESSION_SAME_SITE` | 后端默认 `strict`；跨站 HTTPS 使用 `none`，要求 Secure Cookie，非空 `PUBLIC_ORIGIN` 必须为 HTTPS；不同 origin 不一定是不同站点，详见[分离部署](./split-deployment.md#请求与登录路径) |
| Cookie | 生产启动脚本强制 `ALLOW_INSECURE_HTTP=false`；HttpOnly、Secure，SameSite 由上述变量选择，会话绝对有效期 8 小时 |
| `TRUSTED_PROXY_CIDRS` | 默认空，忽略客户端转发 IP 头；确认代理网段后才显式配置 |

Vite 加载 `.env`、`.env.local` 及对应 mode 文件，进程环境变量优先。一体部署显式使用 `VITE_API_BASE_URL=` 可以覆盖旧 dotenv 配置；只删除平台变量不保证 dotenv 中没有旧地址。修改前端配置后需要重新构建和发布，修改后端配置后需要重启或重新部署后端。

后端从当前工作目录加载 `.env`，已有进程环境变量（包括空值）优先。生产启动脚本先切换到 `demo`；普通 `make dev` 的后端在 `demo/backend` 运行。密码只在后端设置，不写入 `VITE_*`、源码或报告。[平台环境变量](https://render.com/docs/environment-variables)

未配置可信代理网段时，代理后的用户可能共享登录限速 IP：每分钟最多 5 次登录尝试。按实际代理网络配置，不为绕过限制盲目信任所有地址。

## 在 Render 手动创建一体服务

1. 授权 Render 读取仓库，手动新建 Go Web Service，选择发布分支；Root Directory 保持仓库根目录，不填 `demo/backend`。
2. Build Command 填写 `VITE_API_BASE_URL= bash demo/scripts/render-build.sh`，Start Command 填写 `bash demo/scripts/render-start.sh`，Health Check Path 填写 `/healthz`。
3. 在服务设置中选择套餐、保持一个后端实例；如需手动发布，关闭自动部署。这些是平台设置建议，仓库没有对应 Blueprint。
4. 环境中设置 `NODE_VERSION=20.19.2` 和后端 `ADMIN_PASSWORD`。`PUBLIC_ORIGIN` 可留空，或设为实际前端 HTTPS origin 以限制来源；后者在一体模式下就是该服务公开 origin。
5. 部署后检查实际构建日志、进程启动和健康检查；通过 HTTPS 打开控制台及 `/about`，登录后执行 Put/Get，再用独立匿名窗口观察共享结果。

分离部署改为手动创建 API Web Service 与前端 Static Site，具体字段见[分离部署指南](./split-deployment.md#独立构建与上线配置)。平台界面和可选套餐以 Render 当前文档为准。[Web Services](https://render.com/docs/web-services)、[Static Sites](https://render.com/docs/static-sites)

## 冷启动、重新部署与数据

免费服务可能休眠和冷启动，临时文件系统不保证持久化；具体限制以平台当前规则为准。[免费服务边界](https://render.com/docs/free)

本应用无论文件系统是否保留，每次进程重建都会生成新的 clusterId，清空 KV、日志、历史和会话。浏览器按 clusterId 清理旧视图并重连；这与保留内存 Storage 的“节点模拟重启”不同。SSE 心跳不保证平台永不休眠。

在服务 Deploys 页面按需选择 Manual Deploy，发布最新提交或指定 SHA；构建缓存异常时可清缓存后部署。环境变量更新后按平台要求重新部署；单纯重启可能沿用当前部署配置。实际自动部署行为取决于平台设置。[手动部署与重启](https://render.com/docs/deploys)

回退时使用平台仍保留的成功部署产物，或重新构建已知良好提交。回退同样创建新进程，不能恢复 KV 或会话；同时核对环境变量和前后端版本是否匹配。[版本回退](https://render.com/docs/rollbacks)

## 日志排查

| 现象 | 检查方向 |
|---|---|
| 构建失败 | 查看工具版本、下载与 frozen lockfile 日志；非空 API base 必须是有效后端 origin |
| 进程立即退出 | 确认静态目录有 index.html、端口合法，生产非空 `PUBLIC_ORIGIN` 是无路径的 HTTPS origin |
| `/healthz` 正常但 KV 超时 | 检查节点与双向网络是否失去多数派；健康检查不代表可提交 |
| `/api` 返回 HTML 或 404 | 检查是否把同源构建产物发布到只有静态文件的站点；应由 Go/反向代理承接 API，或重新构建为指定后端 origin 的分离模式 |
| 管理操作 401 | 核对 HTTPS Cookie、进程重启导致的会话失效、显式 `PUBLIC_ORIGIN`；跨站部署检查 `SESSION_SAME_SITE=none` 和浏览器第三方 Cookie 策略 |
| CORS / 无法连接 | 检查浏览器实际请求目标；分离模式的前端变量是后端 origin，后端来源限制变量是前端 origin；二者都需要正确端口 |
| 503 ADMIN_UNAVAILABLE | 在后端设置管理员密码后重新部署 |
| 429 | 按错误码检查登录次数、KV 5/s/突发 10、16 在途或 20 SSE 上限 |
| SCENARIO_BUSY | 等待演示完成，或取消并恢复；重置会清空共享数据 |
| WRITE_UNKNOWN | 写入可能已执行，正式 Get 核对值与版本，不直接重写 |
| SSE 中断 | 检查平台冷启动、日志和网络；如使用反向代理，允许长连接并关闭事件流缓存、缓冲；恢复后等待完整状态 |

stdout 为结构化 JSON，可按 requestId、clusterId、route、code、status 和 durationMs 关联请求；正常 SIGTERM 有 `shutdown complete` 和归零的任务计数。日志不包含密码、Cookie 或完整 KV 值。共享数据公开，正式 Get/Put 仍需管理员，详细错误语义见[API](./api.md)。

## 验证与历史边界

当前仓库没有 `render.yaml` 或 `render.split.yaml`。遗留的 `make -C demo validate-render` / `demo/scripts/validate-render.sh` 仍引用这两个文件，当前不能作为可执行的部署验收步骤；本次文档修订保留遗留脚本，不补建 Blueprint。历史 Schema 和部署准备结果只对应[验收记录](./acceptance.md)中的版本。

双模式功能的本地测试证据见 [PR #1](https://github.com/yydrowz3/0.4856/pull/1)：同源组件测试、同源 Go 页面/HTTP/SSE E2E、显式后端客户端测试及静态前端分离部署 E2E。本次文档修订只核对命令、链接与实现，不把历史测试写作本轮执行，也不推断线上服务状态。

## 五节点版本升级

后端在一个进程内运行节点 0–4，多数派为 3。前后端契约变化时协调构建和发布；旧三节点前端不兼容当前状态。后端重启清空内存数据和会话，无需存储迁移；不提供节点数启动参数。
